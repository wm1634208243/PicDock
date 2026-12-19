package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	skinIDPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
	reservedSkinIDs   = map[string]bool{"magazine": true, "soft": true, "dark": true, "dense": true, "photo": true, "system": true}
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

type skinPayload struct {
	Variables        map[string]string `json:"variables"`
	Wallpaper        string            `json:"wallpaper"`
	WallpaperBlur    int               `json:"wallpaper_blur"`
	WallpaperOpacity int               `json:"wallpaper_opacity"`
	CustomCSS        string            `json:"custom_css"`
}

type skinView struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Mode             string            `json:"mode"`
	Variables        map[string]string `json:"variables"`
	Wallpaper        string            `json:"wallpaper"`
	WallpaperBlur    int               `json:"wallpaper_blur"`
	WallpaperOpacity int               `json:"wallpaper_opacity"`
	CustomCSS        string            `json:"custom_css"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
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
	if len(desc) > 180 {
		return "", "", "", "", payload, problem(400, "invalid_skin_desc", "皮肤简介不能超过 180 字节")
	}
	if mode != "light" && mode != "dark" {
		mode = "light"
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
	wp := strings.TrimSpace(payload.Wallpaper)
	if wp != "" {
		if len(wp) > 500 {
			return "", "", "", "", payload, problem(400, "invalid_wallpaper", "壁纸地址过长")
		}
		if strings.HasPrefix(wp, "/i/") || strings.HasPrefix(wp, "/t/") {
			if strings.ContainsAny(wp, `"'\<>()`) {
				return "", "", "", "", payload, problem(400, "invalid_wallpaper", "壁纸路径包含非法字符")
			}
		} else {
			u, err := url.Parse(wp)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.ContainsAny(wp, `"'\<>()`) {
				return "", "", "", "", payload, problem(400, "invalid_wallpaper", "壁纸地址必须是合法的 http(s) URL 或站内 /i/ 图片路径")
			}
		}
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
	cssText := payload.CustomCSS
	if len(cssText) > 16384 {
		return "", "", "", "", payload, problem(400, "invalid_skin_css", "自定义 CSS 不能超过 16 KB")
	}
	lowerCSS := strings.ToLower(cssText)
	for _, pat := range dangerousCSSPatterns {
		if strings.Contains(lowerCSS, pat) {
			return "", "", "", "", payload, problem(400, "unsafe_skin_css", "自定义 CSS 不允许包含 "+pat)
		}
	}
	return id, name, desc, mode, skinPayload{
		Variables:        cleanVars,
		Wallpaper:        wp,
		WallpaperBlur:    blur,
		WallpaperOpacity: opacity,
		CustomCSS:        cssText,
	}, nil
}

func (s *Server) listSkins(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), "SELECT id, name, description, mode, payload, created_at, updated_at FROM skins ORDER BY updated_at DESC, created_at DESC")
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []skinView{}
	for rows.Next() {
		var v skinView
		var raw []byte
		if err := rows.Scan(&v.ID, &v.Name, &v.Description, &v.Mode, &raw, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return err
		}
		var p skinPayload
		if err := json.Unmarshal(raw, &p); err == nil {
			v.Variables = p.Variables
			v.Wallpaper = p.Wallpaper
			v.WallpaperBlur = p.WallpaperBlur
			v.WallpaperOpacity = p.WallpaperOpacity
			v.CustomCSS = p.CustomCSS
		}
		if v.Variables == nil {
			v.Variables = map[string]string{}
		}
		list = append(list, v)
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
		Variables        map[string]string `json:"variables"`
		Wallpaper        string            `json:"wallpaper"`
		WallpaperBlur    int               `json:"wallpaper_blur"`
		WallpaperOpacity int               `json:"wallpaper_opacity"`
		CustomCSS        string            `json:"custom_css"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	id, name, desc, mode, clean, err := validateSkinInput(req.ID, req.Name, req.Description, req.Mode, skinPayload{
		Variables:        req.Variables,
		Wallpaper:        req.Wallpaper,
		WallpaperBlur:    req.WallpaperBlur,
		WallpaperOpacity: req.WallpaperOpacity,
		CustomCSS:        req.CustomCSS,
	})
	if err != nil {
		return err
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	var out skinView
	var savedRaw []byte
	err = s.db.QueryRow(r.Context(), `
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
	).Scan(&out.ID, &out.Name, &out.Description, &out.Mode, &savedRaw, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return err
	}
	out.Variables = clean.Variables
	out.Wallpaper = clean.Wallpaper
	out.WallpaperBlur = clean.WallpaperBlur
	out.WallpaperOpacity = clean.WallpaperOpacity
	out.CustomCSS = clean.CustomCSS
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
	return respond(w, 200, map[string]bool{"deleted": true})
}
