package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	themeManifestName     = "picdock-theme.json"
	maxThemeUploadBytes   = 12 << 20 // 12 MB
	maxThemeFiles         = 100
	maxThemeSingleFile    = 5 << 20  // 5 MB
	maxThemeExtractedSize = 20 << 20 // 20 MB
	maxThemeCSSBytes      = 64 << 10 // 64 KB
	maxThemeConfigFields  = 40
)

var (
	skinIDPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
	configKeyPattern     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	reservedSkinIDs      = map[string]bool{"magazine": true, "soft": true, "dark": true, "dense": true, "photo": true, "system": true}
	allowedSkinLayouts   = map[string]bool{"sidebar": true, "topbar": true}
	allowedSkinDensities = map[string]bool{"compact": true, "normal": true, "spacious": true}
	allowedSkinFonts     = map[string]bool{"sans": true, "serif": true, "mono": true}
	allowedSkinSurfaces    = map[string]bool{"border": true, "flat": true, "shadow": true, "glass": true}
	allowedGalleryLayouts  = map[string]bool{"grid": true, "editorial": true, "hero": true, "mosaic": true, "rows": true}
	allowedNavStyles       = map[string]bool{"default": true, "floating": true, "slim": true, "editorial": true}
	allowedControlShapes   = map[string]bool{"default": true, "sharp": true, "compact": true, "rounded": true, "pill": true}
	allowedAssetExts     = map[string]string{
		".json":  "application/json; charset=utf-8",
		".css":   "text/css; charset=utf-8",
		".png":   "image/png",
		".jpg":   "image/jpeg",
		".jpeg":  "image/jpeg",
		".webp":  "image/webp",
		".avif":  "image/avif",
		".gif":   "image/gif",
		".svg":   "image/svg+xml",
		".woff2": "font/woff2",
	}
	allowedGitHubHosts = map[string]bool{
		"github.com":                    true,
		"raw.githubusercontent.com":     true,
		"codeload.github.com":           true,
		"objects.githubusercontent.com": true,
		"api.github.com":                true,
	}
	allowedSkinTokens = map[string]bool{
		"--bg": true, "--bg-subtle": true, "--surface": true, "--surface-hover": true,
		"--ink": true, "--ink-secondary": true, "--muted": true,
		"--border": true, "--border-strong": true,
		"--accent": true, "--accent-hover": true, "--accent-ink": true, "--accent-soft": true,
		"--danger": true, "--danger-soft": true,
		"--ok": true, "--ok-soft": true,
		"--warn": true, "--warn-soft": true,
		"--sidebar-bg": true, "--sidebar-ink": true, "--sidebar-muted": true,
		"--sidebar-hover": true, "--sidebar-border": true,
		"--sidebar-active": true, "--sidebar-active-ink": true,
		"--radius-sm": true, "--radius": true, "--radius-lg": true,
		"--font": true, "--font-display": true,
		"--shadow-sm": true, "--shadow-md": true, "--shadow-lg": true,
	}
	dangerousCSSPatterns = []string{"@import", "expression(", "javascript:", "behavior:", "-moz-binding", "<", ">"}
)

type skinConfigOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type skinConfigField struct {
	Key     string             `json:"key"`
	Label   string             `json:"label"`
	Type    string             `json:"type"` // color, select, boolean, range, text
	Help    string             `json:"help,omitempty"`
	CSSVar  string             `json:"css_var,omitempty"`
	Unit    string             `json:"unit,omitempty"`
	Default any                `json:"default,omitempty"`
	Options []skinConfigOption `json:"options,omitempty"`
	Min     *float64           `json:"min,omitempty"`
	Max     *float64           `json:"max,omitempty"`
	Step    *float64           `json:"step,omitempty"`
}

type skinPayload struct {
	Author           string            `json:"author,omitempty"`
	Version          string            `json:"version,omitempty"`
	Preview          string            `json:"preview,omitempty"`
	Layout           string            `json:"layout,omitempty"`
	Density          string            `json:"density,omitempty"`
	Font             string            `json:"font,omitempty"`
	SurfaceStyle     string            `json:"surface_style,omitempty"`
	GalleryLayout    string            `json:"gallery_layout,omitempty"`
	NavStyle         string            `json:"nav_style,omitempty"`
	ControlShape     string            `json:"control_shape,omitempty"`
	Variables        map[string]string `json:"variables"`
	Wallpaper        string            `json:"wallpaper"`
	WallpaperBlur    int               `json:"wallpaper_blur"`
	WallpaperOpacity int               `json:"wallpaper_opacity"`
	CustomCSS        string            `json:"custom_css"`
	ConfigSchema     []skinConfigField `json:"config_schema,omitempty"`
	ConfigValues     map[string]any    `json:"config_values,omitempty"`
	HasAssets        bool              `json:"has_assets,omitempty"`
	CSSFile          string            `json:"css_file,omitempty"`
}

