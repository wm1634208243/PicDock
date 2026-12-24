package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const (
	PermImages   = "images"
	PermUpload   = "upload"
	PermStorage  = "storage"
	PermTokens   = "tokens"
	PermUsers    = "users"
	PermSettings = "settings"
	RoleAdmin    = "admin"
	RoleUser     = "user"
)

var allPermissions = []string{PermImages, PermUpload, PermStorage, PermTokens, PermUsers, PermSettings}

type sessionUser struct {
	Username    string
	Role        string
	Enabled     bool
	Permissions []string
}

type sessionUserKey struct{}

type userView struct {
	Username    string   `json:"username"`
	Role        string   `json:"role"`
	Enabled     bool     `json:"enabled"`
	Permissions []string `json:"permissions"`
	TOTPEnabled bool     `json:"totp_enabled"`
	AvatarURL   string   `json:"avatar_url"`
}

func permissionSet(role string, stored []string) []string {
	if role == RoleAdmin {
		out := make([]string, len(allPermissions))
		copy(out, allPermissions)
		return out
	}
	seen := map[string]bool{}
	out := []string{}
	for _, p := range stored {
		if validPermission(p) && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func validPermission(p string) bool {
	for _, known := range allPermissions {
		if p == known {
			return true
		}
	}
	return false
}

func normalizePermissions(in []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range in {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if !validPermission(p) {
			return nil, problem(400, "invalid_permission", "权限标识无效")
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

func validUsername(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func (u sessionUser) has(perm string) bool {
	if u.Role == RoleAdmin {
		return true
	}
	for _, p := range u.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

func (u sessionUser) hasAny(perms ...string) bool {
	for _, perm := range perms {
		if u.has(perm) {
			return true
		}
	}
	return false
}

func (s *Server) currentUser(r *http.Request) sessionUser {
	if u, ok := r.Context().Value(sessionUserKey{}).(sessionUser); ok && u.Username != "" {
		return u
	}
	return sessionUser{Username: s.sessionUsername(r), Role: RoleAdmin, Enabled: true, Permissions: permissionSet(RoleAdmin, nil)}
}

func (s *Server) require(perm string, h handler) handler {
	return s.admin(func(w http.ResponseWriter, r *http.Request) error {
		if !s.currentUser(r).has(perm) {
			return problem(403, "forbidden", "没有执行此操作的权限")
		}
		return h(w, r)
	})
}

func (s *Server) requireAny(h handler, perms ...string) handler {
	return s.admin(func(w http.ResponseWriter, r *http.Request) error {
		if !s.currentUser(r).hasAny(perms...) {
			return problem(403, "forbidden", "没有执行此操作的权限")
		}
		return h(w, r)
	})
}

func (s *Server) countEnabledAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, "SELECT COUNT(*) FROM admins WHERE role=$1 AND enabled=TRUE", RoleAdmin).Scan(&n)
	return n, err
}

func (s *Server) loadUser(ctx context.Context, username string) (userView, error) {
	var u userView
	err := s.db.QueryRow(ctx, "SELECT username, role, enabled, permissions, totp_enabled, avatar_url FROM admins WHERE username=$1", username).
		Scan(&u.Username, &u.Role, &u.Enabled, &u.Permissions, &u.TOTPEnabled, &u.AvatarURL)
	if err != nil {
		return u, err
	}
	u.Permissions = permissionSet(u.Role, u.Permissions)
	return u, nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), "SELECT username, role, enabled, permissions, totp_enabled, avatar_url FROM admins ORDER BY username")
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []userView{}
	for rows.Next() {
		var u userView
		if err := rows.Scan(&u.Username, &u.Role, &u.Enabled, &u.Permissions, &u.TOTPEnabled, &u.AvatarURL); err != nil {
			return err
		}
		u.Permissions = permissionSet(u.Role, u.Permissions)
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Username    string   `json:"username"`
		Password    string   `json:"password"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := strings.TrimSpace(req.Username)
	if !validUsername(username) {
		return problem(400, "invalid_username", "用户名需为 1–64 位字母、数字、点、下划线或短横线")
	}
	if len(req.Password) < 12 || len(req.Password) > 72 {
		return problem(400, "invalid_password", "密码长度需为 12–72 字节（中文字符占 3 字节）")
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = RoleUser
	}
	if role != RoleAdmin && role != RoleUser {
		return problem(400, "invalid_role", "角色仅支持 admin 或 user")
	}
	perms, err := normalizePermissions(req.Permissions)
	if err != nil {
		return err
	}
	if role == RoleAdmin {
		perms = permissionSet(RoleAdmin, nil)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(r.Context(), "INSERT INTO admins(username,password_hash,role,enabled,permissions) VALUES ($1,$2,$3,TRUE,$4)", username, string(hash), role, perms)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return problem(409, "username_taken", "该用户名已存在")
		}
		return err
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "user_created", username, role)
	created, err := s.loadUser(r.Context(), username)
	if err != nil {
		return err
	}
	return respond(w, 201, created)
}

func (s *Server) setUserEnabled(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Username string `json:"username"`
		Enabled  bool   `json:"enabled"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := strings.TrimSpace(req.Username)
	target, err := s.loadUser(r.Context(), username)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(404, "user_not_found", "用户不存在")
	}
	if err != nil {
		return err
	}
	if !req.Enabled && target.Role == RoleAdmin && target.Enabled {
		n, err := s.countEnabledAdmins(r.Context())
		if err != nil {
			return err
		}
		if n <= 1 {
			return problem(400, "last_admin", "不能停用最后一位管理员")
		}
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE admins SET enabled=$1 WHERE username=$2", req.Enabled, username); err != nil {
		return err
	}
	if !req.Enabled {
		if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE username=$1", username); err != nil {
			return err
		}
	}
	action := "user_enabled"
	if !req.Enabled {
		action = "user_disabled"
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), action, username, "")
	updated, err := s.loadUser(r.Context(), username)
	if err != nil {
		return err
	}
	return respond(w, 200, updated)
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := strings.TrimSpace(req.Username)
	if _, err := s.loadUser(r.Context(), username); errors.Is(err, pgx.ErrNoRows) {
		return problem(404, "user_not_found", "用户不存在")
	} else if err != nil {
		return err
	}
	if len(req.Password) < 12 || len(req.Password) > 72 {
		return problem(400, "invalid_password", "密码长度需为 12–72 字节（中文字符占 3 字节）")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "UPDATE admins SET password_hash=$1 WHERE username=$2", string(hash), username); err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM sessions WHERE username=$1", username); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "user_password_reset", username, "")
	return respond(w, 200, map[string]bool{"reset": true})
}

func (s *Server) setUserPermissions(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Username    string   `json:"username"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := strings.TrimSpace(req.Username)
	target, err := s.loadUser(r.Context(), username)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(404, "user_not_found", "用户不存在")
	}
	if err != nil {
		return err
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = target.Role
	}
	if role != RoleAdmin && role != RoleUser {
		return problem(400, "invalid_role", "角色仅支持 admin 或 user")
	}
	perms, err := normalizePermissions(req.Permissions)
	if err != nil {
		return err
	}
	if role == RoleAdmin {
		perms = permissionSet(RoleAdmin, nil)
	}
	if target.Role == RoleAdmin && target.Enabled && role != RoleAdmin {
		n, err := s.countEnabledAdmins(r.Context())
		if err != nil {
			return err
		}
		if n <= 1 {
			return problem(400, "last_admin", "不能取消最后一位管理员的管理员角色")
		}
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE admins SET role=$1, permissions=$2 WHERE username=$3", role, perms, username); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "user_permissions_updated", username, role)
	updated, err := s.loadUser(r.Context(), username)
	if err != nil {
		return err
	}
	return respond(w, 200, updated)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Username string `json:"username"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := strings.TrimSpace(req.Username)
	target, err := s.loadUser(r.Context(), username)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(404, "user_not_found", "用户不存在")
	}
	if err != nil {
		return err
	}
	if target.Role == RoleAdmin && target.Enabled {
		n, err := s.countEnabledAdmins(r.Context())
		if err != nil {
			return err
		}
		if n <= 1 {
			return problem(400, "last_admin", "不能删除最后一位管理员")
		}
	}
	adminName, err := s.bootstrapAdminUsername(r.Context())
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "UPDATE images SET uploaded_by=$1 WHERE uploaded_by=$2", adminName, username); err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "UPDATE upload_tokens SET created_by=$1 WHERE created_by=$2", adminName, username); err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM sessions WHERE username=$1", username); err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM admins WHERE username=$1", username); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "user_deleted", username, "")
	return respond(w, 200, map[string]bool{"deleted": true})
}
