package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type imageView struct {
	ID           string    `json:"id"`
	Filename     string    `json:"filename"`
	StorageID    string    `json:"storage_id"`
	StorageName  string    `json:"storage_name"`
	MIME         string    `json:"mime"`
	Extension    string    `json:"extension"`
	Size         int64     `json:"size"`
	Width        int       `json:"width"`
	Height       int       `json:"height"`
	SHA256       string    `json:"sha256"`
	CreatedAt    time.Time  `json:"created_at"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"`
	URL          string     `json:"url"`
	ThumbnailURL string     `json:"thumbnail_url"`
	Markdown     string     `json:"markdown"`
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) error {
	select {
	case s.uploadSlots <- struct{}{}:
		defer func() { <-s.uploadSlots }()
	default:
		return problem(429, "upload_busy", "Too many active uploads. Retry shortly.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+1024*1024)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return problem(413, "invalid_upload", "Invalid multipart upload or file exceeds upload limit")
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		return problem(400, "invalid_file", "Provide one image in the 'file' field")
	}
	file := files[0]
	if file.Size < 1 || file.Size > s.cfg.MaxUploadBytes {
		return problem(413, "file_too_large", "Image exceeds the configured upload limit")
	}
	filename := path.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
	if len(filename) > 255 {
		return problem(400, "invalid_filename", "Filename exceeds 255 bytes")
	}
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	cfg, format, err := image.DecodeConfig(reader)
	if err != nil {
		return problem(400, "invalid_image", "Supported image formats are JPEG, PNG, GIF and WebP")
	}
	extensions := map[string]string{"jpeg": "jpg", "png": "png", "gif": "gif", "webp": "webp"}
	ext, ok := extensions[format]
	if !ok || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 100_000_000 {
		return problem(400, "invalid_image", "Invalid image or image exceeds 100 megapixels")
	}
	if _, err = reader.Seek(0, 0); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, reader); err != nil {
		return err
	}
	if _, err = reader.Seek(0, 0); err != nil {
		return err
	}
	storageID := r.FormValue("storage_id")
	if storageID == "" {
		if err = s.db.QueryRow(r.Context(), "SELECT id FROM storages WHERE is_default").Scan(&storageID); err != nil {
			return err
		}
	} else if err = parseID(storageID); err != nil {
		return err
	}
	_, b, err := s.storageAndBackend(r.Context(), storageID)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	key := time.Now().UTC().Format("2006/01/02/") + id + "." + ext
	mime := "image/" + format
	if format == "jpeg" {
		mime = "image/jpeg"
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	_, err = s.db.Exec(r.Context(), `INSERT INTO images(id,storage_id,object_key,filename,mime,extension,size,width,height,sha256,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'pending')`, id, storageID, key, filename, mime, ext, file.Size, cfg.Width, cfg.Height, sum)
	if err != nil {
		return err
	}
	// Keep the pending record until a successful write and database transition.
	if err = b.Put(r.Context(), key, reader, file.Size, mime); err != nil {
		slog.Error("object upload failed", "image_id", id, "error", err)
		s.discardPending(id, b, key)
		return problem(502, "upload_failed", "Storage upload failed. Check storage settings.")
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE images SET state='ready' WHERE id=$1 AND state='pending'", id)
	if err != nil || tag.RowsAffected() != 1 {
		// An uncertain database write can already have committed. Keep the object.
		if err == nil {
			err = errors.New("pending image state changed")
		}
		return err
	}
	link := s.imageURL(id, ext)
	return respond(w, 201, map[string]any{"id": id, "url": link, "markdown": "![" + markdownAlt(filename) + "](" + link + ")", "filename": filename, "size": file.Size, "width": cfg.Width, "height": cfg.Height, "storage_id": storageID})
}

// Failed uploads retain their database record whenever object cleanup fails.
func (s *Server) discardPending(id string, b interface {
	Delete(context.Context, string) error
}, key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := b.Delete(ctx, key); err != nil {
		slog.Error("pending object cleanup failed", "image_id", id, "error", err)
		return
	}
	if _, err := s.db.Exec(ctx, "DELETE FROM images WHERE id=$1 AND state='pending'", id); err != nil {
		slog.Error("pending record cleanup failed", "image_id", id, "error", err)
	}
}

func markdownAlt(name string) string {
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "\n", " ", "\r", " ").Replace(name)
}

func (s *Server) listImages(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Page      int    `json:"page"`
		Search    string `json:"search"`
		StorageID string `json:"storage_id"`
		Trashed   bool   `json:"trashed"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Page > 100000 {
		return problem(400, "invalid_page", "Page is too large")
	}
	if req.StorageID != "" {
		if err := parseID(req.StorageID); err != nil {
			return err
		}
	}
	if len(req.Search) > 255 {
		return problem(400, "invalid_search", "Search is too long")
	}
	args := []any{"%" + req.Search + "%"}
	filter := ` WHERE i.state='ready' AND i.filename ILIKE $1`
	orderBy := ` ORDER BY i.created_at DESC,i.id`
	if req.Trashed {
		filter += ` AND i.deleted_at IS NOT NULL`
		orderBy = ` ORDER BY i.deleted_at DESC,i.id`
	} else {
		filter += ` AND i.deleted_at IS NULL`
	}
	if req.StorageID != "" {
		args = append(args, req.StorageID)
		filter += ` AND i.storage_id=$2`
	}
	var total int
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images i"+filter, args...).Scan(&total); err != nil {
		return err
	}
	rows, err := s.db.Query(r.Context(), `SELECT i.id,i.filename,i.storage_id,s.name,i.mime,i.extension,i.size,i.width,i.height,i.sha256,i.created_at,i.deleted_at FROM images i JOIN storages s ON s.id=i.storage_id`+filter+orderBy+` LIMIT 24 OFFSET $`+strconv.Itoa(len(args)+1), append(args, (req.Page-1)*24)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []imageView{}
	for rows.Next() {
		var v imageView
		if err := rows.Scan(&v.ID, &v.Filename, &v.StorageID, &v.StorageName, &v.MIME, &v.Extension, &v.Size, &v.Width, &v.Height, &v.SHA256, &v.CreatedAt, &v.DeletedAt); err != nil {
			return err
		}
		v.URL = s.imageURL(v.ID, v.Extension)
		if req.Trashed {
			v.ThumbnailURL = "/api/trash/preview/" + v.ID + "." + v.Extension
		} else {
			v.ThumbnailURL = "/t/" + v.ID + "." + v.Extension
		}
		v.Markdown = "![" + markdownAlt(v.Filename) + "](" + v.URL + ")"
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": list, "total": total, "page": req.Page, "page_size": 24})
}

func (s *Server) softDeleteIDs(ctx context.Context, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tag, err := s.db.Exec(ctx, "UPDATE images SET deleted_at=NOW() WHERE id = ANY($1::uuid[]) AND state='ready' AND deleted_at IS NULL", ids)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		s.forgetImage(id)
		_ = os.Remove(s.thumbnailPath(id))
	}
	return tag.RowsAffected(), nil
}

func validateIDs(ids []string) error {
	if len(ids) == 0 || len(ids) > 100 {
		return problem(400, "invalid_ids", "Expected between 1 and 100 image IDs")
	}
	for _, id := range ids {
		if err := parseID(id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) deleteImage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	if _, err := s.softDeleteIDs(r.Context(), []string{req.ID}); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) batchDeleteImages(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := validateIDs(req.IDs); err != nil {
		return err
	}
	count, err := s.softDeleteIDs(r.Context(), req.IDs)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"deleted": count})
}

func (s *Server) restoreImages(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := validateIDs(req.IDs); err != nil {
		return err
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE images SET deleted_at=NULL WHERE id = ANY($1::uuid[]) AND state='ready' AND deleted_at IS NOT NULL", req.IDs)
	if err != nil {
		return err
	}
	for _, id := range req.IDs {
		s.forgetImage(id)
	}
	return respond(w, 200, map[string]any{"restored": tag.RowsAffected()})
}

func (s *Server) purgeImages(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := validateIDs(req.IDs); err != nil {
		return err
	}
	purged := 0
	for _, id := range req.IDs {
		if err := s.removeImage(r.Context(), id, false); err != nil {
			return err
		}
		purged++
	}
	return respond(w, 200, map[string]any{"purged": purged})
}

func (s *Server) emptyTrash(w http.ResponseWriter, r *http.Request) error {
	var req struct{}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	purged := 0
	for {
		rows, err := s.db.Query(r.Context(), "SELECT id FROM images WHERE state='ready' AND deleted_at IS NOT NULL ORDER BY deleted_at ASC, id LIMIT 100")
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			if err := s.removeImage(r.Context(), id, false); err != nil {
				return err
			}
			purged++
		}
	}
	return respond(w, 200, map[string]any{"purged": purged})
}

func (s *Server) trashRetentionDays(ctx context.Context) int {
	var raw string
	if err := s.db.QueryRow(ctx, "SELECT value FROM settings WHERE key='trash_retention_days'").Scan(&raw); err != nil {
		return 30
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 0 || days > 365 {
		return 30
	}
	return days
}

func (s *Server) trashSettings(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		RetentionDays *int `json:"retention_days"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if req.RetentionDays != nil {
		days := *req.RetentionDays
		if days < 0 || days > 365 {
			return problem(400, "invalid_retention_days", "回收站保留天数需为 0（永不清空）或 1–365 天")
		}
		if _, err := s.db.Exec(r.Context(), "INSERT INTO settings(key, value) VALUES ('trash_retention_days', $1) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value", strconv.Itoa(days)); err != nil {
			return err
		}
	}
	days := s.trashRetentionDays(r.Context())
	var count int
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images WHERE state='ready' AND deleted_at IS NOT NULL").Scan(&count); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"retention_days": days, "count": count})
}

func (s *Server) serveTrashPreview(w http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "Image not found")
	}
	var storageID, key, mime, extension string
	err := s.db.QueryRow(r.Context(), "SELECT storage_id,object_key,mime,extension FROM images WHERE id=$1 AND state='ready' AND deleted_at IS NOT NULL", id).Scan(&storageID, &key, &mime, &extension)
	if errors.Is(err, pgx.ErrNoRows) || ext != "."+extension {
		return problem(404, "image_not_found", "Image not found")
	}
	if err != nil {
		return err
	}
	_, b, err := s.storageAndBackend(r.Context(), storageID)
	if err != nil {
		return err
	}
	obj, err := b.Open(r.Context(), key)
	if err != nil {
		slog.Error("trash preview read failed", "image_id", id, "error", err)
		return problem(502, "image_unavailable", "Image storage is temporarily unavailable")
	}
	defer obj.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, obj)
	return nil
}

