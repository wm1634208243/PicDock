package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "golang.org/x/image/webp"
)

type imageView struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	StorageID   string    `json:"storage_id"`
	StorageName string    `json:"storage_name"`
	MIME        string    `json:"mime"`
	Extension   string    `json:"extension"`
	Size        int64     `json:"size"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"created_at"`
	URL         string    `json:"url"`
	Markdown    string    `json:"markdown"`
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
	v, err := s.storage(r.Context(), storageID)
	if err != nil {
		return err
	}
	b, err := s.backend(v)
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
	var total int
	args := []any{"%" + req.Search + "%", req.StorageID}
	filter := ` WHERE i.state='ready' AND i.filename ILIKE $1 AND ($2='' OR i.storage_id::text=$2)`
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images i"+filter, args...).Scan(&total); err != nil {
		return err
	}
	rows, err := s.db.Query(r.Context(), `SELECT i.id,i.filename,i.storage_id,s.name,i.mime,i.extension,i.size,i.width,i.height,i.sha256,i.created_at FROM images i JOIN storages s ON s.id=i.storage_id`+filter+` ORDER BY i.created_at DESC,i.id LIMIT 24 OFFSET $3`, append(args, (req.Page-1)*24)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []imageView{}
	for rows.Next() {
		var v imageView
		if err := rows.Scan(&v.ID, &v.Filename, &v.StorageID, &v.StorageName, &v.MIME, &v.Extension, &v.Size, &v.Width, &v.Height, &v.SHA256, &v.CreatedAt); err != nil {
			return err
		}
		v.URL = s.imageURL(v.ID, v.Extension)
		v.Markdown = "![" + markdownAlt(v.Filename) + "](" + v.URL + ")"
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": list, "total": total, "page": req.Page, "page_size": 24})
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
	if err := s.removeImage(r.Context(), req.ID, false); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"deleted": true})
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
	v, err := s.storage(ctx, storageID)
	if err != nil {
		return err
	}
	b, err := s.backend(v)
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
	return tx.Commit(ctx)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "Image not found")
	}
	var storageID, key, mime, expectedExt, sum string
	var size int64
	var created time.Time
	err := s.db.QueryRow(r.Context(), "SELECT storage_id,object_key,mime,extension,size,sha256,created_at FROM images WHERE id=$1 AND state='ready'", id).Scan(&storageID, &key, &mime, &expectedExt, &size, &sum, &created)
	if errors.Is(err, pgx.ErrNoRows) || ext != "."+expectedExt && err == nil {
		return problem(404, "image_not_found", "Image not found")
	}
	if err != nil {
		return err
	}
	v, err := s.storage(r.Context(), storageID)
	if err != nil {
		return err
	}
	b, err := s.backend(v)
	if err != nil {
		return err
	}
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	if link := b.PublicURL(key); link != "" {
		w.Header().Set("Cache-Control", "no-cache")
		http.Redirect(w, r, link, http.StatusTemporaryRedirect)
		return nil
	}
	etag := `"` + sum + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=300")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(304)
		return nil
	}
	obj, err := b.Open(r.Context(), key)
	if err != nil {
		slog.Error("object read failed", "image_id", id, "error", err)
		return problem(502, "image_unavailable", "Image storage is temporarily unavailable")
	}
	defer obj.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", `inline; filename="`+id+ext+`"`)
	if f, ok := obj.(*os.File); ok {
		http.ServeContent(w, r, file, created, f)
		return nil
	}
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	if r.Method == "HEAD" {
		return nil
	}
	if _, err = io.Copy(w, obj); err != nil {
		slog.Warn("image response interrupted", "image_id", id, "error", err)
	}
	return nil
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
}
