package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type albumView struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	IsPublic   bool      `json:"is_public"`
	ImageCount int64     `json:"image_count"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Server) listAlbums(w http.ResponseWriter, r *http.Request) error {
	args := []any{}
	ownerJoin := ""
	if !s.seesAllImages(r) {
		args = append(args, s.sessionUsername(r))
		ownerJoin = " AND i.uploaded_by=$1"
	}
	rows, err := s.db.Query(r.Context(), `
SELECT a.id, a.name, a.is_public, a.created_at,
       COUNT(i.id) FILTER (WHERE i.state='ready' AND i.deleted_at IS NULL)
FROM albums a
LEFT JOIN images i ON i.album_id = a.id`+ownerJoin+`
GROUP BY a.id
ORDER BY a.created_at ASC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []albumView{}
	for rows.Next() {
		var a albumView
		if err := rows.Scan(&a.ID, &a.Name, &a.IsPublic, &a.CreatedAt, &a.ImageCount); err != nil {
			return err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func (s *Server) createAlbum(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name     string `json:"name"`
		IsPublic bool   `json:"is_public"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	name := strings.TrimSpace(req.Name)
	if !validName(name) {
		return problem(400, "invalid_name", "相册名称长度需为 1–120 字节")
	}
	id := uuid.NewString()
	_, err := s.db.Exec(r.Context(), "INSERT INTO albums(id, name, is_public) VALUES ($1, $2, $3)", id, name, req.IsPublic)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return problem(409, "duplicate_album", "已存在同名相册")
	}
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]any{"id": id, "name": name, "is_public": req.IsPublic})
}

func (s *Server) setAlbumVisibility(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID       string `json:"id"`
		IsPublic bool   `json:"is_public"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE albums SET is_public=$1 WHERE id=$2", req.IsPublic, req.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return problem(404, "album_not_found", "相册不存在")
	}
	return respond(w, 200, map[string]any{"id": req.ID, "is_public": req.IsPublic})
}

func (s *Server) renameAlbum(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	name := strings.TrimSpace(req.Name)
	if !validName(name) {
		return problem(400, "invalid_name", "相册名称长度需为 1–120 字节")
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE albums SET name=$1 WHERE id=$2", name, req.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return problem(409, "duplicate_album", "已存在同名相册")
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return problem(404, "album_not_found", "相册不存在")
	}
	return respond(w, 200, map[string]bool{"updated": true})
}

func (s *Server) deleteAlbum(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	var exists bool
	if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM albums WHERE id=$1)", req.ID).Scan(&exists); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err := s.db.Exec(r.Context(), "DELETE FROM albums WHERE id=$1", req.ID); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"deleted": true})
}
