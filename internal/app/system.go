package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type serverSettings struct {
	TrashRetentionDays    int    `json:"trash_retention_days"`
	DedupeMode            string `json:"dedupe_mode"`
	StripEXIF             bool   `json:"strip_exif"`
	HotlinkAllowlist      string `json:"hotlink_allowlist"`
	CustomCopyTemplate    string `json:"custom_copy_template"`
	PublicGalleryEnabled  bool   `json:"public_gallery_enabled"`
	PublicGalleryScope    string `json:"public_gallery_scope"`
	PublicGalleryTitle    string `json:"public_gallery_title"`
	PublicGallerySubtitle string `json:"public_gallery_subtitle"`
	ActivePublicTheme     string `json:"active_public_theme"`
	PublicCustomHead      string `json:"public_custom_head"`
	PublicCustomBody      string `json:"public_custom_body"`
}

func (s *Server) loadSettings(ctx context.Context) serverSettings {
	cfg := serverSettings{
		TrashRetentionDays:    30,
		DedupeMode:            "off",
		StripEXIF:             true,
		HotlinkAllowlist:      "",
		CustomCopyTemplate:    "![{alt}]({url})",
		PublicGalleryEnabled:  false,
		PublicGalleryScope:    "albums",
		PublicGalleryTitle:    "PicDock 画廊",
		PublicGallerySubtitle: "精选公开图片与相册",
		ActivePublicTheme:     "default",
	}
	rows, err := s.db.Query(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return cfg
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		switch k {
		case "trash_retention_days":
			if d, err := strconv.Atoi(v); err == nil && d >= 0 && d <= 365 {
				cfg.TrashRetentionDays = d
			}
		case "dedupe_mode":
			if v == "off" || v == "reuse" {
				cfg.DedupeMode = v
			}
		case "strip_exif":
			cfg.StripEXIF = v != "false"
		case "hotlink_allowlist":
			cfg.HotlinkAllowlist = v
		case "custom_copy_template":
			if strings.TrimSpace(v) != "" {
				cfg.CustomCopyTemplate = v
			}
		case "public_gallery_enabled":
			cfg.PublicGalleryEnabled = v == "true"
		case "public_gallery_scope":
			if v == "albums" || v == "all" {
				cfg.PublicGalleryScope = v
			}
		case "public_gallery_title":
			if strings.TrimSpace(v) != "" {
				cfg.PublicGalleryTitle = v
			}
		case "public_gallery_subtitle":
			cfg.PublicGallerySubtitle = v
		case "active_public_theme":
			if strings.TrimSpace(v) != "" {
				cfg.ActivePublicTheme = strings.ToLower(strings.TrimSpace(v))
			}
		case "public_custom_head":
			cfg.PublicCustomHead = v
		case "public_custom_body":
			cfg.PublicCustomBody = v
		}
	}
	return cfg
}

func (s *Server) setSetting(ctx context.Context, key, value string) error {
	_, err := s.db.Exec(ctx, "INSERT INTO settings(key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value", key, value)
	return err
}