// A row lock serializes deletion and cleanup across application instances.
func (s *Server) removeImage(ctx context.Context, id string, staleOnly bool) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var storageID, key, state string
	err = tx.QueryRow(ctx, "SELECT storage_id,object_key,state FROM images WHERE id=$1 FOR UPDATE", id).Scan(&storageID, &key, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if staleOnly && state == "ready" {
		return tx.Commit(ctx)
	}
	if state == "pending" && !staleOnly {
		return problem(409, "image_busy", "Image upload is still in progress")
	}
	if _, err = tx.Exec(ctx, "UPDATE images SET state='deleting' WHERE id=$1", id); err != nil {
		return err
	}
	_, b, err := s.storageAndBackend(ctx, storageID)
	if err != nil {
		return err
	}
	if err = b.Delete(ctx, key); err != nil {
		slog.Error("object deletion failed", "image_id", id, "error", err)
		return problem(502, "delete_failed", "Storage deletion failed. Please retry.")
	}
	if _, err = tx.Exec(ctx, "DELETE FROM images WHERE id=$1", id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.forgetImage(id)
	_ = os.Remove(s.thumbnailPath(id))
	return nil
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "Image not found")
	}
	entry, ok := s.cachedImage(id)
	if !ok {
		var err error
		entry, err = s.loadImage(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(404, "image_not_found", "Image not found")
		}
		if err != nil {
			return err
		}
		s.cacheImage(id, entry)
	}
	if ext != "."+entry.extension {
		return problem(404, "image_not_found", "Image not found")
	}
	_, b, err := s.storageAndBackend(r.Context(), entry.storageID)
	if err != nil {
		return err
	}
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	if link := b.PublicURL(entry.key); link != "" {
		w.Header().Set("Cache-Control", "no-cache")
		http.Redirect(w, r, link, http.StatusTemporaryRedirect)
		return nil
	}
	etag := `"` + entry.sha256 + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=300")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(304)
		return nil
	}
	obj, err := b.Open(r.Context(), entry.key)
	if err != nil {
		slog.Error("object read failed", "image_id", id, "error", err)
		return problem(502, "image_unavailable", "Image storage is temporarily unavailable")
	}
	defer obj.Close()
	w.Header().Set("Content-Type", entry.mime)
	w.Header().Set("Content-Disposition", `inline; filename="`+id+ext+`"`)
	if f, ok := obj.(*os.File); ok {
		http.ServeContent(w, r, file, entry.created, f)
		return nil
	}
	w.Header().Set("Content-Length", strconv.FormatInt(entry.size, 10))
	if r.Method == "HEAD" {
		return nil
	}
	if _, err = io.Copy(w, obj); err != nil {
		slog.Warn("image response interrupted", "image_id", id, "error", err)
	}
	return nil
}

