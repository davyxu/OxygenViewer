package gui

import (
	"fmt"
	"image"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"oni-viewer/internal/server"
)

// Options 是本地窗口启动时使用的配置。
type Options struct {
	DefaultDir  string
	DefaultJSON string
	CacheDir    string
	ThumbSize   int
}

type tagHit struct {
	tag  string
	rect image.Rectangle
}

type thumbHit struct {
	index int
	rect  image.Rectangle
}

// Game 实现 Ebiten 的游戏循环，也就是本地图片浏览窗口。
type Game struct {
	opts Options

	faceSource *text.GoTextFaceSource
	faces      map[int]*text.GoTextFace

	screenW int
	screenH int

	catalog  *server.Catalog
	files    map[string]string
	filtered []server.ImageItem

	selectedTag         string
	search              string
	searchFocus         bool
	selectedIndex       int
	scrollY             float64
	scrollbarDragging   bool
	scrollbarGrabOffset float64
	copyFeedback        int
	copyMessage         string

	imageDir string
	jsonPath string
	setupMsg string

	thumbCache map[string]*ebiten.Image
	preview    *ebiten.Image

	buttons   map[string]image.Rectangle
	tagHits   []tagHit
	thumbHits []thumbHit
}

// Run 启动本地 GUI 窗口，不启动 HTTP 服务。
func Run(opts Options) error {
	faceSource, err := loadFontSource()
	if err != nil {
		return err
	}

	g := &Game{
		opts:          opts,
		faceSource:    faceSource,
		faces:         make(map[int]*text.GoTextFace),
		screenW:       1440,
		screenH:       900,
		selectedIndex: -1,
		imageDir:      opts.DefaultDir,
		jsonPath:      opts.DefaultJSON,
		thumbCache:    make(map[string]*ebiten.Image),
		buttons:       make(map[string]image.Rectangle),
	}

	g.tryAutoLoad()

	ebiten.SetWindowTitle("缺氧资源查看器")
	ebiten.SetWindowSize(g.screenW, g.screenH)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	return ebiten.RunGame(g)
}

// Layout 让逻辑坐标跟随窗口大小变化。
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	if outsideWidth > 0 {
		g.screenW = outsideWidth
	}
	if outsideHeight > 0 {
		g.screenH = outsideHeight
	}
	return g.screenW, g.screenH
}

// Update 处理输入和状态变化。
func (g *Game) Update() error {
	g.handleTextInput()
	g.handleKeyboard()

	if g.copyFeedback > 0 {
		g.copyFeedback--
	} else {
		g.copyMessage = ""
	}

	x, y := ebiten.CursorPosition()
	_, wheelY := ebiten.Wheel()
	if wheelY != 0 && g.catalog != nil && g.pointInGallery(x, y) {
		g.scrollY -= float64(wheelY) * 42
		g.clampScroll()
	}

	if g.scrollbarDragging {
		if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
			g.scrollbarDragging = false
		} else {
			g.updateScrollbarDrag(y)
		}
	} else if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if !g.startScrollbarDrag(x, y) {
			g.searchFocus = false
			g.handleClick(x, y)
		}
	}

	return nil
}