func (s *Server) settingsHandler(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		TrashRetentionDays    *int    `json:"trash_retention_days"`
		DedupeMode            *string `json:"dedupe_mode"`
		StripEXIF             *bool   `json:"strip_exif"`
		HotlinkAllowlist      *string `json:"hotlink_allowlist"`
		CustomCopyTemplate    *string `json:"custom_copy_template"`
		PublicGalleryEnabled  *bool   `json:"public_gallery_enabled"`
		PublicGalleryScope    *string `json:"public_gallery_scope"`
		PublicGalleryTitle    *string `json:"public_gallery_title"`
		PublicGallerySubtitle *string `json:"public_gallery_subtitle"`
		ActivePublicTheme     *string `json:"active_public_theme"`
		PublicCustomHead      *string `json:"public_custom_head"`
		PublicCustomBody      *string `json:"public_custom_body"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if req.TrashRetentionDays != nil {
		days := *req.TrashRetentionDays
		if days < 0 || days > 365 {
			return problem(400, "invalid_retention_days", "回收站保留天数需为 0（永不清空）或 1–365 天")
		}
		if err := s.setSetting(r.Context(), "trash_retention_days", strconv.Itoa(days)); err != nil {
			return err
		}
	}
	if req.DedupeMode != nil {
		mode := *req.DedupeMode
		if mode != "off" && mode != "reuse" {
			return problem(400, "invalid_dedupe_mode", "去重策略仅支持 off 或 reuse")
		}
		if err := s.setSetting(r.Context(), "dedupe_mode", mode); err != nil {
			return err
		}
	}
	if req.StripEXIF != nil {
		val := "false"
		if *req.StripEXIF {
			val = "true"
		}
		if err := s.setSetting(r.Context(), "strip_exif", val); err != nil {
			return err
		}
	}
	if req.HotlinkAllowlist != nil {
		list := strings.TrimSpace(*req.HotlinkAllowlist)
		if len(list) > 2000 {
			return problem(400, "invalid_allowlist", "防盗链白名单过长")
		}
		if err := s.setSetting(r.Context(), "hotlink_allowlist", list); err != nil {
			return err
		}
		s.invalidateSettingsCache()
	}
	if req.CustomCopyTemplate != nil {
		tpl := strings.TrimSpace(*req.CustomCopyTemplate)
		if tpl == "" || len(tpl) > 500 {
			return problem(400, "invalid_template", "自定义复制模板不能为空且不超过 500 字节")
		}
		if err := s.setSetting(r.Context(), "custom_copy_template", tpl); err != nil {
			return err
		}
	}
	if req.PublicGalleryEnabled != nil {
		val := "false"
		if *req.PublicGalleryEnabled {
			val = "true"
		}
		if err := s.setSetting(r.Context(), "public_gallery_enabled", val); err != nil {
			return err
		}
	}
	if req.PublicGalleryScope != nil {
		scope := *req.PublicGalleryScope
		if scope != "albums" && scope != "all" {
			return problem(400, "invalid_gallery_scope", "公开范围仅支持 albums 或 all")
		}
		if err := s.setSetting(r.Context(), "public_gallery_scope", scope); err != nil {
			return err
		}
	}
	if req.PublicGalleryTitle != nil {
		title := strings.TrimSpace(*req.PublicGalleryTitle)
		if title == "" || len(title) > 120 {
			return problem(400, "invalid_gallery_title", "画廊标题不能为空且不超过 120 字节")
		}
		if err := s.setSetting(r.Context(), "public_gallery_title", title); err != nil {
			return err
		}
	}
	if req.PublicGallerySubtitle != nil {
		sub := strings.TrimSpace(*req.PublicGallerySubtitle)
		if len(sub) > 240 {
			return problem(400, "invalid_gallery_subtitle", "画廊副标题不能超过 240 字节")
		}
		if err := s.setSetting(r.Context(), "public_gallery_subtitle", sub); err != nil {
			return err
		}
	}
	if req.ActivePublicTheme != nil {
		short := strings.ToLower(strings.TrimSpace(*req.ActivePublicTheme))
		if short != "default" && !skinIDPattern.MatchString(short) {
			return problem(400, "invalid_theme_short", "主题标识格式无效")
		}
		if err := s.setSetting(r.Context(), "active_public_theme", short); err != nil {
			return err
		}
	}
	if req.PublicCustomHead != nil {
		if len(*req.PublicCustomHead) > 8192 {
			return problem(400, "invalid_custom_head", "自定义 Head 片段不能超过 8 KB")
		}
		if err := s.setSetting(r.Context(), "public_custom_head", *req.PublicCustomHead); err != nil {
			return err
		}
	}
	if req.PublicCustomBody != nil {
		if len(*req.PublicCustomBody) > 8192 {
			return problem(400, "invalid_custom_body", "自定义 Body 片段不能超过 8 KB")
		}
		if err := s.setSetting(r.Context(), "public_custom_body", *req.PublicCustomBody); err != nil {
			return err
		}
	}
	return respond(w, 200, s.loadSettings(r.Context()))
}

func (s *Server) hotlinkRules(ctx context.Context) []string {
	s.settingsCacheMu.RLock()
	if s.settingsLoaded && time.Now().Before(s.settingsExpires) {
		rules := s.hotlinkAllowlist
		s.settingsCacheMu.RUnlock()
		return rules
	}
	s.settingsCacheMu.RUnlock()
	cfg := s.loadSettings(ctx)
	var rules []string
	for _, raw := range strings.FieldsFunc(cfg.HotlinkAllowlist, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ';' || r == ' '
	}) {
		host := strings.ToLower(strings.TrimSpace(raw))
		if host != "" {
			rules = append(rules, host)
		}
	}
	s.settingsCacheMu.Lock()
	s.hotlinkAllowlist = rules
	s.settingsLoaded = true
	s.settingsExpires = time.Now().Add(30 * time.Second)
	s.settingsCacheMu.Unlock()
	return rules
}

func (s *Server) checkHotlink(r *http.Request) error {
	rules := s.hotlinkRules(r.Context())
	if len(rules) == 0 {
		return nil
	}
	ref := r.Referer()
	if ref == "" {
		return nil
	}
	u, err := url.Parse(ref)
	if err != nil || u.Host == "" {
		s.recordHotlinkBlocked(r)
		return problem(403, "hotlink_forbidden", "禁止盗链访问")
	}
	refHost := strings.ToLower(u.Hostname())
	if pub, err := url.Parse(s.cfg.PublicURL); err == nil && strings.EqualFold(refHost, pub.Hostname()) {
		return nil
	}
	for _, rule := range rules {
		if rule == refHost {
			return nil
		}
		if strings.HasPrefix(rule, "*.") {
			suffix := rule[1:] // ".example.com"
			if strings.HasSuffix(refHost, suffix) || refHost == rule[2:] {
				return nil
			}
		}
	}
	s.recordHotlinkBlocked(r)
	return problem(403, "hotlink_forbidden", "来源域名不在防盗链白名单内")
}

func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) error {
	var activeImages, activeBytes, trashImages, trashBytes, pendingImages int64
	if err := s.db.QueryRow(r.Context(), `
SELECT COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NULL),
       COALESCE(SUM(size) FILTER (WHERE state='ready' AND deleted_at IS NULL), 0),
       COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NOT NULL),
       COALESCE(SUM(size) FILTER (WHERE state='ready' AND deleted_at IS NOT NULL), 0),
       COUNT(*) FILTER (WHERE state IN ('pending','deleting'))
