package app

import (
	"fmt"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

type publicAlbumView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ImageCount int64  `json:"image_count"`
	CoverURL   string `json:"cover_url,omitempty"`
}

type publicImageView struct {
	ID           string    `json:"id"`
	Filename     string    `json:"filename"`
	Alt          string    `json:"alt"`
	Tags         []string  `json:"tags"`
	AlbumID      *string   `json:"album_id,omitempty"`
	AlbumName    string    `json:"album_name,omitempty"`
	URL          string    `json:"url"`
	ThumbnailURL string    `json:"thumbnail_url"`
	IsLive       bool      `json:"is_live,omitempty"`
	LiveVideoURL string    `json:"live_video_url,omitempty"`
	Extension    string    `json:"extension"`
	Size         int64     `json:"size"`
	Width        int       `json:"width"`
	Height       int       `json:"height"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Server) publicSiteInfo(w http.ResponseWriter, r *http.Request) error {
	cfg := s.loadSettings(r.Context())
	if !cfg.PublicGalleryEnabled {
		return respond(w, 200, map[string]any{
			"enabled": false,
			"version": AppVersion,
		})
	}
	active := cfg.ActivePublicTheme
	if active == "" {
		active = defaultSPAThemeShort
	}
	manifest, _ := s.loadSPAManifest(active)
	saved := s.loadSPAConfigValues(r.Context(), active)
	return respond(w, 200, map[string]any{
		"enabled":      true,
		"title":        cfg.PublicGalleryTitle,
		"subtitle":     cfg.PublicGallerySubtitle,
		"scope":        cfg.PublicGalleryScope,
		"active_theme": active,
		"theme_config": mergeSPAConfigDefaults(manifest, saved),
		"version":      AppVersion,
	})
}

func (s *Server) publicAlbums(w http.ResponseWriter, r *http.Request) error {
	cfg := s.loadSettings(r.Context())
	if !cfg.PublicGalleryEnabled {
		return problem(403, "gallery_disabled", "公开画廊未启用")
	}
	query := `
SELECT a.id, a.name,
       COUNT(i.id) FILTER (WHERE i.state='ready' AND i.deleted_at IS NULL),
       (SELECT i2.id || '.' || i2.extension FROM images i2 WHERE i2.album_id=a.id AND i2.state='ready' AND i2.deleted_at IS NULL ORDER BY i2.created_at DESC LIMIT 1)
FROM albums a
LEFT JOIN images i ON i.album_id = a.id`
	if cfg.PublicGalleryScope != "all" {
		query += " WHERE a.is_public = TRUE"
	}
	query += " GROUP BY a.id ORDER BY a.created_at ASC"

	rows, err := s.db.Query(r.Context(), query)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []publicAlbumView{}
	for rows.Next() {
		var a publicAlbumView
		var cover *string
		if err := rows.Scan(&a.ID, &a.Name, &a.ImageCount, &cover); err != nil {
			return err
		}
		if cover != nil && *cover != "" {
			a.CoverURL = "/t/" + *cover
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func (s *Server) publicImages(w http.ResponseWriter, r *http.Request) error {
	cfg := s.loadSettings(r.Context())
	if !cfg.PublicGalleryEnabled {
		return problem(403, "gallery_disabled", "公开画廊未启用")
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 24
	}
	search := strings.TrimSpace(q.Get("q"))
	albumID := strings.TrimSpace(q.Get("album_id"))
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	sort := strings.ToLower(strings.TrimSpace(q.Get("sort")))

	conds := []string{"i.state='ready'", "i.deleted_at IS NULL"}
	args := []any{}
	if cfg.PublicGalleryScope != "all" {
		conds = append(conds, "a.is_public = TRUE")
	}
	if albumID != "" {
		if err := parseID(albumID); err != nil {
			return err
		}
		args = append(args, albumID)
		conds = append(conds, fmt.Sprintf("i.album_id = $%d", len(args)))
	}
	if search != "" {
		args = append(args, "%"+search+"%")
		n := len(args)
		conds = append(conds, fmt.Sprintf("(i.filename ILIKE $%d OR i.alt ILIKE $%d OR EXISTS(SELECT 1 FROM unnest(i.tags) t WHERE t ILIKE $%d))", n, n, n))
	}
	if format == "jpg" || format == "jpeg" {
		conds = append(conds, "i.extension IN ('jpg','jpeg')")
	} else if format == "png" || format == "gif" || format == "webp" || format == "avif" {
		args = append(args, format)
		conds = append(conds, fmt.Sprintf("i.extension = $%d", len(args)))
	}

	where := strings.Join(conds, " AND ")
	var total int64
	countSQL := "SELECT COUNT(*) FROM images i LEFT JOIN albums a ON a.id=i.album_id WHERE " + where
	if err := s.db.QueryRow(r.Context(), countSQL, args...).Scan(&total); err != nil {
		return err
	}

	orderBy := "i.created_at DESC, i.id DESC"
	if sort == "oldest" {
		orderBy = "i.created_at ASC, i.id ASC"
	}
	args = append(args, pageSize, (page-1)*pageSize)
	listSQL := fmt.Sprintf(`
SELECT i.id, i.filename, i.alt, i.tags, i.album_id, COALESCE(a.name, ''),
       i.extension, i.size, i.width, i.height, i.live_video_key, i.created_at
FROM images i
LEFT JOIN albums a ON a.id = i.album_id
WHERE %s
ORDER BY %s
LIMIT $%d OFFSET $%d`, where, orderBy, len(args)-1, len(args))

	rows, err := s.db.Query(r.Context(), listSQL, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []publicImageView{}
	for rows.Next() {
		var it publicImageView
		var liveKey string
		if err := rows.Scan(&it.ID, &it.Filename, &it.Alt, &it.Tags, &it.AlbumID, &it.AlbumName, &it.Extension, &it.Size, &it.Width, &it.Height, &liveKey, &it.CreatedAt); err != nil {
			return err
		}
		if it.Tags == nil {
			it.Tags = []string{}
		}
		it.URL = s.imageURL(it.ID, it.Extension)
		it.ThumbnailURL = "/t/" + it.ID + "." + it.Extension
		if liveKey != "" {
			it.IsLive = true
			liveExt := strings.TrimPrefix(strings.ToLower(path.Ext(liveKey)), ".")
			if liveExt == "" {
				liveExt = "mov"
			}
			it.LiveVideoURL = s.liveVideoURL(it.ID, liveExt)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}
