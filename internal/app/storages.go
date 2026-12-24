package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/wm1634208243/PicDock/internal/storage"
)

type storageRecord struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	Kind                string         `json:"kind"`
	Config              storage.Config `json:"config"`
	Priority            int            `json:"priority"`
	Default             bool           `json:"is_default"`
	CreatedAt           time.Time      `json:"created_at"`
	ImageCount          int64          `json:"image_count"`
	TrashCount          int64          `json:"trash_count"`
	PendingCount        int64          `json:"pending_count"`
	TotalBytes          int64          `json:"total_bytes"`
	TrashBytes          int64          `json:"trash_bytes"`
	QuotaStoredBytes    int64          `json:"quota_stored_bytes"`
	QuotaMonthlyObjects int64          `json:"quota_monthly_objects"`
	HasSecret           bool           `json:"has_secret"`
}

func (s *Server) storage(ctx context.Context, id string) (storageRecord, error) {
	var v storageRecord
	var data []byte
	err := s.db.QueryRow(ctx, "SELECT id,name,kind,config,priority,is_default,created_at FROM storages WHERE id=$1", id).Scan(&v.ID, &v.Name, &v.Kind, &data, &v.Priority, &v.Default, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, problem(404, "storage_not_found", "存储空间不存在")
	}
	if err == nil {
		v.Config, err = s.decrypt(data)
	}
	return v, err
}

func (s *Server) fallbackStorageIDs(ctx context.Context, excludeID string) ([]string, error) {
	rows, err := s.db.Query(ctx, `
SELECT id FROM storages
WHERE id <> $1
ORDER BY priority ASC, is_default DESC, created_at ASC`, excludeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Server) backend(v storageRecord) (*storage.Backend, error) {
	return storage.New(v.Kind, filepath.Join(s.cfg.UploadDir, v.ID), v.Config)
}

func (s *Server) listStorages(w http.ResponseWriter, r *http.Request) error {
	args := []any{}
	ownerJoin := ""
	if !s.seesAllImages(r) {
		args = append(args, s.sessionUsername(r))
		ownerJoin = " AND i.uploaded_by=$1"
	}
	rows, err := s.db.Query(r.Context(), `
SELECT s.id, s.name, s.kind, s.config, s.priority, s.is_default, s.created_at,
       COUNT(i.id) FILTER (WHERE i.state='ready' AND i.deleted_at IS NULL),
       COUNT(i.id) FILTER (WHERE i.state='ready' AND i.deleted_at IS NOT NULL),
       COUNT(i.id) FILTER (WHERE i.state IN ('pending','deleting')),
       COALESCE(SUM(i.size) FILTER (WHERE i.state='ready' AND i.deleted_at IS NULL), 0),
       COALESCE(SUM(i.size) FILTER (WHERE i.state='ready' AND i.deleted_at IS NOT NULL), 0)
FROM storages s
LEFT JOIN images i ON i.storage_id = s.id`+ownerJoin+`
GROUP BY s.id
ORDER BY s.is_default DESC, s.priority ASC, s.created_at ASC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []storageRecord{}
	for rows.Next() {
		var v storageRecord
		var data []byte
		if err := rows.Scan(&v.ID, &v.Name, &v.Kind, &data, &v.Priority, &v.Default, &v.CreatedAt, &v.ImageCount, &v.TrashCount, &v.PendingCount, &v.TotalBytes, &v.TrashBytes); err != nil {
			return err
		}
		if v.Config, err = s.decrypt(data); err != nil {
			return err
		}
		if v.Config.QuotaEnabled {
			usage, err := s.storageUsage(r.Context(), v.ID, monthStartUTC(time.Now()))
			if err != nil {
				return err
			}
			v.QuotaStoredBytes = usage.StoredBytes
			v.QuotaMonthlyObjects = usage.MonthlyObjects
		}
		v.HasSecret = v.Config.SecretKey != "" || v.Config.AccessKey != ""
		v.Config.AccessKey = ""
		v.Config.SecretKey = ""
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func normalizeStoragePriority(p *int, fallback int) (int, error) {
	if p == nil {
		return fallback, nil
	}
	if *p < 0 || *p > 9999 {
		return 0, problem(400, "invalid_priority", "存储优先级需为 0–9999 的整数（数字越小越优先）")
	}
	return *p, nil
}

func (s *Server) createStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name     string         `json:"name"`
		Kind     string         `json:"kind"`
		Priority *int           `json:"priority"`
		Config   storage.Config `json:"config"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !validName(req.Name) {
		return problem(400, "invalid_name", "存储名称长度需为 1–120 字节")
	}
	priority, err := normalizeStoragePriority(req.Priority, 1)
	if err != nil {
		return err
	}
	req.Config.Prefix = strings.Trim(req.Config.Prefix, "/")
	req.Config.PublicURL = strings.TrimRight(req.Config.PublicURL, "/")
	if err := storage.Validate(req.Kind, req.Config); err != nil {
		return problem(400, "invalid_storage", translateStorageError(err))
	}
	data, err := s.encrypt(req.Config)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	_, err = s.db.Exec(r.Context(), "INSERT INTO storages(id,name,kind,config,priority) VALUES ($1,$2,$3,$4,$5)", id, strings.TrimSpace(req.Name), req.Kind, data, priority)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return problem(409, "duplicate_storage", "已存在同名存储空间")
	}
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]string{"id": id})
}