type skinView struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Mode             string            `json:"mode"`
	Author           string            `json:"author,omitempty"`
	Version          string            `json:"version,omitempty"`
	Preview          string            `json:"preview,omitempty"`
	Layout           string            `json:"layout"`
	Density          string            `json:"density"`
	Font             string            `json:"font"`
	SurfaceStyle     string            `json:"surface_style"`
	GalleryLayout    string            `json:"gallery_layout"`
	NavStyle         string            `json:"nav_style"`
	ControlShape     string            `json:"control_shape"`
	Variables        map[string]string `json:"variables"`
	Wallpaper        string            `json:"wallpaper"`
	WallpaperBlur    int               `json:"wallpaper_blur"`
	WallpaperOpacity int               `json:"wallpaper_opacity"`
	CustomCSS        string            `json:"custom_css"`
	ConfigSchema     []skinConfigField `json:"config_schema,omitempty"`
	ConfigValues     map[string]any    `json:"config_values,omitempty"`
	HasAssets        bool              `json:"has_assets"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type themeManifest struct {
	Schema           string            `json:"schema"`
	ID               string            `json:"id"`
	Short            string            `json:"short"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Author           string            `json:"author"`
	Version          string            `json:"version"`
	Mode             string            `json:"mode"`
	Preview          string            `json:"preview"`
	Layout           string            `json:"layout"`
	Density          string            `json:"density"`
	Font             string            `json:"font"`
	SurfaceStyle     string            `json:"surface_style"`
	GalleryLayout    string            `json:"gallery_layout"`
	NavStyle         string            `json:"nav_style"`
	ControlShape     string            `json:"control_shape"`
	CSSFile          string            `json:"css_file"`
	Variables        map[string]string `json:"variables"`
	Wallpaper        string            `json:"wallpaper"`
	WallpaperBlur    int               `json:"wallpaper_blur"`
	WallpaperOpacity *int              `json:"wallpaper_opacity"`
	CustomCSS        string            `json:"custom_css"`
	ConfigSchema     []skinConfigField `json:"config_schema"`
	ConfigValues     map[string]any    `json:"config_values"`
}

func (s *Server) themesRootDir() string {
	return filepath.Join(s.cfg.UploadDir, ".themes")
}

func (s *Server) themeDir(id string) string {
	return filepath.Join(s.themesRootDir(), id)
}

func safeAssetURL(id, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 500 {
		return "", problem(400, "invalid_skin_asset", "资源地址过长")
	}
	if strings.ContainsAny(trimmed, `"'\<>()`) {
		return "", problem(400, "invalid_skin_asset", "资源路径包含非法字符")
	}
	if strings.HasPrefix(trimmed, "/i/") || strings.HasPrefix(trimmed, "/t/") || strings.HasPrefix(trimmed, "/theme-assets/") {
		if strings.Contains(trimmed, "..") {
			return "", problem(400, "invalid_skin_asset", "资源路径不允许包含 ..")
		}
		return trimmed, nil
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "http://") || strings.HasPrefix(strings.ToLower(trimmed), "https://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return "", problem(400, "invalid_skin_asset", "资源 URL 格式无效")
		}
		return trimmed, nil
	}
	if id != "" {
		rel, err := normalizeThemeRelPath(trimmed)
		if err != nil {
			return "", problem(400, "invalid_skin_asset", "主题包内部资源路径无效")
		}
		return "/theme-assets/" + id + "/" + rel, nil
	}
	return "", problem(400, "invalid_skin_asset", "资源地址必须是合法的 http(s) URL 或站内路径")
}

func normalizeThemeRelPath(raw string) (string, error) {
	p := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" || strings.Contains(p, "\x00") {
		return "", errors.New("empty path")
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", errors.New("path traversal")
	}
	if len(cleaned) > 200 {
		return "", errors.New("path too long")
	}
	return cleaned, nil
}

func validateCSSContent(cssText string) error {
	if len(cssText) > maxThemeCSSBytes {
		return problem(400, "invalid_skin_css", "自定义 CSS 不能超过 64 KB")
	}
	lowerCSS := strings.ToLower(cssText)
	for _, pat := range dangerousCSSPatterns {
		if strings.Contains(lowerCSS, pat) {
			return problem(400, "unsafe_skin_css", "自定义 CSS 不允许包含 "+pat)
		}
	}
	return nil
}

