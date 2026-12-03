package server

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// ConfigRequest 是网页端提交的图片目录与 tag JSON 路径。
type ConfigRequest struct {
	ImageDir string `json:"imageDir"`
	JSONPath string `json:"jsonPath"`
}

// Catalog 是一次加载后的完整资源目录数据。
type ImageItem struct {
	Name   string   `json:"name"`
	Tags   []string `json:"tags"`
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Size   int64    `json:"size"`
}

// TagInfo 用于左侧导航栏展示 tag 名称与命中数量。
type TagInfo struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Group string `json:"group"`
}

// Catalog 是返回给网页端的目录摘要。
type Catalog struct {
	ImageDir string      `json:"imageDir"`
	JSONPath string      `json:"jsonPath"`
	Total    int         `json:"total"`
	Tagged   int         `json:"tagged"`
	Untagged int         `json:"untagged"`
	Tags     []TagInfo   `json:"tags"`
	Images   []ImageItem `json:"images"`
	Warnings []string    `json:"warnings"`
}

type apiError struct {
	Error string `json:"error"`
}

type pickResult struct {
	Path string `json:"path"`
}

// Server 持有当前加载的资源目录，并提供 HTTP 接口。
type Server struct {
	webFS     fs.FS
	mu        sync.RWMutex
	catalog   *Catalog
	files     map[string]string
	thumbSize int
	cacheDir  string
}

// New 创建服务实例。
func New(webFS fs.FS, thumbSize int, cacheDir string) *Server {
	if thumbSize < 32 || thumbSize > 512 {
		thumbSize = 256
	}

	cacheDir = defaultThumbCacheDir(cacheDir)

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		fmt.Printf("警告：无法创建缩略图缓存目录 %s: %v\n", cacheDir, err)
	}

	return &Server{
		webFS:     webFS,
		files:     make(map[string]string),
		thumbSize: thumbSize,
		cacheDir:  cacheDir,
	}
}

// Handler 组装所有 HTTP 路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/catalog", s.handleCatalog)
	mux.HandleFunc("/api/pick", s.handlePick)
	mux.HandleFunc("/api/image", s.handleImage)
	mux.HandleFunc("/api/thumb", s.handleThumb)
	return mux
}

// handleRoot 提供内嵌的静态网页资源。
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/favicon.ico" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	name = path.Clean(name)
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}

	file, err := s.webFS.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

// LoadConfig 加载指定图片目录和 JSON 文件，供启动自动加载与网页手动提交共用。
func (s *Server) LoadConfig(rawImageDir, rawJSONPath string) error {
	imageDir, err := expandPath(rawImageDir)
	if err != nil {
		return fmt.Errorf("图片目录无效: %w", err)
	}
	jsonPath, err := expandPath(rawJSONPath)
	if err != nil {
		return fmt.Errorf("JSON 路径无效: %w", err)
	}

	if stat, err := os.Stat(imageDir); err != nil || !stat.IsDir() {
		return fmt.Errorf("图片目录不存在或不是目录: %s", imageDir)
	}
	if stat, err := os.Stat(jsonPath); err != nil || stat.IsDir() {
		return fmt.Errorf("JSON 文件不存在: %s", jsonPath)
	}

	catalog, files, err := buildCatalog(imageDir, jsonPath)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.catalog = catalog
	s.files = files
	s.mu.Unlock()
	return nil
}

// handleConfig 接收网页提交的目录和 JSON 路径，构建资源目录。
func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req ConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "请求参数无效: "+err.Error())
		return
	}

	if err := s.LoadConfig(req.ImageDir, req.JSONPath); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, s.currentCatalog())
}

// handleCatalog 返回当前已加载的目录数据。
func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	catalog := s.currentCatalog()
	if catalog == nil {
		writeAPIError(w, http.StatusConflict, "尚未加载图片目录，请先在网页中选择目录和 JSON 文件")
		return
	}
	writeJSON(w, http.StatusOK, catalog)
}

// handlePick 调用系统原生对话框选择目录或文件。
func (s *Server) handlePick(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	if kind != "dir" && kind != "file" {
		writeAPIError(w, http.StatusBadRequest, "type 只能是 dir 或 file")
		return
	}

	selected, err := pickPath(kind)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, pickResult{Path: selected})
}