func (s *Server) updateStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID       string         `json:"id"`
		Name     string         `json:"name"`
		Priority *int           `json:"priority"`
		Config   storage.Config `json:"config"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	if !validName(req.Name) {
		return problem(400, "invalid_name", "存储名称长度需为 1–120 字节")
	}
	existing, err := s.storage(r.Context(), req.ID)
	if err != nil {
		return err
	}
	priority, err := normalizeStoragePriority(req.Priority, existing.Priority)
	if err != nil {
		return err
	}
	merged := req.Config
	merged.Prefix = strings.Trim(merged.Prefix, "/")
	merged.PublicURL = strings.TrimRight(merged.PublicURL, "/")
	if existing.Kind != "local" {
		// Preserve existing credentials when the edit form leaves secret inputs blank.
		if merged.AccessKey == "" {
			merged.AccessKey = existing.Config.AccessKey
		}
		if merged.SecretKey == "" {
			merged.SecretKey = existing.Config.SecretKey
		}
		if merged.Bucket != existing.Config.Bucket || merged.Prefix != existing.Config.Prefix {
			var total int64
			if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images WHERE storage_id=$1", req.ID).Scan(&total); err != nil {
				return err
			}
			if total > 0 {
				return problem(409, "storage_has_images", "该存储下已有图片记录，不能修改 Bucket 或路径前缀，请先迁移或清空图片。")
			}
		}
	}
	if err := storage.Validate(existing.Kind, merged); err != nil {
		return problem(400, "invalid_storage", translateStorageError(err))
	}
	data, err := s.encrypt(merged)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(r.Context(), "UPDATE storages SET name=$1, config=$2, priority=$3 WHERE id=$4", strings.TrimSpace(req.Name), data, priority, req.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return problem(409, "duplicate_storage", "已存在同名存储空间")
	}
	if err != nil {
		return err
	}
	s.forgetStorage(req.ID)
	return respond(w, 200, map[string]bool{"updated": true})
}

func (s *Server) updateStoragePriority(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID       string `json:"id"`
		Priority *int   `json:"priority"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	if req.Priority == nil {
		return problem(400, "invalid_priority", "请输入 0–9999 之间的整数优先级")
	}
	priority, err := normalizeStoragePriority(req.Priority, 1)
	if err != nil {
		return err
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE storages SET priority=$1 WHERE id=$2", priority, req.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return problem(404, "storage_not_found", "存储空间不存在")
	}
	return respond(w, 200, map[string]any{"updated": true, "priority": priority})
}