func (s *Server) serveThumbnail(w http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "Image not found")
	}
	entry, ok := s.cachedImage(id)
	if !ok {
		var err error
		entry, err = s.loadImage(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(404, "image_not_found", "Image not found")
		}
		if err != nil {
			return err
		}
		s.cacheImage(id, entry)
	}
	if ext != "."+entry.extension {
		return problem(404, "image_not_found", "Image not found")
	}
	if int64(entry.width)*int64(entry.height) > 40_000_000 {
		http.Redirect(w, r, s.imageURL(id, entry.extension), http.StatusTemporaryRedirect)
		return nil
	}
	cachePath := s.thumbnailPath(id)
	if _, err := os.Stat(cachePath); errors.Is(err, os.ErrNotExist) {
		select {
		case s.thumbnailSlots <- struct{}{}:
			defer func() { <-s.thumbnailSlots }()
		case <-r.Context().Done():
			return r.Context().Err()
		}
		if _, err := os.Stat(cachePath); errors.Is(err, os.ErrNotExist) {
			if err = s.createThumbnail(r.Context(), entry, cachePath); err != nil {
				slog.Warn("thumbnail generation failed", "image_id", id, "error", err)
				http.Redirect(w, r, s.imageURL(id, entry.extension), http.StatusTemporaryRedirect)
				return nil
			}
		} else if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	etag := `"` + entry.sha256 + "-thumb" + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	http.ServeFile(w, r, cachePath)
	return nil
}

