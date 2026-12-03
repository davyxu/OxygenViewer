package main

import (
	"flag"
	"log"

	"oni-viewer/internal/gui"
)

func main() {
	defaultDir := flag.String("default-dir", "Texture2D", "启动时默认加载的图片目录")
	defaultJSON := flag.String("default-json", "texture2d_tag.json", "启动时默认加载的 tag JSON")
	cacheDir := flag.String("cache", "", "缩略图缓存目录，默认使用系统用户缓存目录")
	thumbSize := flag.Int("thumb", 256, "缩略图边长，单位像素")
	flag.Parse()

	if err := gui.Run(gui.Options{
		DefaultDir:  *defaultDir,
		DefaultJSON: *defaultJSON,
		CacheDir:    *cacheDir,
		ThumbSize:   *thumbSize,
	}); err != nil {
		log.Fatal(err)
	}
}