func (s *Server) defaultStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(762019833)"); err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "UPDATE storages SET is_default=FALSE WHERE is_default"); err != nil {
		return err
	}
	tag, err := tx.Exec(r.Context(), "UPDATE storages SET is_default=TRUE WHERE id=$1", req.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return problem(404, "storage_not_found", "存储空间不存在")
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"updated": true})
}

func (s *Server) deleteStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	var isDefault bool
	err := s.db.QueryRow(r.Context(), "SELECT is_default FROM storages WHERE id=$1", req.ID).Scan(&isDefault)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(404, "storage_not_found", "存储空间不存在")
	}
	if err != nil {
		return err
	}
	if isDefault {
		return problem(409, "default_storage", "请先将其他存储设为默认，再移除此存储。")
	}
	var active, trashed, pending int64
	if err := s.db.QueryRow(r.Context(), `
SELECT COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NULL),
       COUNT(*) FILTER (WHERE state='ready' AND deleted_at IS NOT NULL),
       COUNT(*) FILTER (WHERE state IN ('pending','deleting'))
FROM images WHERE storage_id=$1`, req.ID).Scan(&active, &trashed, &pending); err != nil {
		return err
	}
	if active+trashed+pending > 0 {
		parts := []string{}
		if active > 0 {
			parts = append(parts, fmt.Sprintf("图库 %d 张", active))
		}
		if trashed > 0 {
			parts = append(parts, fmt.Sprintf("回收站 %d 张", trashed))
		}
		if pending > 0 {
			parts = append(parts, fmt.Sprintf("处理中 %d 张", pending))
		}
		return problem(409, "storage_in_use", "该存储仍有图片记录（"+strings.Join(parts, "、")+"），请先迁移或彻底删除后再移除。")
	}
	if _, err = s.db.Exec(r.Context(), "DELETE FROM storages WHERE id=$1 AND NOT is_default", req.ID); err != nil {
		return err
	}
	s.forgetStorage(req.ID)
	return respond(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) probeBackend(ctx context.Context, b *storage.Backend) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	key := ".picdock-check/" + uuid.NewString()
	data := []byte("PicDock storage check")
	if err := b.Put(ctx, key, bytes.NewReader(data), int64(len(data)), "text/plain"); err != nil {
		return problem(502, "storage_write_failed", "写入测试失败，请检查 Endpoint、Bucket/仓库、分支与访问凭证。")
	}
	cleanup := func() error {
		c, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		return b.Delete(c, key)
	}
	obj, err := b.Open(ctx, key)
	if err != nil {
		_ = cleanup()
		return problem(502, "storage_read_failed", "读取测试失败，请检查读取权限。")
	}
	content, readErr := io.ReadAll(io.LimitReader(obj, 1024))
	closeErr := obj.Close()
	deleteErr := cleanup()
	if errors.Join(readErr, closeErr, deleteErr) != nil || !bytes.Equal(content, data) {
		return problem(502, "storage_check_failed", "读取或删除测试失败，请检查存储权限。")
	}
	return nil
}

func (s *Server) testStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	_, b, err := s.storageAndBackend(r.Context(), req.ID)
	if err != nil {
		return err
	}
	if err := s.probeBackend(r.Context(), b); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"healthy": true})
}

