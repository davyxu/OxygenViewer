package gui

import "image"

// galleryMetrics 描述当前缩略图网格的布局与滚动条位置。
type galleryMetrics struct {
	rect        image.Rectangle
	contentRect image.Rectangle
	cardW       int
	inner       int
	cardH       int
	rowH        int
	cols        int
	rows        int
	contentH    int
	maxScroll   float64
	track       image.Rectangle
	thumb       image.Rectangle
}

// galleryMetrics 计算网格列数、内容高度和滚动条几何信息。
func (g *Game) calculateGalleryMetrics() galleryMetrics {
	r := g.galleryRect()
	m := galleryMetrics{
		rect: r,
		// 右侧留出滚动条宽度，避免卡片被遮挡。
		contentRect: image.Rect(r.Min.X, r.Min.Y, r.Max.X-18, r.Max.Y),
		cardW:       g.thumbSize(),
	}
	m.inner = m.cardW - 18
	m.cardH = m.inner + cardTextHeight
	m.rowH = m.cardH + cardGap
	m.cols = (m.contentRect.Dx() - 8) / (m.cardW + cardGap)
	if m.cols < 1 {
		m.cols = 1
	}
	if len(g.filtered) > 0 {
		m.rows = (len(g.filtered) + m.cols - 1) / m.cols
	}
	m.contentH = m.rows*m.rowH + 16

	viewH := r.Dy()
	if viewH < 1 {
		viewH = 1
	}
	m.maxScroll = float64(m.contentH - viewH)
	if m.maxScroll < 0 {
		m.maxScroll = 0
	}

	m.track = image.Rect(r.Max.X-14, r.Min.Y+8, r.Max.X-4, r.Max.Y-8)
	if m.track.Dy() <= 0 || m.track.Dx() <= 0 {
		m.track = image.Rect(r.Max.X-14, r.Min.Y, r.Max.X-4, r.Max.Y)
	}
	if m.track.Dy() <= 0 {
		return m
	}

	thumbH := m.track.Dy()
	if m.maxScroll > 0 {
		ratio := float64(viewH) / float64(m.contentH)
		thumbH = int(float64(m.track.Dy()) * ratio)
		if thumbH < 28 {
			thumbH = 28
		}
		if thumbH > m.track.Dy() {
			thumbH = m.track.Dy()
		}
		scrollRatio := 0.0
		if m.maxScroll > 0 {
			scrollRatio = g.scrollY / m.maxScroll
		}
		if scrollRatio < 0 {
			scrollRatio = 0
		}
		if scrollRatio > 1 {
			scrollRatio = 1
		}
		thumbY := m.track.Min.Y + int(float64(m.track.Dy()-thumbH)*scrollRatio)
		m.thumb = image.Rect(m.track.Min.X, thumbY, m.track.Max.X, thumbY+thumbH)
	} else {
		m.thumb = image.Rect(m.track.Min.X, m.track.Min.Y, m.track.Max.X, m.track.Min.Y+thumbH)
	}

	return m
}

func (g *Game) clampScroll() {
	m := g.calculateGalleryMetrics()
	if g.scrollY < 0 {
		g.scrollY = 0
	}
	if g.scrollY > m.maxScroll {
		g.scrollY = m.maxScroll
	}
}

// startScrollbarDrag 判断鼠标是否落在滚动条上，并开始拖拽。
func (g *Game) startScrollbarDrag(x, y int) bool {
	if g.catalog == nil {
		return false
	}
	m := g.calculateGalleryMetrics()
	if m.maxScroll <= 0 {
		return false
	}
	point := image.Pt(x, y)
	if !point.In(m.track) {
		return false
	}

	if point.In(m.thumb) {
		g.scrollbarGrabOffset = float64(y - m.thumb.Min.Y)
	} else {
		g.scrollbarGrabOffset = float64(m.thumb.Dy()) / 2
	}
	g.scrollbarDragging = true
	g.scrollFromPointer(y)
	return true
}

// updateScrollbarDrag 根据鼠标 Y 坐标更新滚动位置。
func (g *Game) updateScrollbarDrag(y int) {
	if !g.scrollbarDragging {
		return
	}
	g.scrollFromPointer(y)
}

func (g *Game) scrollFromPointer(y int) {
	m := g.calculateGalleryMetrics()
	travel := float64(m.track.Dy() - m.thumb.Dy())
	if travel <= 0 || m.maxScroll <= 0 {
		return
	}

	ratio := (float64(y-m.track.Min.Y) - g.scrollbarGrabOffset) / travel
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	g.scrollY = ratio * m.maxScroll
}
