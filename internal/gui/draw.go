package gui

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"oni-viewer/internal/server"
)

const (
	topbarHeight   = 44
	toolbarHeight  = 44
	statusHeight   = 28
	sidebarWidth   = 210
	previewWidth   = 320
	cardGap        = 12
	cardTextHeight = 48
)

var (
	colorBg          = color.RGBA{20, 23, 28, 255}
	colorPanel       = color.RGBA{27, 31, 39, 255}
	colorPanelAlt    = color.RGBA{32, 37, 47, 255}
	colorButton      = color.RGBA{40, 46, 58, 255}
	colorButtonHover = color.RGBA{52, 61, 76, 255}
	colorActive      = color.RGBA{72, 169, 255, 255}
	colorActiveSoft  = color.RGBA{38, 71, 101, 255}
	colorBorder      = color.RGBA{48, 56, 70, 255}
	colorText        = color.RGBA{232, 237, 245, 255}
	colorDim         = color.RGBA{154, 166, 184, 255}
	colorError       = color.RGBA{255, 107, 107, 255}
	colorCheckA      = color.RGBA{18, 21, 27, 255}
	colorCheckB      = color.RGBA{25, 29, 36, 255}
)

// Draw 绘制整个本地窗口。
func (g *Game) Draw(screen *ebiten.Image) {
	g.buttons = make(map[string]image.Rectangle)
	g.tagHits = nil
	g.thumbHits = nil

	screen.Fill(colorBg)
	if g.catalog == nil {
		g.drawSetup(screen)
		return
	}
	g.drawMain(screen)
}

func (g *Game) drawSetup(screen *ebiten.Image) {
	panel := image.Rect(
		(g.screenW-640)/2,
		(g.screenH-380)/2,
		(g.screenW-640)/2+640,
		(g.screenH-380)/2+380,
	)
	fillRect(screen, panel, colorPanelAlt)
	strokeRect(screen, panel, colorBorder)

	g.drawText(screen, "缺氧资源查看器", float64(panel.Min.X+32), float64(panel.Min.Y+30), 26, colorText)
	g.drawText(screen, "选择本地纹理目录和 tag JSON 文件", float64(panel.Min.X+32), float64(panel.Min.Y+70), 14, colorDim)

	g.drawText(screen, "图片目录", float64(panel.Min.X+32), float64(panel.Min.Y+112), 13, colorDim)
	g.drawText(screen, truncate(g.imageDir, 58), float64(panel.Min.X+32), float64(panel.Min.Y+136), 15, colorText)
	g.drawButton(screen, "setup.pickDir", "选择目录", image.Rect(panel.Min.X+470, panel.Min.Y+124, panel.Max.X-32, panel.Min.Y+160), false)

	g.drawText(screen, "tag JSON 文件", float64(panel.Min.X+32), float64(panel.Min.Y+188), 13, colorDim)
	g.drawText(screen, truncate(g.jsonPath, 58), float64(panel.Min.X+32), float64(panel.Min.Y+212), 15, colorText)
	g.drawButton(screen, "setup.pickJSON", "选择文件", image.Rect(panel.Min.X+470, panel.Min.Y+200, panel.Max.X-32, panel.Min.Y+236), false)

	g.drawButton(screen, "setup.load", "加载并展示", image.Rect(panel.Min.X+32, panel.Max.Y-64, panel.Min.X+160, panel.Max.Y-24), true)

	if g.setupMsg != "" {
		g.drawText(screen, truncate(g.setupMsg, 68), float64(panel.Min.X+180), float64(panel.Max.Y-50), 13, colorError)
	} else {
		g.drawText(screen, "也可以直接修改程序启动参数实现自动加载", float64(panel.Min.X+180), float64(panel.Max.Y-50), 13, colorDim)
	}
}

func (g *Game) drawMain(screen *ebiten.Image) {
	g.drawTopbar(screen)
	g.drawToolbar(screen)
	g.drawSidebar(screen)
	g.drawGallery(screen)
	g.drawPreview(screen)
	g.drawStatus(screen)
}

func (g *Game) drawTopbar(screen *ebiten.Image) {
	r := image.Rect(0, 0, g.screenW, topbarHeight)
	fillRect(screen, r, colorPanel)
	strokeLine(screen, 0, topbarHeight-1, g.screenW, topbarHeight-1, colorBorder)

	g.drawText(screen, "ONI", 14, 12, 13, colorActive)
	g.drawText(screen, "缺氧资源查看器", 54, 10, 16, colorText)
	g.drawText(screen, fmt.Sprintf("%d 张图片", g.catalog.Total), 205, 12, 13, colorDim)
	g.drawText(screen, truncate(g.catalog.ImageDir, 72), 300, 12, 13, colorDim)

	g.drawButton(screen, "toolbar.reload", "更换目录/JSON", image.Rect(g.screenW-150, 8, g.screenW-12, 36), false)
}