// handleImage 返回原始图片，只允许访问当前目录中已登记的文件名。
func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	full, ok := s.safeFilePath(r.URL.Query().Get("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, full)
}

// handleThumb 返回按需生成的缩略图。
func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	full, ok := s.safeFilePath(r.URL.Query().Get("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}

	size := s.thumbSize
	if raw := r.URL.Query().Get("size"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			size = clampInt(parsed, 32, 512)
		}
	}

	cachePath, err := s.ensureThumbnail(full, size)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "生成缩略图失败: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "image/png")
	// 磁盘缓存仍避免重复解码原图；浏览器侧改为每次重新校验，防止展示旧版缩略图。
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, cachePath)
}

// buildCatalog 读取 tag JSON 并扫描图片目录，生成完整目录数据。
func buildCatalog(imageDir, jsonPath string) (*Catalog, map[string]string, error) {
	tagsByFile, warnings, err := loadTagFile(jsonPath)
	if err != nil {
		return nil, nil, err
	}

	entries, err := os.ReadDir(imageDir)
	if err != nil {
		return nil, nil, err
	}

	files := make(map[string]string)
	images := make([]ImageItem, 0, len(entries))
	tagCounts := make(map[string]int)
	tagged, untagged := 0, 0

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if !supportedImage(name) {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		fullPath := filepath.Join(imageDir, name)
		tags := tagsByFile[name]
		if len(tags) == 0 {
			tags = []string{"其他"}
			untagged++
		} else {
			tagged++
		}

		for _, tag := range tags {
			tagCounts[tag]++
		}

		width, height := readImageSize(fullPath)
		images = append(images, ImageItem{
			Name:   name,
			Tags:   tags,
			Width:  width,
			Height: height,
			Size:   info.Size(),
		})
		files[name] = fullPath
	}

	sort.Slice(images, func(i, j int) bool {
		return strings.ToLower(images[i].Name) < strings.ToLower(images[j].Name)
	})

	catalog := &Catalog{
		ImageDir: imageDir,
		JSONPath: jsonPath,
		Total:    len(images),
		Tagged:   tagged,
		Untagged: untagged,
		Tags:     buildTagInfos(tagCounts),
		Images:   images,
		Warnings: warnings,
	}

	return catalog, files, nil
}

// loadTagFile 读取并规范化 tag JSON。
func loadTagFile(jsonPath string) (map[string][]string, []string, error) {
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, nil, err
	}

	var raw map[string][]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("解析 tag JSON 失败: %w", err)
	}

	result := make(map[string][]string, len(raw))
	unknown := make(map[string]bool)

	for name, tags := range raw {
		cleaned, unknownTags := normalizeTags(tags)
		for tag := range unknownTags {
			unknown[tag] = true
		}
		if len(cleaned) > 0 {
			result[name] = cleaned
		}
	}

	warnings := make([]string, 0, len(unknown))
	for tag := range unknown {
		warnings = append(warnings, "JSON 中存在未定义 tag: "+tag)
	}
	sort.Strings(warnings)

	return result, warnings, nil
}

// readImageSize 只读取图片头获取尺寸，不解码整张图片。
func readImageSize(filePath string) (int, int) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, 0
	}
	defer file.Close()

	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func supportedImage(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}

func (s *Server) currentCatalog() *Catalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.catalog
}

func (s *Server) safeFilePath(name string) (string, bool) {
	if name == "" || filepath.Base(name) != name {
		return "", false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	full, ok := s.files[name]
	return full, ok
}

func expandPath(input string) (string, error) {
	p := strings.TrimSpace(input)
	if p == "" {
		return "", fmt.Errorf("路径不能为空")
	}

	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}

	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func contentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	default:
		if detected := mime.TypeByExtension(filepath.Ext(name)); detected != "" {
			return detected
		}
		return "application/octet-stream"
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, apiError{Error: message})
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

// BuildCatalog 供本地 GUI 复用目录扫描与 tag JSON 加载逻辑。
func BuildCatalog(imageDir, jsonPath string) (*Catalog, map[string]string, error) {
	return buildCatalog(imageDir, jsonPath)
}

// ExpandPath 供本地 GUI 复用路径规范化逻辑，支持 ~ 前缀。
func ExpandPath(input string) (string, error) {
	return expandPath(input)
}

// PickPath 供本地 GUI 调用系统原生目录/文件选择框。
func PickPath(kind string) (string, error) {
	return pickPath(kind)
}
