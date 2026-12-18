package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/wm1634208243/picDock/internal/storage"
)

type storageRecord struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Config     storage.Config `json:"config"`
	Default    bool           `json:"is_default"`
	CreatedAt  time.Time      `json:"created_at"`
	ImageCount int64          `json:"image_count"`
}

func (s *Server) storage(ctx context.Context, id string) (storageRecord, error) {
	var v storageRecord
	var data []byte
	err := s.db.QueryRow(ctx, "SELECT id,name,kind,config,is_default,created_at FROM storages WHERE id=$1", id).Scan(&v.ID, &v.Name, &v.Kind, &data, &v.Default, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, problem(404, "storage_not_found", "Storage not found")
	}
	if err == nil {
		v.Config, err = s.decrypt(data)
	}
	return v, err
}

func (s *Server) backend(v storageRecord) (*storage.Backend, error) {
	return storage.New(v.Kind, filepath.Join(s.cfg.UploadDir, v.ID), v.Config)
}

func (s *Server) listStorages(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), `SELECT s.id,s.name,s.kind,s.config,s.is_default,s.created_at,(SELECT COUNT(*) FROM images i WHERE i.storage_id=s.id) FROM storages s ORDER BY s.created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []storageRecord{}
	for rows.Next() {
		var v storageRecord
		var data []byte
		if err := rows.Scan(&v.ID, &v.Name, &v.Kind, &data, &v.Default, &v.CreatedAt, &v.ImageCount); err != nil {
			return err
		}
		if v.Config, err = s.decrypt(data); err != nil {
			return err
		}
		v.Config.AccessKey = ""
		v.Config.SecretKey = ""
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func (s *Server) createStorage(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name   string         `json:"name"`
		Kind   string         `json:"kind"`
		Config storage.Config `json:"config"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !validName(req.Name) {
		return problem(400, "invalid_name", "Storage name must contain 1–120 bytes")
	}
	req.Config.Prefix = strings.Trim(req.Config.Prefix, "/")
	req.Config.PublicURL = strings.TrimRight(req.Config.PublicURL, "/")
	if err := storage.Validate(req.Kind, req.Config); err != nil {
		return problem(400, "invalid_storage", err.Error())
	}
	data, err := s.encrypt(req.Config)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	_, err = s.db.Exec(r.Context(), "INSERT INTO storages(id,name,kind,config) VALUES ($1,$2,$3,$4)", id, strings.TrimSpace(req.Name), req.Kind, data)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return problem(409, "duplicate_storage", "A storage with this name already exists")
	}
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]string{"id": id})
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
		return problem(404, "storage_not_found", "Storage not found")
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
	tag, err := s.db.Exec(r.Context(), "DELETE FROM storages WHERE id=$1 AND NOT is_default", req.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return problem(409, "storage_in_use", "Delete this storage's images before removing it")
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return problem(409, "default_storage", "Select another default storage before removing this one")
	}
	return respond(w, 200, map[string]bool{"deleted": true})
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
	v, err := s.storage(r.Context(), req.ID)
	if err != nil {
		return err
	}
	b, err := s.backend(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	key := ".picdock-check/" + uuid.NewString()
	data := []byte("picDock storage check")
	if err = b.Put(ctx, key, bytes.NewReader(data), int64(len(data)), "text/plain"); err != nil {
		return problem(502, "storage_write_failed", "Storage write failed. Check endpoint, bucket and credentials.")
	}
	cleanup := func() error {
		c, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		return b.Delete(c, key)
	}
	obj, err := b.Open(ctx, key)
	if err != nil {
		_ = cleanup()
		return problem(502, "storage_read_failed", "Storage read failed")
	}
	content, readErr := io.ReadAll(io.LimitReader(obj, 1024))
	closeErr := obj.Close()
	deleteErr := cleanup()
	if errors.Join(readErr, closeErr, deleteErr) != nil || !bytes.Equal(content, data) {
		return problem(502, "storage_check_failed", "Storage read/delete check failed")
	}
	return respond(w, 200, map[string]bool{"healthy": true})
}