func (g *Game) drawToolbar(screen *ebiten.Image) {
	r := image.Rect(0, topbarHeight, g.screenW, topbarHeight+toolbarHeight)
	fillRect(screen, r, colorPanel)
	strokeLine(screen, 0, r.Max.Y-1, g.screenW, r.Max.Y-1, colorBorder)

	searchRect := image.Rect(12, topbarHeight+8, 292, topbarHeight+36)
	fillRect(screen, searchRect, colorBg)
	if g.searchFocus {
		strokeRect(screen, searchRect, colorActive)
	} else {
		strokeRect(screen, searchRect, colorBorder)
	}
	placeholder := g.search
	if placeholder == "" {
		placeholder = "搜索文件名或 tag..."
	}
	g.drawText(screen, truncate(placeholder, 34), float64(searchRect.Min.X+8), float64(searchRect.Min.Y+6), 13, colorDim)
	g.buttons["toolbar.search"] = searchRect

	g.drawButton(screen, "toolbar.clear", "清除筛选", image.Rect(304, topbarHeight+8, 394, topbarHeight+36), false)
}

func (g *Game) drawSidebar(screen *ebiten.Image) {
	r := g.sidebarRect()
	fillRect(screen, r, colorPanel)
	strokeLine(screen, r.Max.X-1, r.Min.Y, r.Max.X-1, r.Max.Y, colorBorder)

	g.drawText(screen, "TAG 导航", float64(r.Min.X+12), float64(r.Min.Y+12), 12, colorDim)

	y := r.Min.Y + 38
	lastGroup := ""
	for _, tag := range g.catalog.Tags {
		if tag.Group != lastGroup {
			lastGroup = tag.Group
			g.drawText(screen, fmt.Sprintf("%s (%d)", tag.Group, countTags(g.catalog.Tags, tag.Group)), float64(r.Min.X+12), float64(y), 12, colorDim)
			y += 24
		}

		item := image.Rect(r.Min.X+10, y, r.Max.X-10, y+28)
		active := g.selectedTag == tag.Name
		if active {
			fillRect(screen, item, colorActiveSoft)
			strokeRect(screen, item, colorActive)
		} else {
			fillRect(screen, item, colorPanelAlt)
		}
		g.drawText(screen, truncate(tag.Name, 12), float64(item.Min.X+8), float64(item.Min.Y+6), 13, colorText)
		g.drawText(screen, fmt.Sprintf("%d", tag.Count), float64(item.Max.X-32), float64(item.Min.Y+6), 12, colorDim)
		g.tagHits = append(g.tagHits, tagHit{tag: tag.Name, rect: item})
		y += 32

		if y > r.Max.Y-30 {
			break
		}
	}
}

func (g *Game) drawGallery(screen *ebiten.Image) {
	g.clampScroll()
	m := g.calculateGalleryMetrics()
	r := m.rect
	fillRect(screen, r, colorBg)

	if len(g.filtered) == 0 {
		g.drawTextCentered(screen, "没有符合条件的图片", image.Rect(r.Min.X, r.Min.Y+100, r.Max.X-18, r.Min.Y+140), 16, colorDim)
		return
	}

	startRow := int(g.scrollY / float64(m.rowH))
	if startRow < 0 {
		startRow = 0
	}
	visibleRows := r.Dy()/m.rowH + 2
	endRow := startRow + visibleRows
	if endRow > m.rows {
		endRow = m.rows
	}

	for row := startRow; row < endRow; row++ {
		for col := 0; col < m.cols; col++ {
			index := row*m.cols + col
			if index >= len(g.filtered) {
				break
			}

			x := m.contentRect.Min.X + 8 + col*(m.cardW+cardGap)
			y := r.Min.Y + 8 + row*m.rowH - int(g.scrollY)
			card := image.Rect(x, y, x+m.cardW, y+m.cardH)
			if card.Max.Y < r.Min.Y || card.Min.Y > r.Max.Y {
				continue
			}

			fillRect(screen, card, colorPanelAlt)
			if index == g.selectedIndex {
				strokeRect(screen, card, colorActive)
			} else {
				strokeRect(screen, card, colorBorder)
			}

			imageRect := image.Rect(card.Min.X+8, card.Min.Y+8, card.Min.X+8+m.inner, card.Min.Y+8+m.inner)
			fillRect(screen, imageRect, colorCheckA)
			drawCheckerboard(screen, imageRect)

			thumb, err := g.getThumb(g.filtered[index].Name)
			if err == nil {
				drawFitted(screen, thumb, imageRect)
			}

			g.drawText(screen, truncate(g.filtered[index].Name, 30), float64(card.Min.X+8), float64(card.Min.Y+m.inner+14), 12, colorText)
			g.drawText(screen, truncate(joinTags(g.filtered[index].Tags), 30), float64(card.Min.X+8), float64(card.Min.Y+m.inner+31), 11, colorDim)

			g.thumbHits = append(g.thumbHits, thumbHit{index: index, rect: card})
		}
	}

	g.drawScrollbar(screen, m)
}

