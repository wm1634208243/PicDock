package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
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
	"github.com/wm1634208243/PicDock/internal/storage"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const maxThumbnailPixels = 25_000_000

const (
	defaultImagePageSize = 24
	minImagePageSize     = 1
	maxImagePageSize     = 100
)

func normalizeImagePageSize(n int) int {
	if n == 0 {
		return defaultImagePageSize
	}
	if n < minImagePageSize {
		return minImagePageSize
	}
	if n > maxImagePageSize {
		return maxImagePageSize
	}
	return n
}

type imageView struct {
	ID            string     `json:"id"`
	Filename      string     `json:"filename"`
	Alt           string     `json:"alt"`
	Tags          []string   `json:"tags"`
	AlbumID       *string    `json:"album_id,omitempty"`
	AlbumName     *string    `json:"album_name,omitempty"`
	StorageID     string     `json:"storage_id"`
	StorageName   string     `json:"storage_name"`
	MIME          string     `json:"mime"`
	Extension     string     `json:"extension"`
	Size          int64      `json:"size"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	SHA256        string     `json:"sha256"`
	CreatedAt     time.Time  `json:"created_at"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty"`
	URL           string     `json:"url"`
	ThumbnailURL  string     `json:"thumbnail_url"`
	IsLive        bool       `json:"is_live,omitempty"`
	LiveVideoURL  string     `json:"live_video_url,omitempty"`
	LiveVideoSize int64      `json:"live_video_size,omitempty"`
	Markdown      string     `json:"markdown"`
	HTML          string     `json:"html"`
	BBCode        string     `json:"bbcode"`
	liveVideoKey  string
}

func (s *Server) decorateImage(v *imageView, trashed bool) {
	if v.Tags == nil {
		v.Tags = []string{}
	}
	v.URL = s.imageURL(v.ID, v.Extension)
	if trashed {
		v.ThumbnailURL = "/api/trash/preview/" + v.ID + "." + v.Extension
	} else {
		v.ThumbnailURL = "/t/" + v.ID + "." + v.Extension
	}
	if v.liveVideoKey != "" {
		v.IsLive = true
		if !trashed {
			liveExt := strings.TrimPrefix(strings.ToLower(path.Ext(v.liveVideoKey)), ".")
			if liveExt == "" {
				liveExt = "mov"
			}
			v.LiveVideoURL = s.liveVideoURL(v.ID, liveExt)
		}
	}
	label := v.Alt
	if strings.TrimSpace(label) == "" {
		label = v.Filename
	}
	v.Markdown = "![" + markdownAlt(label) + "](" + v.URL + ")"
	v.HTML = `<img src="` + html.EscapeString(v.URL) + `" alt="` + html.EscapeString(label) + `" />`
	v.BBCode = "[img]" + v.URL + "[/img]"
}

func validateLiveVideoHeader(filename string, hdr []byte) (ext, mime string, ok bool) {
	if len(hdr) < 12 || string(hdr[4:8]) != "ftyp" {
		return "", "", false
	}
	rawExt := strings.ToLower(strings.TrimPrefix(path.Ext(filename), "."))
	switch rawExt {
	case "mp4", "m4v":
		return "mp4", "video/mp4", true
	case "mov", "qt", "":
		return "mov", "video/quicktime", true
	default:
		return "", "", false
	}
}

