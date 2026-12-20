package app

import (
	"archive/zip"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

//go:embed all:default_spa
var defaultSPAFS embed.FS

const (
	spaManifestName       = "picdock-spa-theme.json"
	maxSPAUploadBytes     = 32 << 20 // 32 MB
	maxSPAFiles           = 500
	maxSPASingleFile      = 10 << 20 // 10 MB
	maxSPAExtractedSize   = 60 << 20 // 60 MB
	spaConfigManaged      = "managed"
	spaConfigRaw          = "raw"
	spaConfigRedirect     = "redirect"
	defaultSPAThemeShort  = "default"
)

var (
	allowedSPAExts = map[string]bool{
		".json": true, ".html": true, ".htm": true,
		".js": true, ".mjs": true, ".cjs": true, ".css": true,
		".png": true, ".jpg": true, ".jpeg": true, ".webp": true,
		".gif": true, ".svg": true, ".ico": true, ".avif": true,
		".woff": true, ".woff2": true, ".ttf": true, ".eot": true, ".otf": true,
		".map": true, ".txt": true, ".xml": true, ".webmanifest": true,
	}
	githubRepoURLPattern = regexp.MustCompile(`^/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)
)

type spaThemeConfigItem struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Required bool   `json:"required,omitempty"`
	Type     string `json:"type"` // string, number, select, switch, title, textbox, color
	Options  string `json:"options,omitempty"`
	Default  any    `json:"default,omitempty"`
	Help     string `json:"help,omitempty"`
}

type spaThemeConfiguration struct {
	Type string `json:"type"` // managed, raw, redirect
	Name string `json:"name,omitempty"`
	Data any    `json:"data,omitempty"`
}

type spaThemeManifest struct {
	Name          string                `json:"name"`
	Short         string                `json:"short"`
	Description   string                `json:"description"`
	Version       string                `json:"version"`
	Author        string                `json:"author"`
	URL           string                `json:"url"`
	Preview       string                `json:"preview"`
	Configuration spaThemeConfiguration `json:"configuration"`
}

type spaThemeView struct {
	Short         string                `json:"short"`
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Version       string                `json:"version"`
	Author        string                `json:"author"`
	URL           string                `json:"url"`
	PreviewURL    string                `json:"preview_url,omitempty"`
	Builtin       bool                  `json:"builtin"`
	Active        bool                  `json:"active"`
	Configuration spaThemeConfiguration `json:"configuration"`
	ConfigValues  map[string]any        `json:"config_values"`
}

func (s *Server) spaThemesRoot() string {
	return filepath.Join(s.cfg.UploadDir, ".spa-themes")
}

func (s *Server) spaThemeDir(short string) string {
	return filepath.Join(s.spaThemesRoot(), short)
}

func (m *spaThemeManifest) configType() string {
	t := strings.ToLower(strings.TrimSpace(m.Configuration.Type))
	if t == "" {
		return spaConfigManaged
	}
	return t
}

func validateSPAManifest(m *spaThemeManifest, allowDefault bool) error {
	m.Short = strings.ToLower(strings.TrimSpace(m.Short))
	m.Name = strings.TrimSpace(m.Name)
	if m.Short == "" {
		return problem(400, "invalid_spa_manifest", "清单缺少必填字段 short（主题标识）")
	}
	if !allowDefault && m.Short == defaultSPAThemeShort {
		return problem(400, "reserved_spa_short", "主题 short 不能使用保留名称 default")
	}
	if !skinIDPattern.MatchString(m.Short) {
		return problem(400, "invalid_spa_short", "主题 short 只能包含小写字母、数字、- 和 _（1–48 位）")
	}
	if m.Name == "" || len(m.Name) > 80 {
		return problem(400, "invalid_spa_manifest", "清单字段 name 长度需为 1–80 字节")
	}
	if len(m.Description) > 300 {
		m.Description = m.Description[:300]
	}
	if len(m.Author) > 80 {
		m.Author = m.Author[:80]
	}
	if len(m.Version) > 32 {
		m.Version = m.Version[:32]
	}
	switch m.configType() {
	case spaConfigManaged:
		m.Configuration.Type = spaConfigManaged
	case spaConfigRaw:
		m.Configuration.Type = spaConfigRaw
		str, ok := m.Configuration.Data.(string)
		if !ok || strings.TrimSpace(str) == "" {
			return problem(400, "invalid_spa_manifest", "raw 类型主题需要在 configuration.data 中提供 HTML 字符串")
		}
	case spaConfigRedirect:
		m.Configuration.Type = spaConfigRedirect
		target, ok := m.Configuration.Data.(string)
		target = strings.TrimSpace(target)
		if !ok || target == "" || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") || strings.Contains(target, "\\") || strings.Contains(target, "..") {
			return problem(400, "invalid_spa_manifest", "redirect 类型主题需要在 configuration.data 中提供安全的站内相对路径（以 / 开头）")
		}
		m.Configuration.Data = target
	default:
		return problem(400, "invalid_spa_manifest", "不支持的 configuration.type："+m.Configuration.Type)
	}
	return nil
}

func (s *Server) loadSPAManifest(short string) (spaThemeManifest, bool) {
	var raw []byte
	var err error
	if short == defaultSPAThemeShort {
		raw, err = fs.ReadFile(defaultSPAFS, "default_spa/"+spaManifestName)
	} else {
		if !skinIDPattern.MatchString(short) {
			return spaThemeManifest{}, false
		}
		raw, err = os.ReadFile(filepath.Join(s.spaThemeDir(short), spaManifestName))
	}
	if err != nil {
		return spaThemeManifest{}, false
	}
	var m spaThemeManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return spaThemeManifest{}, false
	}
	return m, true
}

func (s *Server) loadSPAConfigValues(ctx context.Context, short string) map[string]any {
	out := map[string]any{}
	var raw []byte
	if err := s.db.QueryRow(ctx, "SELECT config FROM spa_theme_configs WHERE short=$1", short).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func mergeSPAConfigDefaults(m spaThemeManifest, saved map[string]any) map[string]any {
	merged := map[string]any{}
	if m.configType() == spaConfigManaged {
		if rawItems, err := json.Marshal(m.Configuration.Data); err == nil {
			var items []spaThemeConfigItem
			if json.Unmarshal(rawItems, &items) == nil {
				for _, item := range items {
					if item.Key == "" || item.Type == "title" {
						continue
					}
					if item.Default != nil {
						merged[item.Key] = item.Default
					}
				}
			}
		}
	}
	for k, v := range saved {
		merged[k] = v
	}
	return merged
}

func (s *Server) listSPAThemes(w http.ResponseWriter, r *http.Request) error {
	cfg := s.loadSettings(r.Context())
	active := cfg.ActivePublicTheme
	if active == "" {
		active = defaultSPAThemeShort
	}

	views := []spaThemeView{}
	if def, ok := s.loadSPAManifest(defaultSPAThemeShort); ok {
		saved := s.loadSPAConfigValues(r.Context(), defaultSPAThemeShort)
		views = append(views, spaThemeView{
			Short:         defaultSPAThemeShort,
			Name:          def.Name,
			Description:   def.Description,
			Version:       def.Version,
			Author:        def.Author,
			URL:           def.URL,
			Builtin:       true,
			Active:        active == defaultSPAThemeShort,
			Configuration: def.Configuration,
			ConfigValues:  mergeSPAConfigDefaults(def, saved),
		})
	}

	entries, err := os.ReadDir(s.spaThemesRoot())
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			short := entry.Name()
			if short == defaultSPAThemeShort || !skinIDPattern.MatchString(short) {
				continue
			}
			m, ok := s.loadSPAManifest(short)
			if !ok {
				continue
			}
			previewURL := ""
			if p := strings.TrimSpace(m.Preview); p != "" {
				if rel, err := normalizeThemeRelPath(p); err == nil {
					if info, err := os.Stat(filepath.Join(s.spaThemeDir(short), filepath.FromSlash(rel))); err == nil && !info.IsDir() {
						previewURL = "/api/spa-themes/preview/" + short + "/" + rel
					}
				}
			}
			saved := s.loadSPAConfigValues(r.Context(), short)
			views = append(views, spaThemeView{
				Short:         short,
				Name:          m.Name,
				Description:   m.Description,
				Version:       m.Version,
				Author:        m.Author,
				URL:           m.URL,
				PreviewURL:    previewURL,
				Builtin:       false,
				Active:        active == short,
				Configuration: m.Configuration,
				ConfigValues:  mergeSPAConfigDefaults(m, saved),
			})
		}
	}
	return respond(w, 200, views)
}

type parsedSPAPack struct {
	manifest spaThemeManifest
	files    map[string][]byte
}

func parseSPAThemeZip(data []byte) (*parsedSPAPack, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, problem(400, "invalid_spa_zip", "压缩包格式无效，请上传标准 .zip SPA 主题包")
	}
	if len(zr.File) == 0 {
		return nil, problem(400, "empty_spa_zip", "SPA 主题包为空")
	}
	if len(zr.File) > maxSPAFiles {
		return nil, problem(400, "spa_too_many_files", fmt.Sprintf("SPA 主题包文件数量超过上限（最多 %d 个）", maxSPAFiles))
	}

	rawFiles := map[string][]byte{}
	var totalSize int64
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasSuffix(name, "/.DS_Store") || name == ".DS_Store" {
			continue
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, problem(400, "unsafe_spa_zip", "SPA 主题包不允许包含符号链接")
		}
		rel, err := normalizeThemeRelPath(name)
		if err != nil {
			return nil, problem(400, "unsafe_spa_zip", "SPA 主题包包含非法路径："+name)
		}
		ext := strings.ToLower(path.Ext(rel))
		if ext == "" || !allowedSPAExts[ext] {
			return nil, problem(400, "disallowed_spa_file", fmt.Sprintf("主题包不允许包含 %s 类型文件（%s）", ext, rel))
		}
		if f.UncompressedSize64 > maxSPASingleFile {
			return nil, problem(400, "spa_file_too_large", "单个文件不能超过 10 MB："+rel)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, problem(400, "invalid_spa_zip", "无法读取文件："+rel)
		}
		buf, err := io.ReadAll(io.LimitReader(rc, maxSPASingleFile+1))
		rc.Close()
		if err != nil {
			return nil, problem(400, "invalid_spa_zip", "读取文件失败："+rel)
		}
		if int64(len(buf)) > maxSPASingleFile {
			return nil, problem(400, "spa_file_too_large", "单个文件不能超过 10 MB："+rel)
		}
		totalSize += int64(len(buf))
		if totalSize > maxSPAExtractedSize {
			return nil, problem(400, "spa_too_large", "主题包解压总大小不能超过 60 MB")
		}
		rawFiles[rel] = buf
	}
	if len(rawFiles) == 0 {
		return nil, problem(400, "empty_spa_zip", "SPA 主题包内没有有效文件")
	}

	// Auto-strip single top-level wrapper folder (e.g., GitHub zipballs).
	files := rawFiles
	if _, ok := rawFiles[spaManifestName]; !ok {
		if _, okAlt := rawFiles["dist/index.html"]; !okAlt {
			var prefix string
			hasCommon := true
			for rel := range rawFiles {
				idx := strings.IndexByte(rel, '/')
				if idx <= 0 {
					hasCommon = false
					break
				}
				first := rel[:idx+1]
				if prefix == "" {
					prefix = first
				} else if prefix != first {
					hasCommon = false
					break
				}
			}
			if hasCommon && prefix != "" {
				stripped := make(map[string][]byte, len(rawFiles))
				for rel, buf := range rawFiles {
					stripped[strings.TrimPrefix(rel, prefix)] = buf
				}
				files = stripped
			}
		}
	}

	manifestBytes, ok := files[spaManifestName]
	if !ok {
		return nil, problem(400, "missing_spa_manifest", "主题包根目录缺少 "+spaManifestName+" 清单文件")
	}
	var m spaThemeManifest
	if err := json.Unmarshal(manifestBytes, &m); err != nil {
		return nil, problem(400, "invalid_spa_manifest", spaManifestName+" JSON 格式无效")
	}
	if err := validateSPAManifest(&m, false); err != nil {
		return nil, err
	}
	if _, ok := files["dist/index.html"]; !ok {
		return nil, problem(400, "missing_spa_index", "主题包缺少 dist/index.html 入口文件")
	}
	if m.Preview == "" {
		for _, cand := range []string{"preview.png", "preview.webp", "preview.jpg", "preview.jpeg", "preview.svg"} {
			if _, exists := files[cand]; exists {
				m.Preview = cand
				break
			}
		}
	}
	return &parsedSPAPack{manifest: m, files: files}, nil
}

func (s *Server) writeSPAThemeFiles(pack *parsedSPAPack) error {
	root := s.spaThemesRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(root, ".tmp-"+pack.manifest.Short+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	for rel, buf := range pack.files {
		target := filepath.Join(tmpDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, buf, 0o644); err != nil {
			return err
		}
	}
	// Ensure manifest with auto-detected preview is saved.
	if b, err := json.MarshalIndent(pack.manifest, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(tmpDir, spaManifestName), b, 0o644)
	}
	dest := s.spaThemeDir(pack.manifest.Short)
	backup := dest + ".bak-" + uuid.NewString()[:8]
	hadOld := false
	if _, err := os.Stat(dest); err == nil {
		if err := os.Rename(dest, backup); err != nil {
			return err
		}
		hadOld = true
	}
	if err := os.Rename(tmpDir, dest); err != nil {
		if hadOld {
			_ = os.Rename(backup, dest)
		}
		return err
	}
	if hadOld {
		_ = os.RemoveAll(backup)
	}
	return nil
}

func (s *Server) uploadSPATheme(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxSPAUploadBytes)
	if err := r.ParseMultipartForm(maxSPAUploadBytes); err != nil {
		return problem(400, "invalid_upload", "SPA 主题包过大或格式无效（最大 32 MB）")
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return problem(400, "missing_file", "请选择要上传的 .zip SPA 主题包")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSPAUploadBytes+1))
	if err != nil {
		return problem(400, "invalid_upload", "读取上传文件失败")
	}
	if len(data) > maxSPAUploadBytes {
		return problem(400, "spa_too_large", "SPA 主题包不能超过 32 MB")
	}
	pack, err := parseSPAThemeZip(data)
	if err != nil {
		return err
	}
	if err := s.writeSPAThemeFiles(pack); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{
		"short":       pack.manifest.Short,
		"name":        pack.manifest.Name,
		"version":     pack.manifest.Version,
		"author":      pack.manifest.Author,
		"description": pack.manifest.Description,
	})
}

func resolveGitHubSPADownloadURL(ctx context.Context, client *http.Client, raw string) (string, error) {
	u, err := validateGitHubDownloadURL(raw)
	if err != nil {
		return "", err
	}
	// If it's a GitHub repository root URL (https://github.com/owner/repo), fetch the latest release zip asset.
	if strings.EqualFold(u.Hostname(), "github.com") {
		if m := githubRepoURLPattern.FindStringSubmatch(u.Path); m != nil {
			apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", m[1], m[2])
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
			if err != nil {
				return "", problem(400, "invalid_theme_url", "仓库地址无效")
			}
			req.Header.Set("User-Agent", "PicDock/"+AppVersion)
			req.Header.Set("Accept", "application/vnd.github+json")
			resp, err := client.Do(req)
			if err != nil {
				return "", problem(502, "theme_download_failed", "查询 GitHub 最新 Release 失败")
			}
			defer resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return "", problem(502, "theme_download_failed", fmt.Sprintf("未找到可下载的 Release（HTTP %d）", resp.StatusCode))
			}
			var rel struct {
				ZipballURL string `json:"zipball_url"`
				Assets     []struct {
					Name               string `json:"name"`
					BrowserDownloadURL string `json:"browser_download_url"`
				} `json:"assets"`
			}
			if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
				return "", problem(502, "theme_download_failed", "解析 Release 信息失败")
			}
			for _, a := range rel.Assets {
				if strings.HasSuffix(strings.ToLower(a.Name), ".zip") && a.BrowserDownloadURL != "" {
					if _, err := validateGitHubDownloadURL(a.BrowserDownloadURL); err == nil {
						return a.BrowserDownloadURL, nil
					}
				}
			}
			if rel.ZipballURL != "" {
				if _, err := validateGitHubDownloadURL(rel.ZipballURL); err == nil {
					return rel.ZipballURL, nil
				}
			}
			return "", problem(404, "no_release_zip", "该仓库最新 Release 中未找到 .zip 主题包")
		}
	}
	return u.String(), nil
}

func (s *Server) installSPAThemeFromURL(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("too many redirects")
			}
			if _, err := validateGitHubDownloadURL(next.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	dlURL, err := resolveGitHubSPADownloadURL(ctx, client, req.URL)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return problem(400, "invalid_theme_url", "无效的下载地址")
	}
	httpReq.Header.Set("User-Agent", "PicDock/"+AppVersion)
	resp, err := client.Do(httpReq)
	if err != nil {
		return problem(502, "theme_download_failed", "下载远程 SPA 主题包失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return problem(502, "theme_download_failed", fmt.Sprintf("远程地址返回 HTTP %d", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSPAUploadBytes+1))
	if err != nil {
		return problem(502, "theme_download_failed", "读取远程 SPA 主题包失败")
	}
	if len(data) > maxSPAUploadBytes {
		return problem(400, "spa_too_large", "远程 SPA 主题包不能超过 32 MB")
	}
	pack, err := parseSPAThemeZip(data)
	if err != nil {
		return err
	}
	if err := s.writeSPAThemeFiles(pack); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{
		"short":       pack.manifest.Short,
		"name":        pack.manifest.Name,
		"version":     pack.manifest.Version,
		"author":      pack.manifest.Author,
		"description": pack.manifest.Description,
	})
}

func (s *Server) activateSPATheme(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Short string `json:"short"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	short := strings.ToLower(strings.TrimSpace(req.Short))
	if short == "" {
		short = defaultSPAThemeShort
	}
	if short != defaultSPAThemeShort {
		if !skinIDPattern.MatchString(short) {
			return problem(400, "invalid_spa_short", "主题标识无效")
		}
		if _, err := os.Stat(filepath.Join(s.spaThemeDir(short), "dist", "index.html")); err != nil {
			return problem(404, "spa_theme_not_found", "未找到该 SPA 主题或缺少 dist/index.html")
		}
	}
	if err := s.setSetting(r.Context(), "active_public_theme", short); err != nil {
		return err
	}
	return respond(w, 200, map[string]string{"active_public_theme": short})
}

func (s *Server) saveSPAThemeSettings(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Short string         `json:"short"`
		Data  map[string]any `json:"data"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	short := strings.ToLower(strings.TrimSpace(req.Short))
	if short == "" {
		short = defaultSPAThemeShort
	}
	if short != defaultSPAThemeShort && !skinIDPattern.MatchString(short) {
		return problem(400, "invalid_spa_short", "主题标识无效")
	}
	if _, ok := s.loadSPAManifest(short); !ok {
		return problem(404, "spa_theme_not_found", "主题不存在")
	}
	if req.Data == nil {
		req.Data = map[string]any{}
	}
	raw, err := json.Marshal(req.Data)
	if err != nil || len(raw) > 64*1024 {
		return problem(400, "invalid_spa_config", "主题配置内容无效或过大")
	}
	_, err = s.db.Exec(r.Context(), `
INSERT INTO spa_theme_configs(short, config, updated_at)
VALUES ($1, $2, NOW())
ON CONFLICT (short) DO UPDATE SET config=EXCLUDED.config, updated_at=NOW()`, short, raw)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"short": short, "config_values": req.Data})
}

func (s *Server) deleteSPATheme(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Short string `json:"short"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	short := strings.ToLower(strings.TrimSpace(req.Short))
	if short == defaultSPAThemeShort {
		return problem(400, "cannot_delete_default", "不能删除内置默认画廊主题")
	}
	if !skinIDPattern.MatchString(short) {
		return problem(400, "invalid_spa_short", "主题标识无效")
	}
	_ = os.RemoveAll(s.spaThemeDir(short))
	_, _ = s.db.Exec(r.Context(), "DELETE FROM spa_theme_configs WHERE short=$1", short)
	if s.loadSettings(r.Context()).ActivePublicTheme == short {
		_ = s.setSetting(r.Context(), "active_public_theme", defaultSPAThemeShort)
	}
	return respond(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) serveSPAThemePreview(w http.ResponseWriter, r *http.Request) error {
	short := strings.ToLower(strings.TrimSpace(r.PathValue("short")))
	if short == defaultSPAThemeShort || !skinIDPattern.MatchString(short) {
		return problem(404, "not_found", "预览图不存在")
	}
	rel, err := normalizeThemeRelPath(r.PathValue("path"))
	if err != nil {
		return problem(404, "not_found", "预览图不存在")
	}
	ext := strings.ToLower(path.Ext(rel))
	if !map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".svg": true}[ext] {
		return problem(404, "not_found", "预览图不存在")
	}
	base := s.spaThemeDir(short)
	full := filepath.Join(base, filepath.FromSlash(rel))
	check, err := filepath.Rel(base, full)
	if err != nil || strings.HasPrefix(check, "..") {
		return problem(404, "not_found", "预览图不存在")
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return problem(404, "not_found", "预览图不存在")
	}
	if ext == ".svg" {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, full)
	return nil
}

func (s *Server) downloadSPAThemeTemplate(w http.ResponseWriter, r *http.Request) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := fs.WalkDir(defaultSPAFS, "default_spa", func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, "default_spa/")
		content, err := fs.ReadFile(defaultSPAFS, p)
		if err != nil {
			return nil
		}
		if rel == spaManifestName {
			var m spaThemeManifest
			if json.Unmarshal(content, &m) == nil {
				m.Short = "my-spa-theme"
				m.Name = "我的自定义 SPA 画廊"
				m.Description = "基于 PicDock 默认画廊改造的可插拔 SPA 主题模板，可用 React/Vue/Svelte 替换 dist/ 目录"
				m.Author = "YourName"
				if out, err := json.MarshalIndent(m, "", "  "); err == nil {
					content = out
				}
			}
		}
		fw, err := zw.Create(rel)
		if err != nil {
			return err
		}
		_, err = fw.Write(content)
		return err
	})
	if err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="my-spa-theme.picdock-spa.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	_, err = w.Write(buf.Bytes())
	return err
}