func (s *Server) testStorageConfig(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID     string         `json:"id"`
		Kind   string         `json:"kind"`
		Config storage.Config `json:"config"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	cfg := req.Config
	cfg.Prefix = strings.Trim(cfg.Prefix, "/")
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	kind := req.Kind
	root := filepath.Join(s.cfg.UploadDir, ".picdock-probe")
	if req.ID != "" {
		if err := parseID(req.ID); err != nil {
			return err
		}
		existing, err := s.storage(r.Context(), req.ID)
		if err != nil {
			return err
		}
		kind = existing.Kind
		root = filepath.Join(s.cfg.UploadDir, existing.ID)
		if cfg.AccessKey == "" {
			cfg.AccessKey = existing.Config.AccessKey
		}
		if cfg.SecretKey == "" {
			cfg.SecretKey = existing.Config.SecretKey
		}
	}
	if err := storage.Validate(kind, cfg); err != nil {
		return problem(400, "invalid_storage", translateStorageError(err))
	}
	b, err := storage.New(kind, root, cfg)
	if err != nil {
		return problem(400, "invalid_storage", translateStorageError(err))
	}
	if err := s.probeBackend(r.Context(), b); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"healthy": true})
}

func (s *Server) compactStorageHistory(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	rec, b, err := s.storageAndBackend(r.Context(), req.ID)
	if err != nil {
		return err
	}
	if rec.Kind != "github" {
		return problem(400, "compact_unsupported", "仅 GitHub 仓库存储支持在线压缩历史。")
	}
	var busy int64
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images WHERE storage_id=$1 AND state IN ('pending','deleting')", req.ID).Scan(&busy); err != nil {
		return err
	}
	if busy > 0 {
		return problem(409, "storage_busy", "该存储正在上传或删除图片，请稍后再压缩历史。")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res, err := b.CompactGitHistory(ctx)
	if err != nil {
		slog.Warn("github history compaction failed", "storage_id", req.ID, "error", err)
		return problem(502, "compact_failed", "压缩 GitHub 历史失败（请确认令牌具备 Contents 写权限且分支未开启禁止强推保护）："+err.Error())
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "storage_history_compacted", rec.Name, fmt.Sprintf("branch=%s already_compact=%t sha=%s", res.Branch, res.AlreadyCompact, res.NewSHA))
	return respond(w, 200, res)
}

func (s *Server) migrateStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		SourceID string `json:"source_id"`
		TargetID string `json:"target_id"`
		Limit    int    `json:"limit"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.SourceID); err != nil {
		return err
	}
	if err := parseID(req.TargetID); err != nil {
		return err
	}
	if req.SourceID == req.TargetID {
		return problem(400, "same_storage", "源存储和目标存储不能相同")
	}
	if req.Limit < 1 || req.Limit > 50 {
		req.Limit = 20
	}
	_, srcBackend, err := s.storageAndBackend(r.Context(), req.SourceID)
	if err != nil {
		return err
	}
	dstRecord, dstBackend, err := s.storageAndBackend(r.Context(), req.TargetID)
	if err != nil {
		return err
	}
	rows, err := s.db.Query(r.Context(), "SELECT id FROM images WHERE storage_id=$1 AND state='ready' ORDER BY created_at ASC, id LIMIT $2", req.SourceID, req.Limit)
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
	migrated, failed, firstErr := s.migrateImageBatch(r.Context(), ids, req.SourceID, req.TargetID, srcBackend, dstBackend, dstRecord.Config)
	var remaining int64
	if err := s.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM images WHERE storage_id=$1 AND state='ready'", req.SourceID).Scan(&remaining); err != nil {
		return err
	}
	if failed > 0 && migrated == 0 {
		return firstErr
	}
	return respond(w, 200, map[string]any{"migrated": migrated, "remaining": remaining, "failed": failed})
}

// Migrate downloads are I/O bound, so concurrency follows CPU count with a
// floor and ceiling: concurrency = min(16, max(2, runtime.NumCPU())).
const (
	minMigrateConcurrency = 2
	maxMigrateConcurrency = 16
)

func migrateConcurrency() int {
	n := runtime.NumCPU()
	if n < minMigrateConcurrency {
		return minMigrateConcurrency
	}
	if n > maxMigrateConcurrency {
		return maxMigrateConcurrency
	}
	return n
}

func migratePoolSize() int32 {
	// Each in-flight image can hold a row-lock connection and briefly need a
	// second connection for quota reservation.
	n := int32(maxMigrateConcurrency*2 + 8)
	if n < 16 {
		return 16
	}
	return n
}

// migrateImageHook is set by tests to observe in-flight migrate work.
var migrateImageHook func()