func (s *Server) createThumbnail(ctx context.Context, entry cachedImage, target string) error {
	_, backend, err := s.storageAndBackend(ctx, entry.storageID)
	if err != nil {
		return err
	}
	object, err := backend.Open(ctx, entry.key)
	if err != nil {
		return err
	}
	defer object.Close()
	source, _, err := image.Decode(object)
	if err != nil {
		return err
	}
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	if width > 480 {
		height = height * 480 / width
		width = 480
	}
	if height > 480 {
		width = width * 480 / height
		height = 480
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	resized := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(resized, resized.Bounds(), image.White, image.Point{}, draw.Src)
	xdraw.ApproxBiLinear.Scale(resized, resized.Bounds(), source, source.Bounds(), draw.Over, nil)
	if err = os.MkdirAll(filepath.Dir(target), 0750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(target), ".thumbnail-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err = jpeg.Encode(temporary, resized, &jpeg.Options{Quality: 82}); err != nil {
		temporary.Close()
		return err
	}
	if err = temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), target)
}

func (s *Server) CleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cleanup(ctx)
		}
	}
}

func (s *Server) cleanup(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	_, _ = s.db.Exec(ctx, "DELETE FROM sessions WHERE expires_at<NOW()")
	rows, err := s.db.Query(ctx, "SELECT id FROM images WHERE state IN ('pending','deleting') AND created_at<NOW()-INTERVAL '1 hour' LIMIT 100")
	if err != nil {
		slog.Error("cleanup query failed", "error", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := s.removeImage(ctx, id, true); err != nil {
			slog.Error("stale upload cleanup failed", "image_id", id, "error", err)
		}
	}
	if days := s.trashRetentionDays(ctx); days > 0 {
		trashRows, err := s.db.Query(ctx, "SELECT id FROM images WHERE state='ready' AND deleted_at IS NOT NULL AND deleted_at < NOW() - make_interval(days => $1) ORDER BY deleted_at ASC LIMIT 100", days)
		if err != nil {
			slog.Error("trash cleanup query failed", "error", err)
			return
		}
		var expired []string
		for trashRows.Next() {
			var id string
			if err = trashRows.Scan(&id); err != nil {
				break
			}
			expired = append(expired, id)
		}
		trashRows.Close()
		for _, id := range expired {
			if err := s.removeImage(ctx, id, false); err != nil {
				slog.Error("trash auto-purge failed", "image_id", id, "error", err)
			}
		}
	}
}