func safeJSONForScript(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	s := string(b)
	s = strings.ReplaceAll(s, "</", `<\/`)
	s = strings.ReplaceAll(s, "<!--", `<\!--`)
	return s
}

func injectPublicSPAHTML(rawHTML string, cfg serverSettings, themeConfig map[string]any) string {
	titleEsc := html.EscapeString(cfg.PublicGalleryTitle)
	reTitle := regexp.MustCompile(`(?is)<title>.*?</title>`)
	if reTitle.MatchString(rawHTML) {
		rawHTML = reTitle.ReplaceAllString(rawHTML, "<title>"+titleEsc+"</title>")
	}
	siteData := map[string]any{
		"title":        cfg.PublicGalleryTitle,
		"subtitle":     cfg.PublicGallerySubtitle,
		"scope":        cfg.PublicGalleryScope,
		"active_theme": cfg.ActivePublicTheme,
		"version":      AppVersion,
	}
	injectHead := fmt.Sprintf(
		`<script>window.__PICDOCK_SITE__=%s;window.__PICDOCK_THEME_CONFIG__=%s;</script>%s`,
		safeJSONForScript(siteData),
		safeJSONForScript(themeConfig),
		cfg.PublicCustomHead,
	)
	if idx := strings.Index(strings.ToLower(rawHTML), "</head>"); idx >= 0 {
		rawHTML = rawHTML[:idx] + injectHead + rawHTML[idx:]
	} else {
		rawHTML = injectHead + rawHTML
	}
	if cfg.PublicCustomBody != "" {
		if idx := strings.LastIndex(strings.ToLower(rawHTML), "</body>"); idx >= 0 {
			rawHTML = rawHTML[:idx] + cfg.PublicCustomBody + rawHTML[idx:]
		} else {
			rawHTML += cfg.PublicCustomBody
		}
	}
	return rawHTML
}