FROM images`).Scan(&activeImages, &activeBytes, &trashImages, &trashBytes, &pendingImages); err != nil {
		return err
	}
	var storageCount, tokenCount, albumCount int64
	_ = s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM storages").Scan(&storageCount)
	_ = s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM upload_tokens").Scan(&tokenCount)
	_ = s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM albums").Scan(&albumCount)
	var diskTotal, diskFree uint64
	var stat syscall.Statfs_t
	if err := syscall.Statfs(s.cfg.UploadDir, &stat); err == nil {
		diskTotal = stat.Blocks * uint64(stat.Bsize)
		diskFree = stat.Bavail * uint64(stat.Bsize)
	}
	s.lastCleanupMu.RLock()
	lastCleanup := s.lastCleanupAt
	s.lastCleanupMu.RUnlock()
	return respond(w, 200, map[string]any{
		"version":          AppVersion,
		"public_url":       s.cfg.PublicURL,
		"max_upload_mb":    s.cfg.MaxUploadBytes / 1024 / 1024,
		"active_images":    activeImages,
		"active_bytes":     activeBytes,
		"trash_images":     trashImages,
		"trash_bytes":      trashBytes,
		"pending_images":   pendingImages,
		"storage_count":    storageCount,
		"token_count":      tokenCount,
		"album_count":      albumCount,
		"disk_total_bytes": diskTotal,
		"disk_free_bytes":  diskFree,
		"last_cleanup_at":  lastCleanup,
	})
}

func (s *Server) exportMetadata(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	settings := s.loadSettings(ctx)
	albums := []map[string]any{}
	if rows, err := s.db.Query(ctx, "SELECT id, name, is_public, created_at FROM albums ORDER BY created_at"); err == nil {
		for rows.Next() {
			var id, name string
			var isPublic bool
			var created time.Time
			if rows.Scan(&id, &name, &isPublic, &created) == nil {
				albums = append(albums, map[string]any{"id": id, "name": name, "is_public": isPublic, "created_at": created})
			}
		}
		rows.Close()
	}
	storages := []map[string]any{}
	if rows, err := s.db.Query(ctx, "SELECT id, name, kind, is_default, created_at FROM storages ORDER BY created_at"); err == nil {
		for rows.Next() {
			var id, name, kind string
			var def bool
			var created time.Time
			if rows.Scan(&id, &name, &kind, &def, &created) == nil {
				storages = append(storages, map[string]any{"id": id, "name": name, "kind": kind, "is_default": def, "created_at": created})
			}
		}
		rows.Close()
	}
	images := []map[string]any{}
	if rows, err := s.db.Query(ctx, "SELECT id, storage_id, album_id, object_key, filename, alt, tags, mime, extension, size, width, height, sha256, state, live_video_key, live_video_mime, live_video_size, created_at, deleted_at FROM images ORDER BY created_at DESC"); err == nil {
		for rows.Next() {
			var id, storageID, key, filename, alt, mime, ext, sha, state, liveKey, liveMime string
			var albumID *string
			var tags []string
			var size, liveSize int64
			var width, height int
			var created time.Time
			var deleted *time.Time
			if rows.Scan(&id, &storageID, &albumID, &key, &filename, &alt, &tags, &mime, &ext, &size, &width, &height, &sha, &state, &liveKey, &liveMime, &liveSize, &created, &deleted) == nil {
				images = append(images, map[string]any{
					"id": id, "storage_id": storageID, "album_id": albumID, "object_key": key,
					"filename": filename, "alt": alt, "tags": tags, "mime": mime, "extension": ext,
					"size": size, "width": width, "height": height, "sha256": sha, "state": state,
					"live_video_key": liveKey, "live_video_mime": liveMime, "live_video_size": liveSize,
					"created_at": created, "deleted_at": deleted,
				})
			}
		}
		rows.Close()
	}
	skins := []map[string]any{}
	if rows, err := s.db.Query(ctx, "SELECT id, name, description, mode, payload, created_at, updated_at FROM skins ORDER BY created_at"); err == nil {
		for rows.Next() {
			var id, name, desc, mode string
			var raw []byte
			var created, updated time.Time
			if rows.Scan(&id, &name, &desc, &mode, &raw, &created, &updated) == nil {
				var p skinPayload
				_ = json.Unmarshal(raw, &p)
				skins = append(skins, map[string]any{
					"id": id, "name": name, "description": desc, "mode": mode,
					"author": p.Author, "version": p.Version, "preview": p.Preview,
					"layout": p.Layout, "density": p.Density, "font": p.Font, "surface_style": p.SurfaceStyle,
					"gallery_layout": p.GalleryLayout, "nav_style": p.NavStyle, "control_shape": p.ControlShape,
					"variables": p.Variables, "wallpaper": p.Wallpaper,
					"wallpaper_blur": p.WallpaperBlur, "wallpaper_opacity": p.WallpaperOpacity,
					"custom_css": p.CustomCSS, "config_schema": p.ConfigSchema, "config_values": p.ConfigValues,
					"created_at": created, "updated_at": updated,
				})
			}
		}
		rows.Close()
	}
	spaThemeConfigs := map[string]any{}
	if rows, err := s.db.Query(ctx, "SELECT short, config FROM spa_theme_configs ORDER BY short"); err == nil {
		for rows.Next() {
			var short string
			var raw []byte
			if rows.Scan(&short, &raw) == nil {
				var cfg map[string]any
				if json.Unmarshal(raw, &cfg) == nil {
					spaThemeConfigs[short] = cfg
				}
			}
		}
		rows.Close()
	}
	payload := map[string]any{
		"exported_at":       time.Now().UTC(),
		"version":           AppVersion,
		"settings":          settings,
		"storages":          storages,
		"albums":            albums,
		"skins":             skins,
		"spa_theme_configs": spaThemeConfigs,
		"images":            images,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="picdock-metadata-backup.json"`)
	w.Header().Set("Cache-Control", "no-store")
	return json.NewEncoder(w).Encode(payload)
}
