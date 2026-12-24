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
	StorageQuotaFailover  bool   `json:"storage_quota_failover"`
	ImageCacheSeconds     int    `json:"image_cache_seconds"`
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
		StorageQuotaFailover:  false,
		ImageCacheSeconds:     300,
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
		case "storage_quota_failover":
			cfg.StorageQuotaFailover = v == "true"
		case "image_cache_seconds":
			if sec, err := strconv.Atoi(v); err == nil && sec >= 0 && sec <= 31536000 {
				cfg.ImageCacheSeconds = sec
			}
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
		StorageQuotaFailover  *bool   `json:"storage_quota_failover"`
		ImageCacheSeconds     *int    `json:"image_cache_seconds"`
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
	mutating := req.TrashRetentionDays != nil || req.DedupeMode != nil || req.StripEXIF != nil || req.StorageQuotaFailover != nil || req.ImageCacheSeconds != nil || req.HotlinkAllowlist != nil || req.CustomCopyTemplate != nil || req.PublicGalleryEnabled != nil || req.PublicGalleryScope != nil || req.PublicGalleryTitle != nil || req.PublicGallerySubtitle != nil || req.ActivePublicTheme != nil || req.PublicCustomHead != nil || req.PublicCustomBody != nil
	if mutating && !s.currentUser(r).has(PermSettings) {
		return problem(403, "forbidden", "没有执行此操作的权限")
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
	if req.StorageQuotaFailover != nil {
		val := "false"
		if *req.StorageQuotaFailover {
			val = "true"
		}
		if err := s.setSetting(r.Context(), "storage_quota_failover", val); err != nil {
			return err
		}
	}
	if req.ImageCacheSeconds != nil {
		sec := *req.ImageCacheSeconds
		if sec < 0 || sec > 31536000 {
			return problem(400, "invalid_cache_seconds", "直链缓存时长需为 0–31536000 秒（最长 1 年）")
		}
		if err := s.setSetting(r.Context(), "image_cache_seconds", strconv.Itoa(sec)); err != nil {
			return err
		}
		s.invalidateSettingsCache()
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
	if req.TrashRetentionDays != nil || req.DedupeMode != nil || req.StripEXIF != nil || req.ImageCacheSeconds != nil || req.HotlinkAllowlist != nil || req.PublicGalleryEnabled != nil {
		s.recordAudit(r.Context(), r, s.sessionUsername(r), "settings_updated", "settings", "")
	}
	return respond(w, 200, s.loadSettings(r.Context()))
}

func (s *Server) ensureSettingsCache(ctx context.Context) ([]string, int) {
	s.settingsCacheMu.RLock()
	if s.settingsLoaded && time.Now().Before(s.settingsExpires) {
		rules := s.hotlinkAllowlist
		cacheSec := s.imageCacheSeconds
		s.settingsCacheMu.RUnlock()
		return rules, cacheSec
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
	s.imageCacheSeconds = cfg.ImageCacheSeconds
	s.settingsLoaded = true
	s.settingsExpires = time.Now().Add(30 * time.Second)
	s.settingsCacheMu.Unlock()
	return rules, cfg.ImageCacheSeconds
}

func (s *Server) hotlinkRules(ctx context.Context) []string {
	rules, _ := s.ensureSettingsCache(ctx)
	return rules
}

func (s *Server) publicMediaCacheHeader(ctx context.Context) string {
	_, sec := s.ensureSettingsCache(ctx)
	if sec <= 0 {
		return "public, no-cache"
	}
	return "public, max-age=" + strconv.Itoa(sec)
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

func (s *Server) importMetadata(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024*1024)
	var backup struct {
		Settings *serverSettings `json:"settings"`
		Albums   []struct {
			ID        string    `json:"id"`
			Name      string    `json:"name"`
			IsPublic  bool      `json:"is_public"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"albums"`
		Skins []struct {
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
		} `json:"skins"`
		SPAThemeConfigs map[string]map[string]any `json:"spa_theme_configs"`
		Images          []struct {
			ID            string     `json:"id"`
			StorageID     string     `json:"storage_id"`
			AlbumID       *string    `json:"album_id"`
			ObjectKey     string     `json:"object_key"`
			Filename      string     `json:"filename"`
			Alt           string     `json:"alt"`
			Tags          []string   `json:"tags"`
			MIME          string     `json:"mime"`
			Extension     string     `json:"extension"`
			Size          int64      `json:"size"`
			Width         int        `json:"width"`
			Height        int        `json:"height"`
			SHA256        string     `json:"sha256"`
			State         string     `json:"state"`
			LiveVideoKey  string     `json:"live_video_key"`
			LiveVideoMime string     `json:"live_video_mime"`
			LiveVideoSize int64      `json:"live_video_size"`
			CreatedAt     time.Time  `json:"created_at"`
			DeletedAt     *time.Time `json:"deleted_at"`
		} `json:"images"`
	}
	if err := json.NewDecoder(r.Body).Decode(&backup); err != nil {
		return problem(400, "invalid_backup", "备份文件格式无效，请上传 PicDock 导出的 JSON 文件")
	}

	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	restoredSettings := 0
	if backup.Settings != nil {
		st := backup.Settings
		setKV := func(k, v string) error {
			_, err := tx.Exec(ctx, "INSERT INTO settings(key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value", k, v)
			if err == nil {
				restoredSettings++
			}
			return err
		}
		if st.TrashRetentionDays >= 0 && st.TrashRetentionDays <= 365 {
			if err := setKV("trash_retention_days", strconv.Itoa(st.TrashRetentionDays)); err != nil {
				return err
			}
		}
		if st.DedupeMode == "off" || st.DedupeMode == "reuse" {
			if err := setKV("dedupe_mode", st.DedupeMode); err != nil {
				return err
			}
		}
		if st.StripEXIF {
			_ = setKV("strip_exif", "true")
		} else {
			_ = setKV("strip_exif", "false")
		}
		if st.ImageCacheSeconds >= 0 && st.ImageCacheSeconds <= 31536000 {
			_ = setKV("image_cache_seconds", strconv.Itoa(st.ImageCacheSeconds))
		}
		if len(st.HotlinkAllowlist) <= 2000 {
			_ = setKV("hotlink_allowlist", strings.TrimSpace(st.HotlinkAllowlist))
		}
		if tpl := strings.TrimSpace(st.CustomCopyTemplate); tpl != "" && len(tpl) <= 500 {
			_ = setKV("custom_copy_template", tpl)
		}
		if st.PublicGalleryEnabled {
			_ = setKV("public_gallery_enabled", "true")
		} else {
			_ = setKV("public_gallery_enabled", "false")
		}
		if st.PublicGalleryScope == "albums" || st.PublicGalleryScope == "all" {
			_ = setKV("public_gallery_scope", st.PublicGalleryScope)
		}
		if t := strings.TrimSpace(st.PublicGalleryTitle); t != "" && len(t) <= 120 {
			_ = setKV("public_gallery_title", t)
		}
		if len(st.PublicGallerySubtitle) <= 240 {
			_ = setKV("public_gallery_subtitle", strings.TrimSpace(st.PublicGallerySubtitle))
		}
		if len(st.PublicCustomHead) <= 8192 {
			_ = setKV("public_custom_head", st.PublicCustomHead)
		}
		if len(st.PublicCustomBody) <= 8192 {
			_ = setKV("public_custom_body", st.PublicCustomBody)
		}
	}

	validAlbums := map[string]bool{}
	restoredAlbums := 0
	for _, a := range backup.Albums {
		if parseID(a.ID) != nil || !validName(a.Name) {
			continue
		}
		created := a.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		tag, err := tx.Exec(ctx, `
INSERT INTO albums(id, name, is_public, created_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (id) DO UPDATE SET is_public = EXCLUDED.is_public`, a.ID, strings.TrimSpace(a.Name), a.IsPublic, created)
		if err == nil {
			validAlbums[a.ID] = true
			if tag.RowsAffected() > 0 {
				restoredAlbums++
			}
		}
	}
	// Also include already-existing album IDs.
	if rows, err := tx.Query(ctx, "SELECT id FROM albums"); err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				validAlbums[id] = true
			}
		}
		rows.Close()
	}

	restoredSkins := 0
	for _, sk := range backup.Skins {
		id := strings.ToLower(strings.TrimSpace(sk.ID))
		if !skinIDPattern.MatchString(id) || !validName(sk.Name) || (sk.Mode != "light" && sk.Mode != "dark") {
			continue
		}
		p := skinPayload{
			Author: sk.Author, Version: sk.Version, Preview: sk.Preview,
			Layout: sk.Layout, Density: sk.Density, Font: sk.Font, SurfaceStyle: sk.SurfaceStyle,
			GalleryLayout: sk.GalleryLayout, NavStyle: sk.NavStyle, ControlShape: sk.ControlShape,
			Variables: sk.Variables, Wallpaper: sk.Wallpaper,
			WallpaperBlur: sk.WallpaperBlur, WallpaperOpacity: sk.WallpaperOpacity,
			CustomCSS: sk.CustomCSS, ConfigSchema: sk.ConfigSchema, ConfigValues: sk.ConfigValues,
		}
		raw, err := json.Marshal(p)
		if err != nil {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO skins(id, name, description, mode, payload, updated_at) VALUES ($1, $2, $3, $4, $5, NOW())
ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, description=EXCLUDED.description, mode=EXCLUDED.mode, payload=EXCLUDED.payload, updated_at=NOW()`,
			id, strings.TrimSpace(sk.Name), sk.Description, sk.Mode, raw); err == nil {
			restoredSkins++
		}
	}

	restoredSPAConfigs := 0
	for short, cfg := range backup.SPAThemeConfigs {
		sID := strings.ToLower(strings.TrimSpace(short))
		if sID != "default" && !skinIDPattern.MatchString(sID) {
			continue
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO spa_theme_configs(short, config, updated_at) VALUES ($1, $2, NOW())
ON CONFLICT (short) DO UPDATE SET config=EXCLUDED.config, updated_at=NOW()`, sID, raw); err == nil {
			restoredSPAConfigs++
		}
	}

	// Only restore images whose storage_id exists in the current instance.
	existingStorages := map[string]bool{}
	if rows, err := tx.Query(ctx, "SELECT id FROM storages"); err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				existingStorages[id] = true
			}
		}
		rows.Close()
	}

	restoredImages := 0
	skippedImages := 0
	for _, img := range backup.Images {
		if parseID(img.ID) != nil || !existingStorages[img.StorageID] || img.ObjectKey == "" || img.Size <= 0 {
			skippedImages++
			continue
		}
		var albumPtr *string
		if img.AlbumID != nil && validAlbums[*img.AlbumID] {
			albumPtr = img.AlbumID
		}
		state := img.State
		if state != "ready" {
			state = "ready"
		}
		created := img.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		tags := normalizeTags(img.Tags)
		if _, err := tx.Exec(ctx, `
INSERT INTO images(id, storage_id, album_id, object_key, filename, alt, tags, mime, extension, size, width, height, sha256, state, live_video_key, live_video_mime, live_video_size, created_at, deleted_at, uploaded_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
ON CONFLICT (id) DO UPDATE SET
  filename = EXCLUDED.filename,
  alt = EXCLUDED.alt,
  tags = EXCLUDED.tags,
  album_id = EXCLUDED.album_id,
  deleted_at = EXCLUDED.deleted_at`,
			img.ID, img.StorageID, albumPtr, img.ObjectKey, img.Filename, img.Alt, tags,
			img.MIME, img.Extension, img.Size, img.Width, img.Height, img.SHA256, state,
			img.LiveVideoKey, img.LiveVideoMime, img.LiveVideoSize, created, img.DeletedAt, s.cfg.AdminUser); err == nil {
			restoredImages++
		} else {
			skippedImages++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if err := s.assignOrphanUploads(ctx); err != nil {
		return err
	}
	s.invalidateSettingsCache()
	s.recordAudit(ctx, r, s.sessionUsername(r), "metadata_imported", "backup",
		"albums="+strconv.Itoa(restoredAlbums)+" images="+strconv.Itoa(restoredImages))
	return respond(w, 200, map[string]any{
		"settings":          restoredSettings,
		"albums":            restoredAlbums,
		"skins":             restoredSkins,
		"spa_theme_configs": restoredSPAConfigs,
		"images":            restoredImages,
		"skipped_images":    skippedImages,
	})
}