func sanitizeConfigSchema(raw []skinConfigField) []skinConfigField {
	if len(raw) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]skinConfigField, 0, len(raw))
	for _, f := range raw {
		if len(out) >= maxThemeConfigFields {
			break
		}
		key := strings.ToLower(strings.TrimSpace(f.Key))
		if !configKeyPattern.MatchString(key) || seen[key] {
			continue
		}
		label := strings.TrimSpace(f.Label)
		if label == "" || len(label) > 60 {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(f.Type))
		switch typ {
		case "color", "select", "boolean", "range", "text":
		default:
			continue
		}
		field := skinConfigField{
			Key:    key,
			Label:  label,
			Type:   typ,
			Help:   strings.TrimSpace(f.Help),
			Unit:   strings.TrimSpace(f.Unit),
			Min:    f.Min,
			Max:    f.Max,
			Step:   f.Step,
			Default: f.Default,
		}
		if len(field.Help) > 160 {
			field.Help = field.Help[:160]
		}
		if len(field.Unit) > 10 || strings.ContainsAny(field.Unit, "<>;{}()") {
			field.Unit = ""
		}
		cssVar := strings.TrimSpace(f.CSSVar)
		if strings.HasPrefix(cssVar, "--") && regexp.MustCompile(`^--[a-z][a-z0-9-]{0,40}$`).MatchString(cssVar) {
			field.CSSVar = cssVar
		}
		if typ == "select" {
			opts := make([]skinConfigOption, 0, len(f.Options))
			for _, o := range f.Options {
				val := strings.TrimSpace(o.Value)
				lbl := strings.TrimSpace(o.Label)
				if val == "" || len(val) > 80 || strings.ContainsAny(val, "<>;{}") {
					continue
				}
				if lbl == "" || len(lbl) > 60 {
					lbl = val
				}
				opts = append(opts, skinConfigOption{Label: lbl, Value: val})
			}
			if len(opts) == 0 {
				continue
			}
			field.Options = opts
		}
		seen[key] = true
		out = append(out, field)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sanitizeConfigValues(schema []skinConfigField, raw map[string]any) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	allowedKeys := map[string]skinConfigField{}
	for _, f := range schema {
		allowedKeys[f.Key] = f
	}
	out := map[string]any{}
	for k, v := range raw {
		key := strings.ToLower(strings.TrimSpace(k))
		if !configKeyPattern.MatchString(key) {
			continue
		}
		if len(allowedKeys) > 0 {
			f, ok := allowedKeys[key]
			if !ok {
				continue
			}
			switch f.Type {
			case "boolean":
				if b, ok := v.(bool); ok {
					out[key] = b
				}
			case "range":
				var num float64
				switch n := v.(type) {
				case float64:
					num = n
				case int:
					num = float64(n)
				case string:
					parsed, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
					if err != nil {
						continue
					}
					num = parsed
				default:
					continue
				}
				if f.Min != nil && num < *f.Min {
					num = *f.Min
				}
				if f.Max != nil && num > *f.Max {
					num = *f.Max
				}
				out[key] = num
			default:
				str := strings.TrimSpace(fmt.Sprint(v))
				if len(str) > 160 || strings.ContainsAny(str, "<>;{}") {
					continue
				}
				lower := strings.ToLower(str)
				if strings.Contains(lower, "javascript:") || strings.Contains(lower, "expression(") || strings.Contains(lower, "url(") || strings.Contains(lower, "@import") {
					continue
				}
				out[key] = str
			}
			continue
		}
		// Without schema, store safe primitives only.
		switch val := v.(type) {
		case bool, float64, int:
			out[key] = val
		case string:
			str := strings.TrimSpace(val)
			if len(str) > 160 || strings.ContainsAny(str, "<>;{}") {
				continue
			}
			out[key] = str
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func validateSkinInput(id, name, desc, mode string, payload skinPayload) (string, string, string, string, skinPayload, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		id = "skin-" + uuid.NewString()[:8]
	}
	if !skinIDPattern.MatchString(id) {
		return "", "", "", "", payload, problem(400, "invalid_skin_id", "皮肤 ID 只能包含小写字母、数字、- 和 _，长度 1–48 位")
	}
	if reservedSkinIDs[id] {
		return "", "", "", "", payload, problem(400, "reserved_skin_id", "皮肤 ID 不能与内置皮肤重名（magazine、soft、dark、dense、photo、system）")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 {
		return "", "", "", "", payload, problem(400, "invalid_skin_name", "皮肤名称长度需为 1–60 字节")
	}
	desc = strings.TrimSpace(desc)
	if len(desc) > 240 {
		return "", "", "", "", payload, problem(400, "invalid_skin_desc", "皮肤简介不能超过 240 字节")
	}
	if mode != "light" && mode != "dark" {
		mode = "light"
	}
	author := strings.TrimSpace(payload.Author)
	if len(author) > 60 {
		author = author[:60]
	}
	version := strings.TrimSpace(payload.Version)
	if len(version) > 24 {
		version = version[:24]
	}
	layout := strings.ToLower(strings.TrimSpace(payload.Layout))
	if !allowedSkinLayouts[layout] {
		layout = "sidebar"
	}
	density := strings.ToLower(strings.TrimSpace(payload.Density))
	if !allowedSkinDensities[density] {
		density = "normal"
	}
	font := strings.ToLower(strings.TrimSpace(payload.Font))
	if !allowedSkinFonts[font] {
		font = "sans"
	}
	surfaceStyle := strings.ToLower(strings.TrimSpace(payload.SurfaceStyle))
	if !allowedSkinSurfaces[surfaceStyle] {
		surfaceStyle = "border"
	}
	galleryLayout := strings.ToLower(strings.TrimSpace(payload.GalleryLayout))
	if !allowedGalleryLayouts[galleryLayout] {
		galleryLayout = "grid"
	}
	navStyle := strings.ToLower(strings.TrimSpace(payload.NavStyle))
	if !allowedNavStyles[navStyle] {
		navStyle = "default"
	}
	controlShape := strings.ToLower(strings.TrimSpace(payload.ControlShape))
	if !allowedControlShapes[controlShape] {
		controlShape = "default"
	}
	cleanVars := map[string]string{}
	for k, v := range payload.Variables {
		key := strings.TrimSpace(k)
		if !allowedSkinTokens[key] {
			continue
		}
		val := strings.TrimSpace(v)
		if val == "" || len(val) > 220 {
			continue
		}
		lower := strings.ToLower(val)
		if strings.ContainsAny(val, "<>;{}") || strings.Contains(lower, "javascript:") || strings.Contains(lower, "expression(") || strings.Contains(lower, "url(") || strings.Contains(lower, "@import") {
			return "", "", "", "", payload, problem(400, "invalid_skin_token", "皮肤变量 "+key+" 包含不允许的字符")
		}
		cleanVars[key] = val
	}
	wp, err := safeAssetURL("", payload.Wallpaper)
	if err != nil {
		return "", "", "", "", payload, problem(400, "invalid_wallpaper", "壁纸地址必须是合法的 http(s) URL 或站内 /i/、/theme-assets/ 路径")
	}
	preview, err := safeAssetURL("", payload.Preview)
	if err != nil {
		return "", "", "", "", payload, problem(400, "invalid_preview", "预览图地址必须是合法的 http(s) URL 或站内路径")
	}
	blur := payload.WallpaperBlur
	if blur < 0 {
		blur = 0
	} else if blur > 24 {
		blur = 24
	}
	opacity := payload.WallpaperOpacity
	if opacity < 0 {
		opacity = 0
	} else if opacity > 95 {
		opacity = 95
	}
	if err := validateCSSContent(payload.CustomCSS); err != nil {
		return "", "", "", "", payload, err
	}
	cleanSchema := sanitizeConfigSchema(payload.ConfigSchema)
	cleanValues := sanitizeConfigValues(cleanSchema, payload.ConfigValues)
	return id, name, desc, mode, skinPayload{
		Author:           author,
		Version:          version,
		Preview:          preview,
		Layout:           layout,
		Density:          density,
		Font:             font,
		SurfaceStyle:     surfaceStyle,
		GalleryLayout:    galleryLayout,
		NavStyle:         navStyle,
		ControlShape:     controlShape,
		Variables:        cleanVars,
		Wallpaper:        wp,
		WallpaperBlur:    blur,
		WallpaperOpacity: opacity,
		CustomCSS:        payload.CustomCSS,
		ConfigSchema:     cleanSchema,
		ConfigValues:     cleanValues,
		HasAssets:        payload.HasAssets,
		CSSFile:          strings.TrimSpace(payload.CSSFile),
	}, nil
}

func payloadToSkinView(id, name, desc, mode string, p skinPayload, created, updated time.Time) skinView {
	if p.Variables == nil {
		p.Variables = map[string]string{}
	}
	layout := p.Layout
	if !allowedSkinLayouts[layout] {
		layout = "sidebar"
	}
	density := p.Density
	if !allowedSkinDensities[density] {
		density = "normal"
	}
	font := p.Font
	if !allowedSkinFonts[font] {
		font = "sans"
	}
	surfaceStyle := p.SurfaceStyle
	if !allowedSkinSurfaces[surfaceStyle] {
		surfaceStyle = "border"
	}
	galleryLayout := p.GalleryLayout
	if !allowedGalleryLayouts[galleryLayout] {
		galleryLayout = "grid"
	}
	navStyle := p.NavStyle
	if !allowedNavStyles[navStyle] {
		navStyle = "default"
	}
	controlShape := p.ControlShape
	if !allowedControlShapes[controlShape] {
		controlShape = "default"
	}
	return skinView{
		ID:               id,
		Name:             name,
		Description:      desc,
		Mode:             mode,
		Author:           p.Author,
		Version:          p.Version,
		Preview:          p.Preview,
		Layout:           layout,
		Density:          density,
		Font:             font,
		SurfaceStyle:     surfaceStyle,
		GalleryLayout:    galleryLayout,
		NavStyle:         navStyle,
		ControlShape:     controlShape,
		Variables:        p.Variables,
		Wallpaper:        p.Wallpaper,
		WallpaperBlur:    p.WallpaperBlur,
		WallpaperOpacity: p.WallpaperOpacity,
		CustomCSS:        p.CustomCSS,
		ConfigSchema:     p.ConfigSchema,
		ConfigValues:     p.ConfigValues,
		HasAssets:        p.HasAssets,
		CreatedAt:        created,
		UpdatedAt:        updated,
	}
}

func (s *Server) upsertSkin(ctx context.Context, id, name, desc, mode string, clean skinPayload) (skinView, error) {
	raw, err := json.Marshal(clean)
	if err != nil {
		return skinView{}, err
	}
	var outID, outName, outDesc, outMode string
	var savedRaw []byte
	var created, updated time.Time
	err = s.db.QueryRow(ctx, `
INSERT INTO skins(id, name, description, mode, payload, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  mode = EXCLUDED.mode,
  payload = EXCLUDED.payload,
  updated_at = NOW()
RETURNING id, name, description, mode, payload, created_at, updated_at`,
		id, name, desc, mode, raw,
	).Scan(&outID, &outName, &outDesc, &outMode, &savedRaw, &created, &updated)
	if err != nil {
		return skinView{}, err
	}
	return payloadToSkinView(outID, outName, outDesc, outMode, clean, created, updated), nil
}

func (s *Server) listSkins(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), "SELECT id, name, description, mode, payload, created_at, updated_at FROM skins ORDER BY updated_at DESC, created_at DESC")
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []skinView{}
	for rows.Next() {
		var id, name, desc, mode string
		var raw []byte
		var created, updated time.Time
		if err := rows.Scan(&id, &name, &desc, &mode, &raw, &created, &updated); err != nil {
			return err
		}
		var p skinPayload
		_ = json.Unmarshal(raw, &p)
		list = append(list, payloadToSkinView(id, name, desc, mode, p, created, updated))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func (s *Server) saveSkin(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID               string            `json:"id"`
		Name             string            `json:"name"`
		Description      string            `json:"description"`
		Mode             string            `json:"mode"`
		Author           string            `json:"author"`
		Version          string            `json:"version"`
		Preview          string            `json:"preview"`
		Layout           string            `json:"layout"`
		Density          string            `json:"density"`
		Font             string            `json:"font"`
		SurfaceStyle     string            `json:"surface_style"`
		GalleryLayout    string            `json:"gallery_layout"`
		NavStyle         string            `json:"nav_style"`
		ControlShape     string            `json:"control_shape"`
		Variables        map[string]string `json:"variables"`
		Wallpaper        string            `json:"wallpaper"`
		WallpaperBlur    int               `json:"wallpaper_blur"`
		WallpaperOpacity int               `json:"wallpaper_opacity"`
		CustomCSS        string            `json:"custom_css"`
		ConfigSchema     []skinConfigField `json:"config_schema"`
		ConfigValues     map[string]any    `json:"config_values"`
		HasAssets        bool              `json:"has_assets"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	// Preserve existing asset flag / schema if updating an existing theme pack.
	hasAssets := req.HasAssets
	schema := req.ConfigSchema
	if req.ID != "" {
		existingID := strings.ToLower(strings.TrimSpace(req.ID))
		var existingRaw []byte
		if err := s.db.QueryRow(r.Context(), "SELECT payload FROM skins WHERE id=$1", existingID).Scan(&existingRaw); err == nil {
			var existing skinPayload
			if json.Unmarshal(existingRaw, &existing) == nil {
				if existing.HasAssets {
					hasAssets = true
				}
				if len(schema) == 0 && len(existing.ConfigSchema) > 0 {
					schema = existing.ConfigSchema
				}
			}
		}
	}
	id, name, desc, mode, clean, err := validateSkinInput(req.ID, req.Name, req.Description, req.Mode, skinPayload{
		Author:           req.Author,
		Version:          req.Version,
		Preview:          req.Preview,
		Layout:           req.Layout,
		Density:          req.Density,
		Font:             req.Font,
		SurfaceStyle:     req.SurfaceStyle,
		GalleryLayout:    req.GalleryLayout,
		NavStyle:         req.NavStyle,
		ControlShape:     req.ControlShape,
		Variables:        req.Variables,
		Wallpaper:        req.Wallpaper,
		WallpaperBlur:    req.WallpaperBlur,
		WallpaperOpacity: req.WallpaperOpacity,
		CustomCSS:        req.CustomCSS,
		ConfigSchema:     schema,
		ConfigValues:     req.ConfigValues,
		HasAssets:        hasAssets,
	})
	if err != nil {
		return err
	}
	out, err := s.upsertSkin(r.Context(), id, name, desc, mode, clean)
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func (s *Server) deleteSkin(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	id := strings.ToLower(strings.TrimSpace(req.ID))
	if !skinIDPattern.MatchString(id) || reservedSkinIDs[id] {
		return problem(400, "invalid_skin_id", "皮肤 ID 无效")
	}
	if _, err := s.db.Exec(r.Context(), "DELETE FROM skins WHERE id=$1", id); err != nil {
		return err
	}
	_ = os.RemoveAll(s.themeDir(id))
	return respond(w, 200, map[string]bool{"deleted": true})
}

type parsedThemePack struct {
	id      string
	name    string
	desc    string
	mode    string
	payload skinPayload
	files   map[string][]byte // normalized rel path -> bytes
}

func parseThemeZipBytes(data []byte) (*parsedThemePack, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, problem(400, "invalid_theme_zip", "压缩包格式无效，请上传标准 .zip 主题包")
	}
	if len(zr.File) == 0 {
		return nil, problem(400, "empty_theme_zip", "主题压缩包为空")
	}
	if len(zr.File) > maxThemeFiles {
		return nil, problem(400, "theme_too_many_files", fmt.Sprintf("主题包文件数量超出上限（最多 %d 个）", maxThemeFiles))
	}

	// Collect regular files, skipping macOS metadata junk.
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
			return nil, problem(400, "unsafe_theme_zip", "主题包不允许包含符号链接")
		}
		rel, err := normalizeThemeRelPath(name)
		if err != nil {
			return nil, problem(400, "unsafe_theme_zip", "主题包包含非法文件路径："+name)
		}
		ext := strings.ToLower(path.Ext(rel))
		if _, ok := allowedAssetExts[ext]; !ok {
			return nil, problem(400, "disallowed_theme_file", fmt.Sprintf("出于安全考虑，主题包不允许包含 %s 文件（%s）", ext, rel))
		}
		if f.UncompressedSize64 > maxThemeSingleFile {
			return nil, problem(400, "theme_file_too_large", "主题包内单个文件不能超过 5 MB："+rel)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, problem(400, "invalid_theme_zip", "无法读取主题包文件："+rel)
		}
		limited := io.LimitReader(rc, maxThemeSingleFile+1)
		buf, err := io.ReadAll(limited)
		rc.Close()
		if err != nil {
			return nil, problem(400, "invalid_theme_zip", "读取主题包文件失败："+rel)
		}
		if int64(len(buf)) > maxThemeSingleFile {
			return nil, problem(400, "theme_file_too_large", "主题包内单个文件不能超过 5 MB："+rel)
		}
		totalSize += int64(len(buf))
		if totalSize > maxThemeExtractedSize {
			return nil, problem(400, "theme_too_large", "主题包解压总大小不能超过 20 MB")
		}
		rawFiles[rel] = buf
	}
	if len(rawFiles) == 0 {
		return nil, problem(400, "empty_theme_zip", "主题包内没有有效文件")
	}

	// Auto-strip a single top-level wrapper folder (e.g., GitHub zipball or zipped folder).
	files := rawFiles
	if _, ok := rawFiles[themeManifestName]; !ok {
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

	manifestBytes, ok := files[themeManifestName]
	if !ok {
		return nil, problem(400, "missing_manifest", "主题包根目录缺少 "+themeManifestName+" 清单文件")
	}
	var m themeManifest
	if err := json.Unmarshal(manifestBytes, &m); err != nil {
		return nil, problem(400, "invalid_manifest", themeManifestName+" JSON 格式无效")
	}
	id := strings.TrimSpace(m.ID)
	if id == "" {
		id = strings.TrimSpace(m.Short)
	}
	opacity := 35
	if m.WallpaperOpacity != nil {
		opacity = *m.WallpaperOpacity
	}

	// Merge optional external CSS file.
	cssText := m.CustomCSS
	cssFile := strings.TrimSpace(m.CSSFile)
	if cssFile == "" {
		if _, exists := files["theme.css"]; exists {
			cssFile = "theme.css"
		}
	}
	if cssFile != "" {
		normCSS, err := normalizeThemeRelPath(cssFile)
		if err != nil {
			return nil, problem(400, "invalid_manifest", "css_file 路径无效")
		}
		cssBytes, exists := files[normCSS]
		if !exists {
			return nil, problem(400, "missing_css_file", "清单指定的 CSS 文件不存在："+normCSS)
		}
		if strings.TrimSpace(cssText) != "" {
			cssText = string(cssBytes) + "\n" + cssText
		} else {
			cssText = string(cssBytes)
		}
	}
	if err := validateCSSContent(cssText); err != nil {
		return nil, err
	}
	// Also validate any other .css files stored inside the archive.
	for rel, buf := range files {
		if strings.EqualFold(path.Ext(rel), ".css") {
			if err := validateCSSContent(string(buf)); err != nil {
				return nil, err
			}
		}
	}

	// Preliminary ID check before resolving internal asset URLs.
	normID := strings.ToLower(strings.TrimSpace(id))
	if normID == "" {
		normID = "skin-" + uuid.NewString()[:8]
	}
	if !skinIDPattern.MatchString(normID) {
		return nil, problem(400, "invalid_skin_id", "主题 ID 只能包含小写字母、数字、- 和 _，长度 1–48 位")
	}
	if reservedSkinIDs[normID] {
		return nil, problem(400, "reserved_skin_id", "主题 ID 不能与内置皮肤重名")
	}

	previewRaw := strings.TrimSpace(m.Preview)
	if previewRaw == "" {
		for _, candidate := range []string{"preview.png", "preview.webp", "preview.avif", "preview.jpg", "preview.jpeg", "preview.svg"} {
			if _, exists := files[candidate]; exists {
				previewRaw = candidate
				break
			}
		}
	}
	previewURL, err := safeAssetURL(normID, previewRaw)
	if err != nil {
		return nil, problem(400, "invalid_preview", "预览图路径无效")
	}
	if strings.HasPrefix(previewURL, "/theme-assets/"+normID+"/") {
		rel := strings.TrimPrefix(previewURL, "/theme-assets/"+normID+"/")
		if _, exists := files[rel]; !exists {
			return nil, problem(400, "missing_preview", "清单指定的预览图不存在："+rel)
		}
	}

	wallpaperURL, err := safeAssetURL(normID, m.Wallpaper)
	if err != nil {
		return nil, problem(400, "invalid_wallpaper", "壁纸路径无效")
	}
	if strings.HasPrefix(wallpaperURL, "/theme-assets/"+normID+"/") {
		rel := strings.TrimPrefix(wallpaperURL, "/theme-assets/"+normID+"/")
		if _, exists := files[rel]; !exists {
			return nil, problem(400, "missing_wallpaper", "清单指定的壁纸文件不存在："+rel)
		}
	}

	validID, validName, validDesc, validMode, clean, err := validateSkinInput(normID, m.Name, m.Description, m.Mode, skinPayload{
		Author:           m.Author,
		Version:          m.Version,
		Preview:          previewURL,
		Layout:           m.Layout,
		Density:          m.Density,
		Font:             m.Font,
		SurfaceStyle:     m.SurfaceStyle,
		GalleryLayout:    m.GalleryLayout,
		NavStyle:         m.NavStyle,
		ControlShape:     m.ControlShape,
		Variables:        m.Variables,
		Wallpaper:        wallpaperURL,
		WallpaperBlur:    m.WallpaperBlur,
		WallpaperOpacity: opacity,
		CustomCSS:        cssText,
		ConfigSchema:     m.ConfigSchema,
		ConfigValues:     m.ConfigValues,
		HasAssets:        true,
		CSSFile:          cssFile,
	})
	if err != nil {
		return nil, err
	}
	return &parsedThemePack{
		id:      validID,
		name:    validName,
		desc:    validDesc,
		mode:    validMode,
		payload: clean,
		files:   files,
	}, nil
}

func (s *Server) writeThemeAssets(pack *parsedThemePack) error {
	root := s.themesRootDir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(root, ".tmp-"+pack.id+"-*")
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
	dest := s.themeDir(pack.id)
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

func (s *Server) installThemeBytes(ctx context.Context, filename string, data []byte) (skinView, error) {
	lowerName := strings.ToLower(filename)
	trimmed := bytes.TrimSpace(data)
	isZip := strings.HasSuffix(lowerName, ".zip") || (len(trimmed) >= 4 && bytes.HasPrefix(trimmed, []byte("PK\x03\x04")))
	if isZip {
		pack, err := parseThemeZipBytes(data)
		if err != nil {
			return skinView{}, err
		}
		if err := s.writeThemeAssets(pack); err != nil {
			return skinView{}, err
		}
		return s.upsertSkin(ctx, pack.id, pack.name, pack.desc, pack.mode, pack.payload)
	}
	// Fallback: JSON skin pack.
	var m themeManifest
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return skinView{}, problem(400, "invalid_theme_file", "无法解析主题包文件，仅支持 .zip 或 .json")
	}
	id := strings.TrimSpace(m.ID)
	if id == "" {
		id = strings.TrimSpace(m.Short)
	}
	opacity := 35
	if m.WallpaperOpacity != nil {
		opacity = *m.WallpaperOpacity
	}
	validID, validName, validDesc, validMode, clean, err := validateSkinInput(id, m.Name, m.Description, m.Mode, skinPayload{
		Author:           m.Author,
		Version:          m.Version,
		Preview:          m.Preview,
		Layout:           m.Layout,
		Density:          m.Density,
		Font:             m.Font,
		SurfaceStyle:     m.SurfaceStyle,
		GalleryLayout:    m.GalleryLayout,
		NavStyle:         m.NavStyle,
		ControlShape:     m.ControlShape,
		Variables:        m.Variables,
		Wallpaper:        m.Wallpaper,
		WallpaperBlur:    m.WallpaperBlur,
		WallpaperOpacity: opacity,
		CustomCSS:        m.CustomCSS,
		ConfigSchema:     m.ConfigSchema,
		ConfigValues:     m.ConfigValues,
	})
	if err != nil {
		return skinView{}, err
	}
	return s.upsertSkin(ctx, validID, validName, validDesc, validMode, clean)
}

func (s *Server) uploadSkin(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxThemeUploadBytes)
	if err := r.ParseMultipartForm(maxThemeUploadBytes); err != nil {
		return problem(400, "invalid_upload", "主题包过大或格式无效（最大 12 MB）")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return problem(400, "missing_file", "请选择要上传的 .zip 或 .json 主题包文件")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxThemeUploadBytes+1))
	if err != nil {
		return problem(400, "invalid_upload", "读取上传文件失败")
	}
	if len(data) > maxThemeUploadBytes {
		return problem(400, "theme_too_large", "主题包文件不能超过 12 MB")
	}
	out, err := s.installThemeBytes(r.Context(), header.Filename, data)
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func validateGitHubDownloadURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, problem(400, "invalid_theme_url", "仅支持 https:// 开头的 GitHub 主题地址")
	}
	host := strings.ToLower(u.Hostname())
	if !allowedGitHubHosts[host] {
		return nil, problem(400, "disallowed_theme_host", "出于安全考虑，远程安装仅支持 GitHub 域名（github.com / raw.githubusercontent.com）")
	}
	return u, nil
}

func (s *Server) installSkinFromURL(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	parsed, err := validateGitHubDownloadURL(req.URL)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if _, err := validateGitHubDownloadURL(next.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return problem(400, "invalid_theme_url", "无效的主题 URL")
	}
	httpReq.Header.Set("User-Agent", "PicDock/"+AppVersion)
	resp, err := client.Do(httpReq)
	if err != nil {
		return problem(502, "theme_download_failed", "下载远程主题包失败，请确认地址可公开访问")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return problem(502, "theme_download_failed", fmt.Sprintf("远程主题地址返回 HTTP %d", resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxThemeUploadBytes+1))
	if err != nil {
		return problem(502, "theme_download_failed", "读取远程主题包失败")
	}
	if len(data) > maxThemeUploadBytes {
		return problem(400, "theme_too_large", "远程主题包不能超过 12 MB")
	}
	filename := path.Base(parsed.Path)
	out, err := s.installThemeBytes(r.Context(), filename, data)
	if err != nil {
		return err
	}
	return respond(w, 200, out)
}

func (s *Server) exportSkinZip(w http.ResponseWriter, r *http.Request) error {
	id := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("id")))
	if !skinIDPattern.MatchString(id) || reservedSkinIDs[id] {
		return problem(400, "invalid_skin_id", "皮肤 ID 无效")
	}
	var name, desc, mode string
	var raw []byte
	err := s.db.QueryRow(r.Context(), "SELECT name, description, mode, payload FROM skins WHERE id=$1", id).Scan(&name, &desc, &mode, &raw)
	if err != nil {
		return problem(404, "not_found", "未找到该皮肤")
	}
	var p skinPayload
	_ = json.Unmarshal(raw, &p)
	opacity := p.WallpaperOpacity
	manifest := themeManifest{
		Schema:           "picdock-theme/v2",
		ID:               id,
		Name:             name,
		Description:      desc,
		Author:           p.Author,
		Version:          p.Version,
		Mode:             mode,
		Preview:          strings.TrimPrefix(p.Preview, "/theme-assets/"+id+"/"),
		Layout:           p.Layout,
		Density:          p.Density,
		Font:             p.Font,
		SurfaceStyle:     p.SurfaceStyle,
		GalleryLayout:    p.GalleryLayout,
		NavStyle:         p.NavStyle,
		ControlShape:     p.ControlShape,
		CSSFile:          "theme.css",
		Variables:        p.Variables,
		Wallpaper:        strings.TrimPrefix(p.Wallpaper, "/theme-assets/"+id+"/"),
		WallpaperBlur:    p.WallpaperBlur,
		WallpaperOpacity: &opacity,
		ConfigSchema:     p.ConfigSchema,
		ConfigValues:     p.ConfigValues,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if fw, err := zw.Create(themeManifestName); err == nil {
		_, _ = fw.Write(manifestBytes)
	}
	if strings.TrimSpace(p.CustomCSS) != "" {
		if fw, err := zw.Create("theme.css"); err == nil {
			_, _ = fw.Write([]byte(p.CustomCSS))
		}
	}
	// Include any local uploaded assets (except manifest & theme.css already written).
	dir := s.themeDir(id)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if rel == themeManifestName || rel == "theme.css" {
				return nil
			}
			content, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			if fw, err := zw.Create(rel); err == nil {
				_, _ = fw.Write(content)
			}
			return nil
		})
	}
	if err := zw.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.picdock-theme.zip"`, id))
	w.Header().Set("Cache-Control", "no-store")
	_, err = w.Write(buf.Bytes())
	return err
}

func (s *Server) serveThemeAsset(w http.ResponseWriter, r *http.Request) error {
	id := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	if !skinIDPattern.MatchString(id) || reservedSkinIDs[id] {
		return problem(404, "not_found", "主题资源不存在")
	}
	rel, err := normalizeThemeRelPath(r.PathValue("path"))
	if err != nil {
		return problem(404, "not_found", "主题资源不存在")
	}
	ext := strings.ToLower(path.Ext(rel))
	contentType, ok := allowedAssetExts[ext]
	if !ok || ext == ".json" {
		return problem(404, "not_found", "主题资源不存在")
	}
	baseDir := s.themeDir(id)
	fullPath := filepath.Join(baseDir, filepath.FromSlash(rel))
	cleanRel, err := filepath.Rel(baseDir, fullPath)
	if err != nil || strings.HasPrefix(cleanRel, "..") {
		return problem(404, "not_found", "主题资源不存在")
	}
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		return problem(404, "not_found", "主题资源不存在")
	}
	if contentType == "" {
		contentType = mime.TypeByExtension(ext)
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if ext == ".svg" {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, fullPath)
	return nil
}