func normalizeTags(raw []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range raw {
		for _, piece := range strings.FieldsFunc(item, func(r rune) bool {
			return r == ',' || r == '，' || r == ';' || r == '；'
		}) {
			t := strings.TrimSpace(piece)
			if t == "" || len(t) > 40 {
				continue
			}
			key := strings.ToLower(t)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, t)
			if len(out) >= 20 {
				return out
			}
		}
	}
	return out
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) error {
	select {
	case s.uploadSlots <- struct{}{}:
		defer func() { <-s.uploadSlots }()
	default:
		return problem(429, "upload_busy", "当前上传并发已满，请稍后重试。")
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes*2+2*1024*1024)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return problem(413, "invalid_upload", "无效的上传请求，或文件超过大小上限。")
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		return problem(400, "invalid_file", "请在 file 字段中上传一张图片。")
	}
	file := files[0]
	if file.Size < 1 || file.Size > s.cfg.MaxUploadBytes {
		return problem(413, "file_too_large", "图片大小超过配置上限。")
	}
	filename := path.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
	if len(filename) > 255 {
		return problem(400, "invalid_filename", "文件名长度不能超过 255 字节。")
	}
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	cfg, format, err := decodeImageConfig(reader)
	if err != nil {
		return problem(400, "invalid_image", "仅支持 JPEG、PNG、GIF、WebP 和 AVIF 图片格式。")
	}
	extensions := map[string]string{"jpeg": "jpg", "png": "png", "gif": "gif", "webp": "webp", "avif": "avif"}
	ext, ok := extensions[format]
	if !ok || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 100_000_000 {
		return problem(400, "invalid_image", "图片尺寸无效或超过一亿像素。")
	}
	if _, err = reader.Seek(0, 0); err != nil {
		return err
	}

	settings := s.loadSettings(r.Context())

	// Optional Apple Live Photo companion video (.MOV / .MP4)
	var liveReader io.Reader
	var liveExt, liveMime string
	var liveSize int64
	if liveFiles := r.MultipartForm.File["live_video"]; len(liveFiles) > 0 {
		if len(liveFiles) != 1 {
			return problem(400, "invalid_live_video", "每张实况照片仅支持绑定一个伴生视频。")
		}
		liveFile := liveFiles[0]
		if liveFile.Size < 1 || liveFile.Size > s.cfg.MaxUploadBytes {
			return problem(413, "live_video_too_large", "实况伴生视频大小超过配置上限。")
		}
		lf, openErr := liveFile.Open()
		if openErr != nil {
			return openErr
		}
		defer lf.Close()
		hdr := make([]byte, 16)
		n, _ := io.ReadFull(lf, hdr)
		var valid bool
		liveExt, liveMime, valid = validateLiveVideoHeader(liveFile.Filename, hdr[:n])
		if !valid {
			return problem(400, "invalid_live_video", "实况伴生视频仅支持苹果 MOV 或 MP4 视频文件。")
		}
		if _, err = lf.Seek(0, 0); err != nil {
			return err
		}
		liveReader = lf
		liveSize = liveFile.Size
	}

	var uploadReader io.Reader = reader
	uploadSize := file.Size
	var sum string
	if format == "jpeg" {
		stillSize := file.Size
		// Auto-detect Android Motion Photos (Pixel, Xiaomi, Samsung, OPPO, vivo, etc.) in O(64 KiB) RAM.
		if liveReader == nil {
			if stillEnd, mp4Start, mp4Size, isMotion := extractAndroidMotionPhotoSeeker(reader, file.Size); isMotion {
				stillSize = stillEnd
				liveReader = io.NewSectionReader(reader, mp4Start, mp4Size)
				liveSize = mp4Size
				liveExt = "mp4"
				liveMime = "video/mp4"
			}
		}
		stillSection := io.NewSectionReader(reader, 0, stillSize)
		var strippedFile *os.File
		if settings.StripEXIF {
			tmp, tmpErr := os.CreateTemp("", "picdock-strip-*.jpg")
			if tmpErr == nil {
				hash := sha256.New()
				written, changed, stripErr := stripJPEGMetadataStream(stillSection, io.MultiWriter(tmp, hash))
				if stripErr == nil && changed && written > 0 {
					if _, seekErr := tmp.Seek(0, io.SeekStart); seekErr == nil {
						strippedFile = tmp
						defer func() {
							_ = strippedFile.Close()
							_ = os.Remove(strippedFile.Name())
						}()
						uploadReader = strippedFile
						uploadSize = written
						sum = hex.EncodeToString(hash.Sum(nil))
					} else {
						_ = tmp.Close()
						_ = os.Remove(tmp.Name())
					}
				} else {
					_ = tmp.Close()
					_ = os.Remove(tmp.Name())
				}
			}
		}
		if strippedFile == nil {
			stillSection = io.NewSectionReader(reader, 0, stillSize)
			hash := sha256.New()
			if _, err = io.Copy(hash, stillSection); err != nil {
				return err
			}
			sum = hex.EncodeToString(hash.Sum(nil))
			uploadSize = stillSize
			uploadReader = io.NewSectionReader(reader, 0, stillSize)
		}
	} else {
		hash := sha256.New()
		if _, err = io.Copy(hash, reader); err != nil {
			return err
		}
		sum = hex.EncodeToString(hash.Sum(nil))
		if _, err = reader.Seek(0, 0); err != nil {
			return err
		}
	}

	force := r.FormValue("force") == "1" || r.FormValue("force") == "true"
	var duplicateID string
	var existing imageView
	err = s.db.QueryRow(r.Context(), `
SELECT i.id, i.filename, i.alt, i.tags, i.album_id, a.name, i.storage_id, s.name, i.mime, i.extension, i.size, i.width, i.height, i.sha256, i.live_video_key, i.live_video_size, i.created_at
FROM images i
JOIN storages s ON s.id = i.storage_id
LEFT JOIN albums a ON a.id = i.album_id
WHERE i.sha256 = $1 AND i.state = 'ready' AND i.deleted_at IS NULL AND i.uploaded_by = $2
ORDER BY i.created_at ASC
LIMIT 1`, sum, s.uploadOwner(r)).Scan(&existing.ID, &existing.Filename, &existing.Alt, &existing.Tags, &existing.AlbumID, &existing.AlbumName, &existing.StorageID, &existing.StorageName, &existing.MIME, &existing.Extension, &existing.Size, &existing.Width, &existing.Height, &existing.SHA256, &existing.liveVideoKey, &existing.LiveVideoSize, &existing.CreatedAt)
	if err == nil {
		duplicateID = existing.ID
		if settings.DedupeMode == "reuse" && !force && (liveReader == nil || existing.liveVideoKey != "") {
			s.decorateImage(&existing, false)
			resp := map[string]any{
				"id": existing.ID, "url": existing.URL, "thumbnail_url": existing.ThumbnailURL,
				"markdown": existing.Markdown, "html": existing.HTML, "bbcode": existing.BBCode,
				"filename": existing.Filename, "size": existing.Size, "width": existing.Width,
				"height": existing.Height, "storage_id": existing.StorageID, "duplicate": true,
			}
			if existing.IsLive {
				resp["is_live"] = true
				resp["live_video_url"] = existing.LiveVideoURL
				resp["live_video_size"] = existing.LiveVideoSize
			}
			return respond(w, 200, resp)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	storageID := r.FormValue("storage_id")
	if storageID == "" {
		if bound, ok := r.Context().Value(tokenStorageKey{}).(string); ok && bound != "" {
			storageID = bound
		}
	}
	if storageID == "" {
		if err = s.db.QueryRow(r.Context(), "SELECT id FROM storages WHERE is_default").Scan(&storageID); err != nil {
			return err
		}
	} else if err = parseID(storageID); err != nil {
		return err
	}
	var albumID *string
	if rawAlbum := strings.TrimSpace(r.FormValue("album_id")); rawAlbum != "" {
		if err = parseID(rawAlbum); err != nil {
			return err
		}
		albumID = &rawAlbum
	}
	alt := strings.TrimSpace(r.FormValue("alt"))
	if len(alt) > 255 {
		alt = alt[:255]
	}
	tags := normalizeTags(r.MultipartForm.Value["tags"])

	candidates := []string{storageID}
	if settings.StorageQuotaFailover {
		fallbacks, fbErr := s.fallbackStorageIDs(r.Context(), storageID)
		if fbErr != nil {
			return fbErr
		}
		candidates = append(candidates, fallbacks...)
	}

	id := uuid.NewString()
	datePrefix := time.Now().UTC().Format("2006/0102/")
	key := datePrefix + id + "." + ext
	var liveKey string
	if liveReader != nil && liveSize > 0 {
		liveKey = datePrefix + id + "." + liveExt
	}
	mime := "image/" + format
	if format == "jpeg" {
		mime = "image/jpeg"
	}
	incomingObjects := int64(1)
	if liveKey != "" {
		incomingObjects = 2
	}

	var (
		chosenStorageID string
		chosenRecord    storageRecord
		b               *storage.Backend
	)
	for idx, candID := range candidates {
		candRecord, candBackend, candErr := s.storageAndBackend(r.Context(), candID)
		if candErr != nil {
			if idx == 0 {
				return candErr
			}
			slog.Warn("fallback storage unavailable, skipping", "storage_id", candID, "error", candErr)
			continue
		}
		reservation, txErr := s.db.Begin(r.Context())
		if txErr != nil {
			return txErr
		}
		quotaErr := s.enforceStorageQuotaTx(r.Context(), reservation, candRecord.Config, candID, uploadSize+liveSize, incomingObjects)
		if quotaErr != nil {
			_ = reservation.Rollback(r.Context())
			if errors.Is(quotaErr, errQuotaExceeded) {
				if idx < len(candidates)-1 {
					slog.Info("storage quota exceeded, trying fallback storage", "storage_id", candID)
				}
				continue
			}
			return quotaErr
		}
		_, insertErr := reservation.Exec(r.Context(), `INSERT INTO images(id,storage_id,album_id,object_key,filename,alt,tags,mime,extension,size,width,height,sha256,live_video_key,live_video_mime,live_video_size,state,uploaded_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'pending',$17)`, id, candID, albumID, key, filename, alt, tags, mime, ext, uploadSize, cfg.Width, cfg.Height, sum, liveKey, liveMime, liveSize, s.uploadOwner(r))
		if insertErr != nil {
			_ = reservation.Rollback(r.Context())
			return insertErr
		}
		if commitErr := reservation.Commit(r.Context()); commitErr != nil {
			return commitErr
		}
		chosenStorageID = candID
		chosenRecord = candRecord
		b = candBackend
		break
	}
	if chosenStorageID == "" {
		if settings.StorageQuotaFailover && len(candidates) > 1 {
			return problem(413, "storage_quota_exceeded", "所有可用存储均已达到额度保护上限，本次上传已停止。")
		}
		return problem(413, "storage_quota_exceeded", "已达到存储额度保护上限，本次上传已停止。")
	}

	// Keep the pending record until a successful write and database transition.
	if err = b.Put(r.Context(), key, uploadReader, uploadSize, mime); err != nil {
		slog.Error("object upload failed", "image_id", id, "error", err)
		s.discardPending(id, b, key)
		return problem(502, "upload_failed", "写入存储失败，请检查存储配置与权限。")
	}
	if liveKey != "" {
		if err = b.Put(r.Context(), liveKey, liveReader, liveSize, liveMime); err != nil {
			slog.Error("live video upload failed", "image_id", id, "error", err)
			s.discardPending(id, b, key, liveKey)
			return problem(502, "upload_failed", "写入实况伴生视频失败，请检查存储配置与权限。")
		}
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE images SET state='ready' WHERE id=$1 AND state='pending'", id)
	if err != nil || tag.RowsAffected() != 1 {
		if err == nil {
			err = errors.New("pending image state changed")
		}
		return err
	}
	link := s.imageURL(id, ext)
	label := alt
	if label == "" {
		label = filename
	}
	payload := map[string]any{
		"id":            id,
		"url":           link,
		"thumbnail_url": "/t/" + id + "." + ext,
		"markdown":      "![" + markdownAlt(label) + "](" + link + ")",
		"html":          `<img src="` + html.EscapeString(link) + `" alt="` + html.EscapeString(label) + `" />`,
		"bbcode":        "[img]" + link + "[/img]",
		"filename":      filename,
		"size":          uploadSize,
		"width":         cfg.Width,
		"height":        cfg.Height,
		"storage_id":    chosenStorageID,
		"storage_name":  chosenRecord.Name,
	}
	if chosenStorageID != storageID {
		payload["failover"] = true
		payload["original_storage_id"] = storageID
	}
	if liveKey != "" {
		payload["is_live"] = true
		payload["live_video_url"] = s.liveVideoURL(id, liveExt)
		payload["live_video_size"] = liveSize
	}
	if duplicateID != "" {
		payload["duplicate_id"] = duplicateID
	}
	return respond(w, 201, payload)
}

// Failed uploads retain their database record whenever object cleanup fails.
func (s *Server) discardPending(id string, b interface {
	Delete(context.Context, string) error
}, keys ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, key := range keys {
		if key == "" {
			continue
		}
		if err := b.Delete(ctx, key); err != nil {
			slog.Error("pending object cleanup failed", "image_id", id, "key", key, "error", err)
			return
		}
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
		PageSize  int    `json:"page_size"`
		Search    string `json:"search"`
		StorageID string `json:"storage_id"`
		AlbumID   string `json:"album_id"`
		Tag       string `json:"tag"`
		Format    string `json:"format"`
		Sort      string `json:"sort"`
		Trashed   bool   `json:"trashed"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Page > 100000 {
		return problem(400, "invalid_page", "页码超出范围")
	}
	pageSize := normalizeImagePageSize(req.PageSize)
	if req.StorageID != "" {
		if err := parseID(req.StorageID); err != nil {
			return err
		}
	}
	if req.AlbumID != "" && req.AlbumID != "__none__" {
		if err := parseID(req.AlbumID); err != nil {
			return err
		}
	}
	if len(req.Search) > 255 {
		return problem(400, "invalid_search", "搜索关键字过长")
	}
	args := []any{}
	filter := ` WHERE i.state='ready'`
	filter += s.appendOwnerFilter(r, "i", &args)
	if search := strings.TrimSpace(req.Search); search != "" {
		args = append(args, "%"+search+"%")
		p := "$" + strconv.Itoa(len(args))
		filter += ` AND (i.filename ILIKE ` + p + ` OR i.alt ILIKE ` + p + ` OR EXISTS (SELECT 1 FROM unnest(i.tags) AS t WHERE t ILIKE ` + p + `))`
	}
	if req.Trashed {
		filter += ` AND i.deleted_at IS NOT NULL`
	} else {
		filter += ` AND i.deleted_at IS NULL`
	}
	if req.StorageID != "" {
		args = append(args, req.StorageID)
		filter += ` AND i.storage_id=$` + strconv.Itoa(len(args))
	}
	if req.AlbumID == "__none__" {
		filter += ` AND i.album_id IS NULL`
	} else if req.AlbumID != "" {
		args = append(args, req.AlbumID)
		filter += ` AND i.album_id=$` + strconv.Itoa(len(args))
	}
	if tag := strings.TrimSpace(req.Tag); tag != "" {
		args = append(args, []string{tag})
		filter += ` AND i.tags @> $` + strconv.Itoa(len(args)) + `::text[]`
	}
	if req.Format != "" {
		fmtVal := strings.ToLower(strings.TrimSpace(req.Format))
		if fmtVal == "jpeg" {
			fmtVal = "jpg"
		}
		if fmtVal == "jpg" || fmtVal == "png" || fmtVal == "gif" || fmtVal == "webp" || fmtVal == "avif" {
			args = append(args, fmtVal)
			filter += ` AND i.extension=$` + strconv.Itoa(len(args))
		}
	}
	orderBy := ` ORDER BY i.created_at DESC, i.id`
	if req.Trashed {
		orderBy = ` ORDER BY i.deleted_at DESC, i.id`
	}
	switch req.Sort {
	case "oldest":
		orderBy = ` ORDER BY i.created_at ASC, i.id`
	case "size_desc":
		orderBy = ` ORDER BY i.size DESC, i.created_at DESC, i.id`
	case "size_asc":
		orderBy = ` ORDER BY i.size ASC, i.created_at DESC, i.id`
	case "name_asc":
		orderBy = ` ORDER BY i.filename ASC, i.created_at DESC, i.id`
	}
	var total int
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images i"+filter, args...).Scan(&total); err != nil {
		return err
	}
	rows, err := s.db.Query(r.Context(), `
SELECT i.id, i.filename, i.alt, i.tags, i.album_id, a.name, i.storage_id, s.name,
       i.mime, i.extension, i.size, i.width, i.height, i.sha256, i.live_video_key, i.live_video_size, i.created_at, i.deleted_at
FROM images i
JOIN storages s ON s.id = i.storage_id
LEFT JOIN albums a ON a.id = i.album_id`+filter+orderBy+` LIMIT $`+strconv.Itoa(len(args)+1)+` OFFSET $`+strconv.Itoa(len(args)+2), append(args, pageSize, (req.Page-1)*pageSize)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []imageView{}
	for rows.Next() {
		var v imageView
		if err := rows.Scan(&v.ID, &v.Filename, &v.Alt, &v.Tags, &v.AlbumID, &v.AlbumName, &v.StorageID, &v.StorageName, &v.MIME, &v.Extension, &v.Size, &v.Width, &v.Height, &v.SHA256, &v.liveVideoKey, &v.LiveVideoSize, &v.CreatedAt, &v.DeletedAt); err != nil {
			return err
		}
		s.decorateImage(&v, req.Trashed)
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": list, "total": total, "page": req.Page, "page_size": pageSize})
}

func (s *Server) updateImage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID       string   `json:"id"`
		Filename *string  `json:"filename"`
		Alt      *string  `json:"alt"`
		Tags     []string `json:"tags"`
		AlbumID  *string  `json:"album_id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	if err := s.requireOwnedImage(r, req.ID); err != nil {
		return err
	}
	if req.Filename != nil {
		name := strings.TrimSpace(*req.Filename)
		if name == "" || len(name) > 255 {
			return problem(400, "invalid_filename", "文件名长度需为 1–255 字节")
		}
		if _, err := s.db.Exec(r.Context(), "UPDATE images SET filename=$1 WHERE id=$2", name, req.ID); err != nil {
			return err
		}
	}
	if req.Alt != nil {
		alt := strings.TrimSpace(*req.Alt)
		if len(alt) > 255 {
			return problem(400, "invalid_alt", "Alt 文本不能超过 255 字节")
		}
		if _, err := s.db.Exec(r.Context(), "UPDATE images SET alt=$1 WHERE id=$2", alt, req.ID); err != nil {
			return err
		}
	}
	if req.Tags != nil {
		tags := normalizeTags(req.Tags)
		if _, err := s.db.Exec(r.Context(), "UPDATE images SET tags=$1 WHERE id=$2", tags, req.ID); err != nil {
			return err
		}
	}
	if req.AlbumID != nil {
		raw := strings.TrimSpace(*req.AlbumID)
		if raw == "" {
			if _, err := s.db.Exec(r.Context(), "UPDATE images SET album_id=NULL WHERE id=$1", req.ID); err != nil {
				return err
			}
		} else {
			if err := parseID(raw); err != nil {
				return err
			}
			if _, err := s.db.Exec(r.Context(), "UPDATE images SET album_id=$1 WHERE id=$2", raw, req.ID); err != nil {
				return err
			}
		}
	}
	var v imageView
	err := s.db.QueryRow(r.Context(), `
SELECT i.id, i.filename, i.alt, i.tags, i.album_id, a.name, i.storage_id, s.name,
       i.mime, i.extension, i.size, i.width, i.height, i.sha256, i.live_video_key, i.live_video_size, i.created_at, i.deleted_at
FROM images i
JOIN storages s ON s.id = i.storage_id
LEFT JOIN albums a ON a.id = i.album_id
WHERE i.id = $1`, req.ID).Scan(&v.ID, &v.Filename, &v.Alt, &v.Tags, &v.AlbumID, &v.AlbumName, &v.StorageID, &v.StorageName, &v.MIME, &v.Extension, &v.Size, &v.Width, &v.Height, &v.SHA256, &v.liveVideoKey, &v.LiveVideoSize, &v.CreatedAt, &v.DeletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(404, "image_not_found", "图片不存在")
	}
	if err != nil {
		return err
	}
	s.decorateImage(&v, v.DeletedAt != nil)
	return respond(w, 200, v)
}

func (s *Server) batchAlbumImages(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs     []string `json:"ids"`
		AlbumID string   `json:"album_id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := validateIDs(req.IDs); err != nil {
		return err
	}
	if err := s.requireOwnedIDs(r, req.IDs); err != nil {
		return err
	}
	var albumPtr *string
	if raw := strings.TrimSpace(req.AlbumID); raw != "" {
		if err := parseID(raw); err != nil {
			return err
		}
		albumPtr = &raw
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE images SET album_id=$1 WHERE id = ANY($2::uuid[]) AND state='ready'", albumPtr, req.IDs)
	if err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"updated": tag.RowsAffected()})
}

func (s *Server) batchDownloadImages(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := validateIDs(req.IDs); err != nil {
		return err
	}
	if err := s.requireOwnedIDs(r, req.IDs); err != nil {
		return err
	}
	rows, err := s.db.Query(r.Context(), `
SELECT id, storage_id, object_key, filename, extension, live_video_key
FROM images
WHERE id = ANY($1::uuid[]) AND state='ready' AND deleted_at IS NULL
ORDER BY created_at DESC`, req.IDs)
	if err != nil {
		return err
	}
	type dlItem struct {
		id, storageID, key, filename, ext, liveKey string
	}
	var items []dlItem
	for rows.Next() {
		var it dlItem
		if err := rows.Scan(&it.id, &it.storageID, &it.key, &it.filename, &it.ext, &it.liveKey); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if len(items) == 0 {
		return problem(404, "image_not_found", "未找到可下载的图片")
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="picdock-images.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	defer zw.Close()

	usedNames := map[string]int{}
	uniqueZipName := func(raw, fallbackExt string) string {
		base := path.Base(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
		if base == "" || base == "." || base == "/" {
			base = "image." + fallbackExt
		}
		if path.Ext(base) == "" && fallbackExt != "" {
			base += "." + fallbackExt
		}
		key := strings.ToLower(base)
		if n := usedNames[key]; n > 0 {
			ext := path.Ext(base)
			stem := strings.TrimSuffix(base, ext)
			base = fmt.Sprintf("%s (%d)%s", stem, n+1, ext)
		}
		usedNames[key]++
		return base
	}

	writeZipEntry := func(name string, src io.Reader) error {
		hdr := &zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now().UTC()}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = io.Copy(fw, src)
		return err
	}

	for _, it := range items {
		_, b, err := s.storageAndBackend(r.Context(), it.storageID)
		if err != nil {
			continue
		}
		obj, err := b.Open(r.Context(), it.key)
		if err != nil {
			continue
		}
		entryName := uniqueZipName(it.filename, it.ext)
		_ = writeZipEntry(entryName, obj)
		_ = obj.Close()

		if it.liveKey != "" {
			if liveObj, err := b.Open(r.Context(), it.liveKey); err == nil {
				liveExt := strings.TrimPrefix(strings.ToLower(path.Ext(it.liveKey)), ".")
				if liveExt == "" {
					liveExt = "mov"
				}
				stem := strings.TrimSuffix(entryName, path.Ext(entryName))
				_ = writeZipEntry(uniqueZipName(stem+"."+liveExt, liveExt), liveObj)
				_ = liveObj.Close()
			}
		}
	}
	return nil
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
		s.removeLiveCache(id)
	}
	return tag.RowsAffected(), nil
}

func validateIDs(ids []string) error {
	if len(ids) == 0 || len(ids) > 100 {
		return problem(400, "invalid_ids", "单次操作需选择 1–100 张图片")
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
	if err := s.requireOwnedImage(r, req.ID); err != nil {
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
	if err := s.requireOwnedIDs(r, req.IDs); err != nil {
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
	if err := s.requireOwnedIDs(r, req.IDs); err != nil {
		return err
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE images SET deleted_at=NULL WHERE id = ANY($1::uuid[]) AND state='ready' AND deleted_at IS NOT NULL", req.IDs)
	if err != nil {
		return err
	}
	for _, id := range req.IDs {
		s.forgetImage(id)
		_ = os.Remove(s.trashThumbnailPath(id))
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
	if err := s.requireOwnedIDs(r, req.IDs); err != nil {
		return err
	}
	purged := 0
	for _, id := range req.IDs {
		if err := s.removeImage(r.Context(), id, false); err != nil {
			return err
		}
		purged++
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "images_purged", "trash", "count="+strconv.Itoa(purged))
	return respond(w, 200, map[string]any{"purged": purged})
}

func (s *Server) emptyTrash(w http.ResponseWriter, r *http.Request) error {
	var req struct{}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	purged := 0
	for {
		args := []any{}
		query := "SELECT id FROM images WHERE state='ready' AND deleted_at IS NOT NULL" + s.appendOwnerFilter(r, "", &args) + " ORDER BY deleted_at ASC, id LIMIT 100"
		rows, err := s.db.Query(r.Context(), query, args...)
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
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "trash_emptied", "trash", "count="+strconv.Itoa(purged))
	return respond(w, 200, map[string]any{"purged": purged})
}

func (s *Server) trashRetentionDays(ctx context.Context) int {
	return s.loadSettings(ctx).TrashRetentionDays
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
		if err := s.setSetting(r.Context(), "trash_retention_days", strconv.Itoa(days)); err != nil {
			return err
		}
	}
	days := s.trashRetentionDays(r.Context())
	var count int
	args := []any{}
	query := "SELECT COUNT(*) FROM images WHERE state='ready' AND deleted_at IS NOT NULL" + s.appendOwnerFilter(r, "", &args)
	if err := s.db.QueryRow(r.Context(), query, args...).Scan(&count); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"retention_days": days, "count": count})
}

func (s *Server) serveTrashPreview(w http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "图片不存在")
	}
	if err := s.requireOwnedImage(r, id); err != nil {
		return err
	}
	var entry cachedImage
	err := s.db.QueryRow(r.Context(), "SELECT storage_id,object_key,mime,extension,size,width,height,sha256,created_at FROM images WHERE id=$1 AND state='ready' AND deleted_at IS NOT NULL", id).Scan(&entry.storageID, &entry.key, &entry.mime, &entry.extension, &entry.size, &entry.width, &entry.height, &entry.sha256, &entry.created)
	if errors.Is(err, pgx.ErrNoRows) || ext != "."+entry.extension {
		return problem(404, "image_not_found", "图片不存在")
	}
	if err != nil {
		return err
	}
	full := r.URL.Query().Get("full") == "1"
	if !full && int64(entry.width)*int64(entry.height) <= maxThumbnailPixels {
		cachePath := s.trashThumbnailPath(id)
		if _, statErr := os.Stat(cachePath); errors.Is(statErr, os.ErrNotExist) {
			select {
			case s.thumbnailSlots <- struct{}{}:
				defer func() { <-s.thumbnailSlots }()
			case <-r.Context().Done():
				return r.Context().Err()
			}
			if _, statErr = os.Stat(cachePath); errors.Is(statErr, os.ErrNotExist) {
				if err := s.createThumbnail(r.Context(), entry, cachePath); err != nil {
					slog.Warn("trash thumbnail generation failed", "image_id", id, "error", err)
					full = true
				}
			}
		}
		if !full {
			etag := `"` + entry.sha256 + `-trash-thumb"`
			w.Header().Set("ETag", etag)
			w.Header().Set("Cache-Control", "private, max-age=300")
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
			http.ServeFile(w, r, cachePath)
			return nil
		}
	}
	_, b, err := s.storageAndBackend(r.Context(), entry.storageID)
	if err != nil {
		return err
	}
	obj, err := b.Open(r.Context(), entry.key)
	if err != nil {
		slog.Error("trash preview read failed", "image_id", id, "error", err)
		return problem(502, "image_unavailable", "存储暂时无法读取该图片")
	}
	defer obj.Close()
	w.Header().Set("Content-Type", entry.mime)
	w.Header().Set("Cache-Control", "private, max-age=300")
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
	var storageID, key, liveKey, state string
	err = tx.QueryRow(ctx, "SELECT storage_id,object_key,live_video_key,state FROM images WHERE id=$1 FOR UPDATE", id).Scan(&storageID, &key, &liveKey, &state)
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
		return problem(409, "image_busy", "该图片仍在上传中，请稍后再试。")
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
		return problem(502, "delete_failed", "从存储中删除文件失败，请重试。")
	}
	if liveKey != "" {
		if err = b.Delete(ctx, liveKey); err != nil {
			slog.Error("live video deletion failed", "image_id", id, "error", err)
			return problem(502, "delete_failed", "从存储中删除实况视频失败，请重试。")
		}
	}
	if _, err = tx.Exec(ctx, "DELETE FROM images WHERE id=$1", id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.forgetImage(id)
	_ = os.Remove(s.thumbnailPath(id))
	_ = os.Remove(s.trashThumbnailPath(id))
	s.removeLiveCache(id)
	return nil
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) error {
	if err := s.checkHotlink(r); err != nil {
		return err
	}
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "图片不存在")
	}
	entry, ok := s.cachedImage(id)
	if !ok {
		var err error
		entry, err = s.loadImage(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(404, "image_not_found", "图片不存在")
		}
		if err != nil {
			return err
		}
		s.cacheImage(id, entry)
	}
	if ext != "."+entry.extension {
		return problem(404, "image_not_found", "图片不存在")
	}
	_, b, err := s.storageAndBackend(r.Context(), entry.storageID)
	if err != nil {
		return err
	}
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	s.recordImageView(id, r, false)
	if link := b.PublicURL(entry.key); link != "" {
		w.Header().Set("Cache-Control", "no-cache")
		http.Redirect(w, r, link, http.StatusTemporaryRedirect)
		return nil
	}
	etag := `"` + entry.sha256 + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", s.publicMediaCacheHeader(r.Context()))
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(304)
		return nil
	}
	obj, err := b.Open(r.Context(), entry.key)
	if err != nil {
		slog.Error("object read failed", "image_id", id, "error", err)
		return problem(502, "image_unavailable", "存储暂时无法读取该图片")
	}
	defer obj.Close()
	w.Header().Set("Content-Type", entry.mime)
	w.Header().Set("Content-Disposition", `inline; filename="`+id+ext+`"`)
	if rs, ok := obj.(io.ReadSeeker); ok {
		http.ServeContent(w, r, file, entry.created, rs)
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

func (s *Server) serveLiveVideo(w http.ResponseWriter, r *http.Request) error {
	if err := s.checkHotlink(r); err != nil {
		return err
	}
	file := r.PathValue("file")
	ext := strings.ToLower(path.Ext(file))
	id := strings.TrimSuffix(file, path.Ext(file))
	if uuid.Validate(id) != nil {
		return problem(404, "live_video_not_found", "实况视频不存在")
	}
	entry, ok := s.cachedImage(id)
	if !ok {
		var err error
		entry, err = s.loadImage(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(404, "live_video_not_found", "实况视频不存在")
		}
		if err != nil {
			return err
		}
		s.cacheImage(id, entry)
	}
	if entry.liveVideoKey == "" || ext != strings.ToLower(path.Ext(entry.liveVideoKey)) {
		return problem(404, "live_video_not_found", "实况视频不存在")
	}
	_, b, err := s.storageAndBackend(r.Context(), entry.storageID)
	if err != nil {
		return err
	}
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	s.recordImageView(id, r, true)
	if link := b.PublicURL(entry.liveVideoKey); link != "" {
		w.Header().Set("Cache-Control", "no-cache")
		http.Redirect(w, r, link, http.StatusTemporaryRedirect)
		return nil
	}
	etag := `"` + entry.sha256 + `-live"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", s.publicMediaCacheHeader(r.Context()))
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	mime := entry.liveVideoMime
	if mime == "" {
		mime = "video/quicktime"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", `inline; filename="`+id+ext+`"`)
	// If already cached locally (from a non-seekable remote backend like OSS/GitHub), serve directly with Range support.
	cachePath := s.liveCachePath(id, ext)
	if f, err := os.Open(cachePath); err == nil {
		defer f.Close()
		http.ServeContent(w, r, file, entry.created, f)
		return nil
	}
	obj, err := b.Open(r.Context(), entry.liveVideoKey)
	if err != nil {
		slog.Error("live video read failed", "image_id", id, "error", err)
		return problem(502, "live_video_unavailable", "存储暂时无法读取该实况视频")
	}
	defer obj.Close()
	if rs, ok := obj.(io.ReadSeeker); ok {
		http.ServeContent(w, r, file, entry.created, rs)
		return nil
	}
	// Spool non-seekable remote backend (OSS/GitHub/Gitee) to local cache so iOS Safari Range requests work.
	if err := s.cacheLiveVideoToDisk(obj, cachePath); err == nil {
		if f, openErr := os.Open(cachePath); openErr == nil {
			defer f.Close()
			http.ServeContent(w, r, file, entry.created, f)
			return nil
		}
	}
	if entry.liveVideoSize > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(entry.liveVideoSize, 10))
	}
	if r.Method == "HEAD" {
		return nil
	}
	if _, err = io.Copy(w, obj); err != nil {
		slog.Warn("live video response interrupted", "image_id", id, "error", err)
	}
	return nil
}

func (s *Server) cacheLiveVideoToDisk(src io.Reader, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".live-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, io.LimitReader(src, s.cfg.MaxUploadBytes+1)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

func (s *Server) serveThumbnail(w http.ResponseWriter, r *http.Request) error {
	if err := s.checkHotlink(r); err != nil {
		return err
	}
	file := r.PathValue("file")
	ext := path.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if uuid.Validate(id) != nil {
		return problem(404, "image_not_found", "图片不存在")
	}
	entry, ok := s.cachedImage(id)
	if !ok {
		var err error
		entry, err = s.loadImage(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(404, "image_not_found", "图片不存在")
		}
		if err != nil {
			return err
		}
		s.cacheImage(id, entry)
	}
	if ext != "."+entry.extension {
		return problem(404, "image_not_found", "图片不存在")
	}
	if int64(entry.width)*int64(entry.height) > maxThumbnailPixels {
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
	w.Header().Set("Cache-Control", s.publicMediaCacheHeader(r.Context()))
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
	source, _, err := decodeImage(object)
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
	source = nil // allow GC to reclaim full decoded frame before JPEG encoding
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

func (s *Server) pruneLiveCache() {
	dir := filepath.Join(s.cfg.UploadDir, ".thumbnails")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "live-") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func (s *Server) CleanupLoop(ctx context.Context) {
	cleanupTicker := time.NewTicker(10 * time.Minute)
	statsTicker := time.NewTicker(30 * time.Second)
	defer cleanupTicker.Stop()
	defer statsTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			s.flushStats(context.Background())
			return
		case <-statsTicker.C:
			s.flushStats(ctx)
		case <-cleanupTicker.C:
			s.cleanup(ctx)
		}
	}
}

func (s *Server) cleanup(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	now := time.Now().UTC()
	s.lastCleanupMu.Lock()
	s.lastCleanupAt = &now
	s.lastCleanupMu.Unlock()
	s.flushStats(ctx)
	s.pruneOldStats(ctx)
	s.pruneLiveCache()
	s.pruneOldAuditLogs(ctx)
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