func (g *Game) drawScrollbar(screen *ebiten.Image, m galleryMetrics) {
	fillRect(screen, m.track, colorBg)
	strokeRect(screen, m.track, colorBorder)
	if m.maxScroll <= 0 || len(g.filtered) == 0 {
		return
	}
	fillRect(screen, m.thumb, colorButtonHover)
	strokeRect(screen, m.thumb, colorActive)
}

func (g *Game) drawPreview(screen *ebiten.Image) {
	r := g.previewRect()
	fillRect(screen, r, colorPanel)
	strokeLine(screen, r.Min.X, r.Min.Y, r.Min.X, r.Max.Y, colorBorder)

	g.drawText(screen, "预览", float64(r.Min.X+12), float64(r.Min.Y+12), 12, colorDim)

	imageArea := image.Rect(r.Min.X+12, r.Min.Y+36, r.Max.X-12, r.Min.Y+356)
	fillRect(screen, imageArea, colorCheckA)
	drawCheckerboard(screen, imageArea)

	if g.selectedIndex < 0 || g.selectedIndex >= len(g.filtered) {
		g.drawTextCentered(screen, "选择一张图片查看预览", imageArea, 14, colorDim)
	} else if g.preview != nil {
		drawFitted(screen, g.preview, imageArea)
	}

	y := imageArea.Max.Y + 16
	if g.selectedIndex >= 0 && g.selectedIndex < len(g.filtered) {
		item := g.filtered[g.selectedIndex]
		g.drawText(screen, truncate(item.Name, 26), float64(r.Min.X+12), float64(y), 14, colorText)
		g.drawText(screen, fmt.Sprintf("%d × %d · %s", item.Width, item.Height, formatBytes(item.Size)), float64(r.Min.X+12), float64(y+22), 12, colorDim)
		g.drawText(screen, truncate(joinTags(item.Tags), 32), float64(r.Min.X+12), float64(y+44), 12, colorDim)
	}

	buttonY := r.Max.Y - 44
	g.drawButton(screen, "preview.prev", "上一张", image.Rect(r.Min.X+12, buttonY, r.Min.X+92, buttonY+30), false)
	g.drawButton(screen, "preview.next", "下一张", image.Rect(r.Min.X+104, buttonY, r.Min.X+184, buttonY+30), false)

	copyLabel := "复制文件名"
	if g.copyMessage != "" {
		copyLabel = g.copyMessage
	}
	g.drawButton(screen, "preview.copy", copyLabel, image.Rect(r.Max.X-112, buttonY, r.Max.X-12, buttonY+30), g.copyMessage != "")
}

func (g *Game) drawStatus(screen *ebiten.Image) {
	r := image.Rect(0, g.screenH-statusHeight, g.screenW, g.screenH)
	fillRect(screen, r, colorPanel)
	strokeLine(screen, 0, r.Min.Y, g.screenW, r.Min.Y, colorBorder)

	selected := g.selectedTag
	if selected == "" {
		selected = "无"
	}
	text := fmt.Sprintf(
		"共 %d 张，当前 %d 张，已选 tag: %s",
		g.catalog.Total, len(g.filtered), selected,
	)
	g.drawText(screen, text, 12, float64(r.Min.Y+6), 12, colorDim)
}

func (g *Game) topRect() image.Rectangle {
	return image.Rect(0, 0, g.screenW, topbarHeight)
}

func (g *Game) toolbarRect() image.Rectangle {
	return image.Rect(0, topbarHeight, g.screenW, topbarHeight+toolbarHeight)
}

func (g *Game) sidebarRect() image.Rectangle {
	return image.Rect(0, topbarHeight+toolbarHeight, sidebarWidth, g.screenH-statusHeight)
}

func (g *Game) previewRect() image.Rectangle {
	return image.Rect(g.screenW-previewWidth, topbarHeight+toolbarHeight, g.screenW, g.screenH-statusHeight)
}

