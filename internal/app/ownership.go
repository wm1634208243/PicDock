package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

type tokenOwnerKey struct{}

func (s *Server) bootstrapAdminUsername(ctx context.Context) (string, error) {
	var username string
	err := s.db.QueryRow(ctx, `
SELECT username FROM admins
WHERE role=$1
ORDER BY CASE WHEN username=$2 THEN 0 ELSE 1 END, username
LIMIT 1`, RoleAdmin, s.cfg.AdminUser).Scan(&username)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.cfg.AdminUser, nil
	}
	return username, err
}

func (s *Server) seesAllImages(r *http.Request) bool {
	return s.currentUser(r).Role == RoleAdmin
}

func (s *Server) uploadOwner(r *http.Request) string {
	if owner, ok := r.Context().Value(tokenOwnerKey{}).(string); ok && owner != "" {
		return owner
	}
	if username := s.sessionUsername(r); username != "" {
		return username
	}
	return s.cfg.AdminUser
}

func ownerSQL(alias string) string {
	if alias == "" {
		return "uploaded_by"
	}
	return alias + ".uploaded_by"
}

func (s *Server) appendOwnerFilter(r *http.Request, alias string, args *[]any) string {
	if s.seesAllImages(r) {
		return ""
	}
	*args = append(*args, s.sessionUsername(r))
	return " AND " + ownerSQL(alias) + "=$" + strconv.Itoa(len(*args))
}

func (s *Server) ownerAndSQL(r *http.Request, alias string, args *[]any) string {
	return s.appendOwnerFilter(r, alias, args)
}

func (s *Server) requireOwnedImage(r *http.Request, id string) error {
	if s.seesAllImages(r) {
		var exists bool
		if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM images WHERE id=$1)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return problem(404, "image_not_found", "图片不存在")
		}
		return nil
	}
	var owner string
	err := s.db.QueryRow(r.Context(), "SELECT COALESCE(uploaded_by,'') FROM images WHERE id=$1", id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) || owner != s.sessionUsername(r) {
		return problem(404, "image_not_found", "图片不存在")
	}
	return err
}

func (s *Server) requireOwnedIDs(r *http.Request, ids []string) error {
	for _, id := range ids {
		if err := s.requireOwnedImage(r, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) assignOrphanUploads(ctx context.Context) error {
	admin, err := s.bootstrapAdminUsername(ctx)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, "UPDATE images SET uploaded_by=$1 WHERE uploaded_by IS NULL OR uploaded_by=''", admin); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, "UPDATE upload_tokens SET created_by=$1 WHERE created_by IS NULL OR created_by=''", admin); err != nil {
		return err
	}
	return nil
}