func (s *Server) migrateImageBatch(ctx context.Context, ids []string, srcID, dstID string, src, dst *storage.Backend, dstConfig storage.Config) (migrated, failed int, firstErr error) {
	if dst.Kind() == "github" || dst.Kind() == "gitee" {
		return s.migrateGitImageBatch(ctx, ids, srcID, dstID, src, dst, dstConfig)
	}
	var stop atomic.Bool
	return forEachBounded(ctx, ids, migrateConcurrency(), func(id string) error {
		if stop.Load() {
			return problem(413, "storage_quota_exceeded", "已达到目标存储额度保护上限，迁移已停止。")
		}
		if migrateImageHook != nil {
			migrateImageHook()
		}
		if err := s.migrateOneImage(ctx, id, srcID, dstID, src, dst, dstConfig); err != nil {
			slog.Error("image migration failed", "image_id", id, "from", srcID, "to", dstID, "error", err)
			var api *apiError
			if errors.As(err, &api) && api.code == "storage_quota_exceeded" {
				stop.Store(true)
			}
			return err
		}
		return nil
	})
}

type gitMigrateItem struct {
	id      string
	key     string
	liveKey string
	objects []storage.BatchObject
	err     error
}

// migrateGitImageBatch downloads a migrate batch concurrently, then writes the
// destination GitHub/Gitee repository in as few commits as practical. Source
// objects stay in place until the destination commit and database switch succeed.
func (s *Server) migrateGitImageBatch(ctx context.Context, ids []string, srcID, dstID string, src, dst *storage.Backend, dstConfig storage.Config) (migrated, failed int, firstErr error) {
	items := make([]gitMigrateItem, len(ids))
	var stop atomic.Bool
	_, _, _ = forEachBounded(ctx, ids, migrateConcurrency(), func(id string) error {
		idx := indexOfID(ids, id)
		if stop.Load() {
			items[idx] = gitMigrateItem{id: id, err: problem(413, "storage_quota_exceeded", "已达到目标存储额度保护上限，迁移已停止。")}
			return items[idx].err
		}
		if migrateImageHook != nil {
			migrateImageHook()
		}
		item := s.loadGitMigrateItem(ctx, id, srcID, dstID, src, dstConfig)
		items[idx] = item
		if item.err != nil {
			slog.Error("image migration failed", "image_id", id, "from", srcID, "to", dstID, "error", item.err)
			var api *apiError
			if errors.As(item.err, &api) && api.code == "storage_quota_exceeded" {
				stop.Store(true)
			}
			return item.err
		}
		return nil
	})

	var objects []storage.BatchObject
	for _, item := range items {
		if item.err != nil {
			continue
		}
		objects = append(objects, item.objects...)
	}
	putFailed := dst.PutBatch(ctx, objects)

	for _, item := range items {
		if item.id == "" {
			continue
		}
		if item.err != nil {
			failed++
			if firstErr == nil {
				firstErr = item.err
			}
			continue
		}
		if err := gitMigratePutError(item, putFailed); err != nil {
			failed++
			if firstErr == nil {
				firstErr = problem(502, "migration_write_failed", "写入目标存储失败，该图片未迁移。")
			}
			slog.Error("image migration failed", "image_id", item.id, "from", srcID, "to", dstID, "error", err)
			continue
		}
		if err := s.finishMigratedImage(ctx, item.id, srcID, dstID, src, item.key, item.liveKey); err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			slog.Error("image migration failed", "image_id", item.id, "from", srcID, "to", dstID, "error", err)
			_ = dst.Delete(context.Background(), item.key)
			if item.liveKey != "" {
				_ = dst.Delete(context.Background(), item.liveKey)
			}
			continue
		}
		migrated++
	}
	return migrated, failed, firstErr
}

func indexOfID(ids []string, id string) int {
	for i, candidate := range ids {
		if candidate == id {
			return i
		}
	}
	return 0
}

