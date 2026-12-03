package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "image/gif"
	_ "image/jpeg"
)

// sharedThumbLocks 让 HTTP 服务和本地 GUI 共用同一套缩略图并发保护。
var sharedThumbLocks sync.Map

// defaultThumbCacheDir 返回默认缩略图缓存目录。
func defaultThumbCacheDir(cacheDir string) string {
	if strings.TrimSpace(cacheDir) != "" {
		return cacheDir
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "oni-viewer", "thumbs")
}

// GenerateThumbnail 供本地 GUI 复用方形缩略图生成与缓存逻辑。
func GenerateThumbnail(source, cacheDir string, size int) (string, error) {
	cacheDir = defaultThumbCacheDir(cacheDir)
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	helper := &Server{cacheDir: cacheDir}
	return helper.ensureThumbnail(source, size)
}

// ensureThumbnail 返回指定源图片的缩略图缓存路径。
// 缩略图按需生成：第一次请求时解码并缩放，之后直接命中磁盘缓存。
func (s *Server) ensureThumbnail(source string, size int) (string, error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}

	// 缓存 key 包含算法版本、源文件路径、修改时间、文件大小和缩略图尺寸。
	// 修改裁剪算法时提升版本号即可让旧缓存自然失效，避免继续命中长条缩略图。
	key := fmt.Sprintf("square-v1|%s|%d|%d|%d", source, info.ModTime().UnixNano(), info.Size(), size)
	sum := sha256.Sum256([]byte(key))
	cachePath := filepath.Join(s.cacheDir, hex.EncodeToString(sum[:])+".png")

	if _, err := os.Stat(cachePath); err == nil {
		return cachePath, nil
	}

	// 同一张图片被并发请求时，只让一个请求负责生成。
	lockValue, _ := sharedThumbLocks.LoadOrStore(cachePath, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	if _, err := os.Stat(cachePath); err == nil {
		return cachePath, nil
	}

	srcFile, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer srcFile.Close()

	src, _, err := image.Decode(srcFile)
	if err != nil {
		return "", fmt.Errorf("解码图片失败: %w", err)
	}

	thumb := resizeSquare(src, size)
	tmpPath := cachePath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}

	encodeErr := png.Encode(out, thumb)
	closeErr := out.Close()
	if encodeErr != nil {
		os.Remove(tmpPath)
		return "", encodeErr
	}
	if closeErr != nil {
		os.Remove(tmpPath)
		return "", closeErr
	}

	if err := os.Rename(tmpPath, cachePath); err != nil {
		os.Remove(tmpPath)
		return "", err
	}

	return cachePath, nil
}

// resizeSquare 从图片中心裁剪出最大正方形区域，再缩放到 size x size。
// 只影响缩略图；右侧预览仍展示完整原图。
func resizeSquare(src image.Image, size int) *image.RGBA {
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw <= 0 || sh <= 0 || size <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}

	crop := sw
	if sh < crop {
		crop = sh
	}
	startX := bounds.Min.X + (sw-crop)/2
	startY := bounds.Min.Y + (sh-crop)/2

	dst := image.NewRGBA(image.Rect(0, 0, size, size))

	for y := 0; y < size; y++ {
		sy := float64(y)*float64(crop)/float64(size) - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		if y1 >= crop {
			y1 = crop - 1
		}
		fy := sy - float64(y0)

		for x := 0; x < size; x++ {
			sx := float64(x)*float64(crop)/float64(size) - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			if x1 >= crop {
				x1 = crop - 1
			}
			fx := sx - float64(x0)

			c00 := rgbaComponents(src.At(startX+x0, startY+y0))
			c10 := rgbaComponents(src.At(startX+x1, startY+y0))
			c01 := rgbaComponents(src.At(startX+x0, startY+y1))
			c11 := rgbaComponents(src.At(startX+x1, startY+y1))

			top := mixComponents(c00, c10, fx)
			bottom := mixComponents(c01, c11, fx)
			final := mixComponents(top, bottom, fy)

			dst.Set(x, y, color.RGBA64{
				R: final[0],
				G: final[1],
				B: final[2],
				A: final[3],
			})
		}
	}

	return dst
}

type rgba [4]uint16

// rgbaComponents 取 color.Color 的 premultiplied RGBA 分量。
func rgbaComponents(c color.Color) rgba {
	r, g, b, a := c.RGBA()
	return rgba{uint16(r), uint16(g), uint16(b), uint16(a)}
}

// mixComponents 在两组 premultiplied RGBA 分量之间做线性插值。
func mixComponents(a, b rgba, t float64) rgba {
	return rgba{
		mixUint16(a[0], b[0], t),
		mixUint16(a[1], b[1], t),
		mixUint16(a[2], b[2], t),
		mixUint16(a[3], b[3], t),
	}
}

func mixUint16(a, b uint16, t float64) uint16 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return uint16(float64(a)*(1-t) + float64(b)*t)
}
