package app

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	if err := s.checkOrigin(r); err != nil {
		return err
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.allowLogin(ip) {
		return problem(429, "rate_limited", "Too many login attempts. Try again in 15 minutes.")
	}
	var hash string
	err := s.db.QueryRow(r.Context(), "SELECT password_hash FROM admins WHERE username=$1", req.Username).Scan(&hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if hash == "" {
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil || errors.Is(err, pgx.ErrNoRows) {
		return problem(401, "invalid_credentials", "Invalid username or password")
	}
	secret := randomSecret()
	if _, err := s.db.Exec(r.Context(), "INSERT INTO sessions(hash,username,expires_at) VALUES ($1,$2,$3)", tokenHash(secret), req.Username, time.Now().Add(24*time.Hour)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "picdock_session", Value: secret, Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
	return respond(w, 200, map[string]string{"username": req.Username})
}

func (s *Server) allowLogin(ip string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	now := time.Now()
	for key, v := range s.loginAttempts {
		if now.After(v.until) {
			delete(s.loginAttempts, key)
		}
	}
	a := s.loginAttempts[ip]
	if a.count >= 10 {
		return false
	}
	if a.count == 0 {
		a.until = now.Add(15 * time.Minute)
	}
	a.count++
	s.loginAttempts[ip] = a
	return true
}

func (s *Server) checkOrigin(r *http.Request) error {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return problem(403, "invalid_origin", "拒绝跨站请求。请直接通过 "+s.cfg.PublicURL+" 打开本站点后重试。")
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != s.cfg.PublicURL {
		return problem(403, "invalid_origin", "当前访问地址（"+origin+"）与 .env 中的 PUBLIC_URL（"+s.cfg.PublicURL+"）不一致，请修改 PUBLIC_URL 并重启服务。")
	}
	if ref := r.Referer(); ref != "" {
		u, err := url.Parse(ref)
		if err != nil || u.Scheme+"://"+u.Host != s.cfg.PublicURL {
			return problem(403, "invalid_origin", "请求来源与 .env 中的 PUBLIC_URL（"+s.cfg.PublicURL+"）不一致，请检查协议、域名或 IP 及端口是否匹配。")
		}
	}
	return nil
}

func (s *Server) admin(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := s.checkOrigin(r); err != nil {
			return err
		}
		cookie, err := r.Cookie("picdock_session")
		if err != nil {
			return problem(401, "unauthorized", "Please sign in")
		}
		var exists bool
		if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE hash=$1 AND expires_at>NOW())", tokenHash(cookie.Value)).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return problem(401, "unauthorized", "Session expired. Please sign in again.")
		}
		return h(w, r)
	}
}

func (s *Server) uploadAuth(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			return s.admin(h)(w, r)
		}
		if !strings.HasPrefix(auth, "Bearer ") {
			return problem(401, "invalid_token", "Invalid upload token")
		}
		tag, err := s.db.Exec(r.Context(), "UPDATE upload_tokens SET last_used_at=NOW() WHERE hash=$1", tokenHash(strings.TrimPrefix(auth, "Bearer ")))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return problem(401, "invalid_token", "Invalid or revoked upload token")
		}
		return h(w, r)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	cookie, _ := r.Cookie("picdock_session")
	if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE hash=$1", tokenHash(cookie.Value)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "picdock_session", Value: "", Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	return respond(w, 200, map[string]bool{"logged_out": true})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) error {
	return respond(w, 200, map[string]any{"public_url": s.cfg.PublicURL, "max_upload_mb": s.cfg.MaxUploadBytes / 1024 / 1024})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if len(req.NewPassword) < 12 || len(req.NewPassword) > 72 {
		return problem(400, "invalid_password", "New password must contain 12–72 bytes")
	}
	if req.CurrentPassword == req.NewPassword {
		return problem(400, "invalid_password", "New password must be different from the current password")
	}
	cookie, err := r.Cookie("picdock_session")
	if err != nil {
		return problem(401, "unauthorized", "Please sign in")
	}
	var username, hash string
	err = s.db.QueryRow(r.Context(), "SELECT a.username,a.password_hash FROM sessions s JOIN admins a ON a.username=s.username WHERE s.hash=$1 AND s.expires_at>NOW()", tokenHash(cookie.Value)).Scan(&username, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(401, "unauthorized", "Session expired. Please sign in again.")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.CurrentPassword)) != nil {
		return problem(401, "invalid_credentials", "Invalid username or password")
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "UPDATE admins SET password_hash=$1 WHERE username=$2", string(newHash), username); err != nil {
		return err
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM sessions WHERE username=$1 AND hash<>$2", username, tokenHash(cookie.Value)); err != nil {
		return err
	}
	if err = tx.Commit(r.Context()); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"changed": true})
}

type tokenView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), "SELECT id,name,created_at,last_used_at FROM upload_tokens ORDER BY created_at DESC")
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []tokenView{}
	for rows.Next() {
		var t tokenView
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt); err != nil {
			return err
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, list)
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !validName(req.Name) {
		return problem(400, "invalid_name", "Token name must contain 1–120 bytes")
	}
	secret := "pd_" + randomSecret()
	id := uuid.NewString()
	if _, err := s.db.Exec(r.Context(), "INSERT INTO upload_tokens(id,name,hash) VALUES ($1,$2,$3)", id, strings.TrimSpace(req.Name), tokenHash(secret)); err != nil {
		return err
	}
	return respond(w, 201, map[string]string{"id": id, "token": secret})
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID string `json:"id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := parseID(req.ID); err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), "DELETE FROM upload_tokens WHERE id=$1", req.ID); err != nil {
		return err
	}
	return respond(w, 200, map[string]bool{"revoked": true})
}