func gitMigratePutError(item gitMigrateItem, failed map[string]error) error {
	for _, obj := range item.objects {
		if err := failed[obj.Key]; err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) loadGitMigrateItem(ctx context.Context, id, srcID, dstID string, src *storage.Backend, dstConfig storage.Config) gitMigrateItem {
	item := gitMigrateItem{id: id}
	var storageID, mime, liveMime string
	var size, liveSize int64
	err := s.db.QueryRow(ctx, "SELECT storage_id, object_key, mime, size, live_video_key, live_video_mime, live_video_size FROM images WHERE id=$1 AND state='ready'", id).Scan(&storageID, &item.key, &mime, &size, &item.liveKey, &liveMime, &liveSize)
	if errors.Is(err, pgx.ErrNoRows) || storageID != srcID {
		return item
	}
	if err != nil {
		item.err = err
		return item
	}
	incomingBytes := size + liveSize
	incomingObjects := int64(1)
	if item.liveKey != "" {
		incomingObjects = 2
	}
	reservation, err := s.db.Begin(ctx)
	if err != nil {
		item.err = err
		return item
	}
	defer reservation.Rollback(ctx)
	if err = s.enforceStorageQuotaTx(ctx, reservation, dstConfig, dstID, incomingBytes, incomingObjects); err != nil {
		if errors.Is(err, errQuotaExceeded) {
			item.err = problem(413, "storage_quota_exceeded", "已达到目标存储额度保护上限，迁移已停止。")
			return item
		}
		item.err = err
		return item
	}
	if err = reservation.Commit(ctx); err != nil {
		item.err = err
		return item
	}
	data, err := readStorageObject(ctx, src, item.key, size)
	if err != nil {
		item.err = problem(502, "migration_read_failed", "从源存储读取图片失败，该图片未迁移。")
		return item
	}
	item.objects = append(item.objects, storage.BatchObject{Key: item.key, Data: data, Size: int64(len(data))})
	if item.liveKey != "" {
		liveData, liveErr := readStorageObject(ctx, src, item.liveKey, liveSize)
		if liveErr != nil {
			item.err = problem(502, "migration_read_failed", "从源存储读取实况视频失败，该图片未迁移。")
			item.objects = nil
			return item
		}
		item.objects = append(item.objects, storage.BatchObject{Key: item.liveKey, Data: liveData, Size: int64(len(liveData))})
	}
	return item
}

func readStorageObject(ctx context.Context, b *storage.Backend, key string, size int64) ([]byte, error) {
	reader, err := b.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	limit := size
	if limit <= 0 {
		limit = 512 << 20
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if size > 0 && int64(len(data)) > size {
		return nil, errors.New("object larger than recorded size")
	}
	return data, nil
}

func (s *Server) finishMigratedImage(ctx context.Context, id, srcID, dstID string, src *storage.Backend, key, liveKey string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var storageID string
	err = tx.QueryRow(ctx, "SELECT storage_id FROM images WHERE id=$1 AND state='ready' FOR UPDATE", id).Scan(&storageID)
	if errors.Is(err, pgx.ErrNoRows) || storageID != srcID {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE images SET storage_id=$1 WHERE id=$2", dstID, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.forgetImage(id)
	if delErr := src.Delete(ctx, key); delErr != nil {
		slog.Warn("source cleanup after migration failed", "image_id", id, "storage_id", srcID, "error", delErr)
	}
	if liveKey != "" {
		if delErr := src.Delete(ctx, liveKey); delErr != nil {
			slog.Warn("source live video cleanup after migration failed", "image_id", id, "storage_id", srcID, "error", delErr)
		}
	}
	return nil
}

func forEachBounded(ctx context.Context, ids []string, limit int, fn func(string) error) (ok, failed int, firstErr error) {
	if limit < 1 {
		limit = 1
	}
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
			wg.Wait()
			return ok, failed, firstErr
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(id); err != nil {
				mu.Lock()
				failed++
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			mu.Lock()
			ok++
			mu.Unlock()
		}(id)
	}
	wg.Wait()
	return ok, failed, firstErr
}

func (s *Server) migrateOneImage(ctx context.Context, id, srcID, dstID string, src, dst *storage.Backend, dstConfig storage.Config) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var storageID, key, mime, liveKey, liveMime string
	var size, liveSize int64
	err = tx.QueryRow(ctx, "SELECT storage_id, object_key, mime, size, live_video_key, live_video_mime, live_video_size FROM images WHERE id=$1 AND state='ready' FOR UPDATE", id).Scan(&storageID, &key, &mime, &size, &liveKey, &liveMime, &liveSize)
	if errors.Is(err, pgx.ErrNoRows) || storageID != srcID {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	incomingBytes := size + liveSize
	incomingObjects := int64(1)
	if liveKey != "" {
		incomingObjects = 2
	}
	reservation, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer reservation.Rollback(ctx)
	if err = s.enforceStorageQuotaTx(ctx, reservation, dstConfig, dstID, incomingBytes, incomingObjects); err != nil {
		if errors.Is(err, errQuotaExceeded) {
			return problem(413, "storage_quota_exceeded", "已达到目标存储额度保护上限，迁移已停止。")
		}
		return err
	}
	if err = reservation.Commit(ctx); err != nil {
		return err
	}
	reader, err := src.Open(ctx, key)
	if err != nil {
		return problem(502, "migration_read_failed", "从源存储读取图片失败，该图片未迁移。")
	}
	putErr := dst.Put(ctx, key, reader, size, mime)
	closeErr := reader.Close()
	if errors.Join(putErr, closeErr) != nil {
		_ = dst.Delete(context.Background(), key)
		return problem(502, "migration_write_failed", "写入目标存储失败，该图片未迁移。")
	}
	if liveKey != "" {
		liveReader, openErr := src.Open(ctx, liveKey)
		if openErr != nil {
			_ = dst.Delete(context.Background(), key)
			return problem(502, "migration_read_failed", "从源存储读取实况视频失败，该图片未迁移。")
		}
		livePutErr := dst.Put(ctx, liveKey, liveReader, liveSize, liveMime)
		liveCloseErr := liveReader.Close()
		if errors.Join(livePutErr, liveCloseErr) != nil {
			_ = dst.Delete(context.Background(), key)
			_ = dst.Delete(context.Background(), liveKey)
			return problem(502, "migration_write_failed", "写入目标存储实况视频失败，该图片未迁移。")
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE images SET storage_id=$1 WHERE id=$2", dstID, id); err != nil {
		_ = dst.Delete(context.Background(), key)
		if liveKey != "" {
			_ = dst.Delete(context.Background(), liveKey)
		}
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.forgetImage(id)
	if delErr := src.Delete(ctx, key); delErr != nil {
		slog.Warn("source cleanup after migration failed", "image_id", id, "storage_id", srcID, "error", delErr)
	}
	if liveKey != "" {
		if delErr := src.Delete(ctx, liveKey); delErr != nil {
			slog.Warn("source live video cleanup after migration failed", "image_id", id, "storage_id", srcID, "error", delErr)
		}
	}
	return nil
}

func translateStorageError(err error) string {
	switch err.Error() {
	case "unsupported storage type":
		return "不支持的存储类型"
	case "invalid object prefix":
		return "路径前缀不合法"
	case "invalid public URL":
		return "公开访问域名格式不合法"
	case "bucket and credentials are required":
		return "Bucket 和访问凭证为必填项"
	case "invalid bucket name":
		return "Bucket 名称不合法"
	case "S3 region is required":
		return "S3 Region 为必填项"
	case "endpoint is required":
		return "Endpoint 为必填项"
	case "endpoint must be an HTTP(S) origin":
		return "Endpoint 必须是合法的 HTTP(S) 地址（不要带路径）"
	case "quota storage limit is required":
		return "额度保护的存储上限必须大于 0"
	case "invalid quota upload limit":
		return "额度保护的本月上传上限不能为负数"
	case "invalid quota limits":
		return "额度保护上限不能为负数"
	case "repository must be in owner/repo format":
		return "仓库地址格式必须为 owner/repo"
	case "invalid repository name":
		return "仓库名称不合法"
	case "access token is required":
		return "访问令牌（Token）为必填项"
	case "invalid branch name":
		return "分支名称不合法"
	default:
		return err.Error()
	}
}