func (g *Game) handleTextInput() {
	if !g.searchFocus {
		return
	}
	for _, r := range ebiten.InputChars() {
		g.search += string(r)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(g.search) > 0 {
		runes := []rune(g.search)
		g.search = string(runes[:len(runes)-1])
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.searchFocus = false
	}
	g.applyFilter()
}

func (g *Game) handleKeyboard() {
	if g.catalog == nil {
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		g.moveSelection(-1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		g.moveSelection(1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) && !g.searchFocus {
		g.clearFilters()
	}
}

func (g *Game) handleClick(x, y int) {
	point := image.Pt(x, y)

	for id, rect := range g.buttons {
		if !point.In(rect) {
			continue
		}
		switch id {
		case "setup.pickDir":
			g.pickPath("dir", true)
		case "setup.pickJSON":
			g.pickPath("file", false)
		case "setup.load":
			g.loadConfig(g.imageDir, g.jsonPath)
		case "toolbar.clear":
			g.clearFilters()
		case "toolbar.reload":
			g.showSetup()
		case "preview.prev":
			g.moveSelection(-1)
		case "preview.next":
			g.moveSelection(1)
		case "preview.copy":
			g.copyFileName()
		case "toolbar.search":
			g.searchFocus = true
			return
		}
		return
	}

	for _, hit := range g.tagHits {
		if point.In(hit.rect) {
			// 单选：点击已选中的 tag 会取消筛选，点击其他 tag 会替换当前选择。
			if g.selectedTag == hit.tag {
				g.selectedTag = ""
			} else {
				g.selectedTag = hit.tag
			}
			g.applyFilter()
			return
		}
	}

	for _, hit := range g.thumbHits {
		if point.In(hit.rect) {
			g.selectIndex(hit.index)
			return
		}
	}
}

func (g *Game) pickPath(kind string, isDir bool) {
	selected, err := server.PickPath(kind)
	if err != nil {
		g.setupMsg = err.Error()
		return
	}
	if isDir {
		g.imageDir = selected
	} else {
		g.jsonPath = selected
	}
	g.setupMsg = ""
}

func (g *Game) tryAutoLoad() {
	dir := g.opts.DefaultDir
	// 兼容用户把 Texture2D 写成 Texture2d。
	if dir == "Texture2D" {
		if _, err := os.Stat(dir); err != nil {
			if _, altErr := os.Stat("Texture2d"); altErr == nil {
				dir = "Texture2d"
			}
		}
	}
	if err := g.loadConfig(dir, g.opts.DefaultJSON); err != nil {
		g.setupMsg = ""
	}
}

func (g *Game) loadConfig(rawDir, rawJSON string) error {
	imageDir, err := server.ExpandPath(rawDir)
	if err != nil {
		g.setupMsg = err.Error()
		return err
	}
	jsonPath, err := server.ExpandPath(rawJSON)
	if err != nil {
		g.setupMsg = err.Error()
		return err
	}

	if stat, err := os.Stat(imageDir); err != nil || !stat.IsDir() {
		g.setupMsg = "图片目录不存在或不是目录: " + imageDir
		return fmt.Errorf("%s", g.setupMsg)
	}
	if stat, err := os.Stat(jsonPath); err != nil || stat.IsDir() {
		g.setupMsg = "JSON 文件不存在: " + jsonPath
		return fmt.Errorf("%s", g.setupMsg)
	}

	catalog, files, err := server.BuildCatalog(imageDir, jsonPath)
	if err != nil {
		g.setupMsg = err.Error()
		return err
	}

	g.catalog = catalog
	g.files = files
	g.imageDir = imageDir
	g.jsonPath = jsonPath
	g.thumbCache = make(map[string]*ebiten.Image)
	g.preview = nil
	g.selectedTag = ""
	g.search = ""
	g.scrollY = 0
	g.setupMsg = ""
	g.applyFilter()
	return nil
}

func (g *Game) showSetup() {
	g.catalog = nil
	g.searchFocus = false
}

func (g *Game) clearFilters() {
	g.selectedTag = ""
	g.search = ""
	g.applyFilter()
}

func (g *Game) applyFilter() {
	if g.catalog == nil {
		return
	}

	list := g.catalog.Images

	if g.selectedTag != "" {
		list = filterByTags(list, []string{g.selectedTag}, "OR")
	}

	query := strings.ToLower(strings.TrimSpace(g.search))
	if query != "" {
		list = filterByQuery(list, query)
	}

	g.filtered = list
	g.scrollY = 0
	g.selectIndex(-1)
}

func filterByTags(items []server.ImageItem, tags []string, mode string) []server.ImageItem {
	result := make([]server.ImageItem, 0, len(items))
	for _, item := range items {
		matched := mode == "AND"
		for _, tag := range tags {
			hit := contains(item.Tags, tag)
			if mode == "OR" && hit {
				matched = true
				break
			}
			if mode == "AND" && !hit {
				matched = false
				break
			}
		}
		if matched {
			result = append(result, item)
		}
	}
	return result
}

func filterByQuery(items []server.ImageItem, query string) []server.ImageItem {
	result := make([]server.ImageItem, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), query) {
			result = append(result, item)
			continue
		}
		if containsQuery(item.Tags, query) {
			result = append(result, item)
		}
	}
	return result
}

func containsQuery(tags []string, query string) bool {
	for _, tag := range tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func (g *Game) moveSelection(delta int) {
	if g.catalog == nil || len(g.filtered) == 0 {
		return
	}
	next := g.selectedIndex + delta
	if g.selectedIndex < 0 {
		if delta > 0 {
			next = 0
		} else {
			next = len(g.filtered) - 1
		}
	}
	if next < 0 {
		next = 0
	}
	if next >= len(g.filtered) {
		next = len(g.filtered) - 1
	}
	g.selectIndex(next)
}

func (g *Game) selectIndex(index int) {
	g.selectedIndex = index
	g.preview = nil
	if index < 0 || index >= len(g.filtered) {
		return
	}

	path, ok := g.files[g.filtered[index].Name]
	if !ok {
		return
	}
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err == nil {
		g.preview = ebiten.NewImageFromImage(img)
	}
}

func (g *Game) thumbSize() int {
	if g.opts.ThumbSize < 128 || g.opts.ThumbSize > 512 {
		return 256
	}
	return g.opts.ThumbSize
}

func (g *Game) getThumb(name string) (*ebiten.Image, error) {
	if img, ok := g.thumbCache[name]; ok {
		return img, nil
	}
	source, ok := g.files[name]
	if !ok {
		return nil, fmt.Errorf("找不到图片: %s", name)
	}
	cachePath, err := server.GenerateThumbnail(source, g.opts.CacheDir, g.thumbSize())
	if err != nil {
		return nil, err
	}
	file, err := os.Open(cachePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	ebitenImg := ebiten.NewImageFromImage(img)
	g.thumbCache[name] = ebitenImg
	return ebitenImg, nil
}

func (g *Game) copyFileName() {
	if g.selectedIndex < 0 || g.selectedIndex >= len(g.filtered) {
		return
	}
	name := g.filtered[g.selectedIndex].Name
	if err := copyToClipboard(name); err != nil {
		g.copyMessage = "复制失败"
	} else {
		g.copyMessage = "已复制"
	}
	g.copyFeedback = 90
}

func (g *Game) pointInGallery(x, y int) bool {
	rect := g.galleryRect()
	return image.Pt(x, y).In(rect)
}