func (g *Game) galleryRect() image.Rectangle {
	return image.Rect(sidebarWidth, topbarHeight+toolbarHeight, g.screenW-previewWidth, g.screenH-statusHeight)
}

func (g *Game) face(size int) *text.GoTextFace {
	if face, ok := g.faces[size]; ok {
		return face
	}
	face := &text.GoTextFace{Source: g.faceSource, Size: float64(size)}
	g.faces[size] = face
	return face
}

func (g *Game) drawText(screen *ebiten.Image, value string, x, y float64, size int, c color.Color) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, value, g.face(size), op)
}

func (g *Game) drawTextCentered(screen *ebiten.Image, value string, rect image.Rectangle, size int, c color.Color) {
	op := &text.DrawOptions{}
	op.LayoutOptions.PrimaryAlign = text.AlignCenter
	op.LayoutOptions.SecondaryAlign = text.AlignCenter
	op.GeoM.Translate(float64((rect.Min.X+rect.Max.X)/2), float64((rect.Min.Y+rect.Max.Y)/2))
	op.ColorScale.ScaleWithColor(c)
	text.Draw(screen, value, g.face(size), op)
}

func (g *Game) drawButton(screen *ebiten.Image, id, label string, rect image.Rectangle, active bool) {
	fill := colorButton
	if active {
		fill = colorActiveSoft
	}
	fillRect(screen, rect, fill)
	strokeRect(screen, rect, colorBorder)
	g.drawTextCentered(screen, label, rect, 13, colorText)
	g.buttons[id] = rect
}

func fillRect(screen *ebiten.Image, rect image.Rectangle, c color.Color) {
	if rect.Dx() <= 0 || rect.Dy() <= 0 {
		return
	}
	ebitenutil.DrawRect(screen, float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Dx()), float64(rect.Dy()), c)
}

func strokeRect(screen *ebiten.Image, rect image.Rectangle, c color.Color) {
	strokeLine(screen, rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y, c)
	strokeLine(screen, rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y-1, c)
	strokeLine(screen, rect.Min.X, rect.Min.Y, rect.Min.X, rect.Max.Y, c)
	strokeLine(screen, rect.Max.X-1, rect.Min.Y, rect.Max.X-1, rect.Max.Y, c)
}

func strokeLine(screen *ebiten.Image, x0, y0, x1, y1 int, c color.Color) {
	if x0 == x1 {
		ebitenutil.DrawRect(screen, float64(x0), float64(y0), 1, float64(y1-y0), c)
		return
	}
	ebitenutil.DrawRect(screen, float64(x0), float64(y0), float64(x1-x0), 1, c)
}

func drawCheckerboard(screen *ebiten.Image, rect image.Rectangle) {
	const cell = 16
	for y := rect.Min.Y; y < rect.Max.Y; y += cell {
		for x := rect.Min.X; x < rect.Max.X; x += cell {
			c := colorCheckA
			if ((x-rect.Min.X)/cell+(y-rect.Min.Y)/cell)%2 == 1 {
				c = colorCheckB
			}
			w := cell
			h := cell
			if x+w > rect.Max.X {
				w = rect.Max.X - x
			}
			if y+h > rect.Max.Y {
				h = rect.Max.Y - y
			}
			fillRect(screen, image.Rect(x, y, x+w, y+h), c)
		}
	}
}

func drawFitted(screen *ebiten.Image, img *ebiten.Image, rect image.Rectangle) {
	w, h := img.Size()
	if w <= 0 || h <= 0 {
		return
	}
	scale := float64(rect.Dx()) / float64(w)
	if hy := float64(rect.Dy()) / float64(h); hy < scale {
		scale = hy
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(
		float64(rect.Min.X)+(float64(rect.Dx())-float64(w)*scale)/2,
		float64(rect.Min.Y)+(float64(rect.Dy())-float64(h)*scale)/2,
	)
	screen.DrawImage(img, op)
}

func countTags(tags []server.TagInfo, group string) int {
	count := 0
	for _, tag := range tags {
		if tag.Group == group {
			count++
		}
	}
	return count
}

func joinTags(tags []string) string {
	result := ""
	for i, tag := range tags {
		if i > 0 {
			result += " · "
		}
		result += tag
	}
	return result
}

func truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	if max <= 1 {
		return string(runes[:1])
	}
	return string(runes[:max-1]) + "…"
}

func formatBytes(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	units := []string{"KB", "MB", "GB"}
	value := float64(bytes) / 1024
	unit := units[0]
	for i := 1; i < len(units) && value >= 1024; i++ {
		value /= 1024
		unit = units[i]
	}
	return fmt.Sprintf("%.1f %s", value, unit)
}