func (s *Server) servePublicSPA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cfg := s.loadSettings(r.Context())
	if !cfg.PublicGalleryEnabled {
		// When public gallery is disabled, redirect root/unknown paths to the locked admin SPA.
		http.Redirect(w, r, "/admin/", http.StatusFound)
		return
	}

	active := cfg.ActivePublicTheme
	if active == "" {
		active = defaultSPAThemeShort
	}
	// Verify custom theme still exists; otherwise safely fall back to built-in default SPA.
	if active != defaultSPAThemeShort {
		if !skinIDPattern.MatchString(active) {
			active = defaultSPAThemeShort
		} else if _, err := os.Stat(filepath.Join(s.spaThemeDir(active), "dist", "index.html")); err != nil {
			active = defaultSPAThemeShort
		}
	}

	cleanURLPath := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(cleanURLPath, "/")

	// Serve static file from active theme's dist/ directory.
	if rel != "" && rel != "." && !strings.HasSuffix(cleanURLPath, "/") {
		if active != defaultSPAThemeShort {
			distDir := filepath.Join(s.spaThemeDir(active), "dist")
			candidate := filepath.Join(distDir, filepath.FromSlash(rel))
			if check, err := filepath.Rel(distDir, candidate); err == nil && !strings.HasPrefix(check, "..") {
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
					if ct := mime.TypeByExtension(strings.ToLower(path.Ext(rel))); ct != "" {
						w.Header().Set("Content-Type", ct)
					}
					if strings.HasPrefix(rel, "assets/") {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					} else {
						w.Header().Set("Cache-Control", "public, max-age=300")
					}
					w.Header().Set("X-Content-Type-Options", "nosniff")
					http.ServeFile(w, r, candidate)
					return
				}
			}
		} else {
			if data, err := fs.ReadFile(defaultSPAFS, "default_spa/dist/"+rel); err == nil {
				if ct := mime.TypeByExtension(strings.ToLower(path.Ext(rel))); ct != "" {
					w.Header().Set("Content-Type", ct)
				}
				w.Header().Set("Cache-Control", "public, max-age=300")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				_, _ = w.Write(data)
				return
			}
		}
	}

	// Missing hashed static asset -> 404 (don't return HTML for missing .js/.css).
	if ext := strings.ToLower(path.Ext(rel)); ext != "" && ext != ".html" {
		http.NotFound(w, r)
		return
	}

	// SPA entry fallback: inject site metadata & theme configuration into dist/index.html.
	var indexBytes []byte
	var err error
	if active != defaultSPAThemeShort {
		indexBytes, err = os.ReadFile(filepath.Join(s.spaThemeDir(active), "dist", "index.html"))
	} else {
		indexBytes, err = fs.ReadFile(defaultSPAFS, "default_spa/dist/index.html")
	}
	if err != nil {
		http.Error(w, "Theme index.html missing", http.StatusNotFound)
		return
	}
	manifest, _ := s.loadSPAManifest(active)
	saved := s.loadSPAConfigValues(r.Context(), active)
	themeConfig := mergeSPAConfigDefaults(manifest, saved)
	rendered := injectPublicSPAHTML(string(indexBytes), cfg, themeConfig)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Default built-in theme needs no external scripts unless admin injected custom head/body snippets.
	hasCustomInject := strings.TrimSpace(cfg.PublicCustomHead) != "" || strings.TrimSpace(cfg.PublicCustomBody) != ""
	if active == defaultSPAThemeShort && !hasCustomInject {
		w.Header().Set("Content-Security-Policy", "default-src 'self' data: blob:; img-src 'self' data: blob: http: https:; media-src 'self' blob: http: https:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; connect-src 'self'; object-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'self'")
	} else {
		w.Header().Set("Content-Security-Policy", "default-src 'self' https: http: data: blob:; img-src 'self' data: blob: http: https:; media-src 'self' blob: http: https:; script-src 'self' 'unsafe-inline' https:; style-src 'self' 'unsafe-inline' https:; font-src 'self' data: https:; connect-src 'self' https:; object-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'self'")
	}
	_, _ = w.Write([]byte(rendered))
}
