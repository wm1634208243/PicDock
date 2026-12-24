package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

type tokenStorageKey struct{}

const maxLoginAttemptEntries = 10000

func clientIP(r *http.Request) string {
	return clientIPWithProxy(r, true)
}

func clientIPWithProxy(r *http.Request, trustProxy bool) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !trustProxy {
		return host
	}
	remote := net.ParseIP(host)
	// Trust forwarding headers only when explicitly enabled and direct peer is loopback or private (reverse proxy).
	if remote != nil && (remote.IsLoopback() || remote.IsPrivate()) {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(xri); ip != nil {
				return ip.String()
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[0])); ip != nil {
				return ip.String()
			}
		}
	}
	return host
}

func (s *Server) csrfTokenForSession(sessionHash string) string {
	mac := hmac.New(sha256.New, s.cfg.EncryptionKey)
	mac.Write([]byte("picdock-csrf:"))
	mac.Write([]byte(sessionHash))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	if err := s.checkOrigin(r); err != nil {
		return err
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	ip := clientIPWithProxy(r, s.cfg.TrustProxy)
	if !s.allowLogin(ip) {
		return problem(429, "rate_limited", "登录尝试次数过多，请 15 分钟后再试。")
	}
	var hash string
	var totpEnc []byte
	var totpEnabled bool
	var enabled bool
	err := s.db.QueryRow(r.Context(), "SELECT password_hash, totp_secret, totp_enabled, enabled FROM admins WHERE username=$1", req.Username).Scan(&hash, &totpEnc, &totpEnabled, &enabled)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if hash == "" {
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil || errors.Is(err, pgx.ErrNoRows) {
		s.recordAudit(r.Context(), r, req.Username, "login_failed", req.Username, "bad_password")
		return problem(401, "invalid_credentials", "用户名或密码错误")
	}
	if !enabled {
		s.recordAudit(r.Context(), r, req.Username, "login_failed", req.Username, "disabled")
		return problem(403, "account_disabled", "该账号已停用")
	}
	if totpEnabled {
		if strings.TrimSpace(req.TOTPCode) == "" {
			return problem(401, "totp_required", "请输入 6 位两步验证码")
		}
		plain, decErr := s.decryptSecret(totpEnc)
		if decErr != nil || !verifyTOTP(string(plain), req.TOTPCode, time.Now().UTC()) {
			s.recordAudit(r.Context(), r, req.Username, "login_failed", req.Username, "bad_totp")
			return problem(401, "invalid_totp", "两步验证码无效")
		}
	}
	secret := randomSecret()
	sessHash := tokenHash(secret)
	if _, err := s.db.Exec(r.Context(), "INSERT INTO sessions(hash,username,expires_at) VALUES ($1,$2,$3)", sessHash, req.Username, time.Now().Add(24*time.Hour)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "picdock_session", Value: secret, Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
	s.recordAudit(r.Context(), r, req.Username, "login", req.Username, "")
	return respond(w, 200, map[string]string{
		"username":   req.Username,
		"csrf_token": s.csrfTokenForSession(sessHash),
	})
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
	if len(s.loginAttempts) >= maxLoginAttemptEntries {
		if _, exists := s.loginAttempts[ip]; !exists {
			// Bound memory under spoofed-IP floods by clearing stale map when saturated.
			clear(s.loginAttempts)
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
		// Prevent same-origin public SPA themes mounted at / from invoking admin APIs.
		if !strings.HasPrefix(u.Path, "/admin") {
			return problem(403, "invalid_origin", "拒绝来自公开画廊页面的管理接口调用，请通过 /admin/ 控制台操作。")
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
			return problem(401, "unauthorized", "请先登录")
		}
		sessHash := tokenHash(cookie.Value)
		var user sessionUser
		if err := s.db.QueryRow(r.Context(), "SELECT a.username, a.role, a.enabled, a.permissions FROM sessions s JOIN admins a ON a.username=s.username WHERE s.hash=$1 AND s.expires_at>NOW()", sessHash).
			Scan(&user.Username, &user.Role, &user.Enabled, &user.Permissions); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return problem(401, "unauthorized", "登录已过期，请重新登录。")
			}
			return err
		}
		if !user.Enabled {
			_, _ = s.db.Exec(r.Context(), "DELETE FROM sessions WHERE hash=$1", sessHash)
			return problem(401, "unauthorized", "该账号已停用，请重新登录。")
		}
		user.Permissions = permissionSet(user.Role, user.Permissions)
		// Enforce session-bound CSRF token on mutating/browser POST requests (except session bootstrap & logout).
		if r.Method == http.MethodPost && r.URL.Path != "/api/session" && r.URL.Path != "/api/logout" {
			gotCSRF := strings.TrimSpace(r.Header.Get("X-PicDock-CSRF"))
			isBrowser := r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != ""
			if gotCSRF != "" || isBrowser {
				expected := s.csrfTokenForSession(sessHash)
				if subtle.ConstantTimeCompare([]byte(gotCSRF), []byte(expected)) != 1 {
					return problem(403, "invalid_csrf", "安全令牌无效或已过期，请刷新页面后重试。")
				}
			}
		}
		ctx := context.WithValue(r.Context(), adminUserKey{}, user.Username)
		r = r.WithContext(context.WithValue(ctx, sessionUserKey{}, user))
		return h(w, r)
	}
}

func (s *Server) uploadAuth(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			return s.require(PermUpload, h)(w, r)
		}
		if !strings.HasPrefix(auth, "Bearer ") {
			return problem(401, "invalid_token", "上传凭证格式无效")
		}
		var storageID *string
		var createdBy *string
		err := s.db.QueryRow(
			r.Context(),
			"UPDATE upload_tokens SET last_used_at=NOW() WHERE hash=$1 AND (expires_at IS NULL OR expires_at>NOW()) RETURNING storage_id, created_by",
			tokenHash(strings.TrimPrefix(auth, "Bearer ")),
		).Scan(&storageID, &createdBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(401, "invalid_token", "上传凭证无效、已撤销或已过期")
		}
		if err != nil {
			return err
		}
		if storageID != nil && *storageID != "" {
			r = r.WithContext(context.WithValue(r.Context(), tokenStorageKey{}, *storageID))
		}
		owner := s.cfg.AdminUser
		if createdBy != nil && *createdBy != "" {
			owner = *createdBy
		} else if admin, adminErr := s.bootstrapAdminUsername(r.Context()); adminErr == nil && admin != "" {
			owner = admin
		}
		r = r.WithContext(context.WithValue(r.Context(), tokenOwnerKey{}, owner))
		return h(w, r)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	cookie, _ := r.Cookie("picdock_session")
	if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE hash=$1", tokenHash(cookie.Value)); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "logout", s.sessionUsername(r), "")
	http.SetCookie(w, &http.Cookie{Name: "picdock_session", Value: "", Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	return respond(w, 200, map[string]bool{"logged_out": true})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) error {
	cookie, err := r.Cookie("picdock_session")
	if err != nil {
		return problem(401, "unauthorized", "请先登录")
	}
	sessHash := tokenHash(cookie.Value)
	username := s.sessionUsername(r)
	user := s.currentUser(r)
	var totpEnabled bool
	var avatarURL string
	_ = s.db.QueryRow(r.Context(), "SELECT totp_enabled, avatar_url FROM admins WHERE username=$1", username).Scan(&totpEnabled, &avatarURL)
	return respond(w, 200, map[string]any{
		"username":      username,
		"avatar_url":    avatarURL,
		"public_url":    s.cfg.PublicURL,
		"max_upload_mb": s.cfg.MaxUploadBytes / 1024 / 1024,
		"version":       AppVersion,
		"csrf_token":    s.csrfTokenForSession(sessHash),
		"totp_enabled":  totpEnabled,
		"role":          user.Role,
		"permissions":   user.Permissions,
	})
}

func validateAvatarURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if strings.ContainsAny(v, "\r\n\x00") {
		return "", problem(400, "invalid_avatar", "头像地址包含非法字符")
	}
	if strings.HasPrefix(v, "data:") {
		if len(v) > 220*1024 {
			return "", problem(400, "avatar_too_large", "头像图片过大，请控制在 160 KB 以内")
		}
		comma := strings.IndexByte(v, ',')
		if comma < 0 {
			return "", problem(400, "invalid_avatar", "头像数据格式无效")
		}
		header := strings.ToLower(v[:comma])
		switch header {
		case "data:image/png;base64", "data:image/jpeg;base64", "data:image/webp;base64", "data:image/gif;base64", "data:image/avif;base64":
		default:
			return "", problem(400, "invalid_avatar", "仅支持 PNG、JPEG、WebP、GIF 或 AVIF 头像图片")
		}
		decoded, err := base64.StdEncoding.DecodeString(v[comma+1:])
		if err != nil || len(decoded) == 0 {
			return "", problem(400, "invalid_avatar", "头像图片编码无效")
		}
		cfg, format, err := decodeImageConfig(bytes.NewReader(decoded))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
			return "", problem(400, "invalid_avatar", "无法解析头像图片或尺寸超出限制")
		}
		if format != "png" && format != "jpeg" && format != "webp" && format != "gif" && format != "avif" {
			return "", problem(400, "invalid_avatar", "仅支持 PNG、JPEG、WebP、GIF 或 AVIF 头像图片")
		}
		return v, nil
	}
	if strings.HasPrefix(v, "/i/") {
		if len(v) > 256 || strings.Contains(v, "..") || strings.ContainsAny(v, " \t") {
			return "", problem(400, "invalid_avatar", "无效的站内图片路径")
		}
		return v, nil
	}
	if len(v) > 1024 {
		return "", problem(400, "invalid_avatar", "头像链接过长")
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", problem(400, "invalid_avatar", "头像链接需为 http(s):// 地址、/i/ 站内直链或上传图片")
	}
	return v, nil
}

func (s *Server) updateAvatar(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	var req struct {
		AvatarURL string `json:"avatar_url"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return problem(400, "invalid_request", "请求参数格式无效或头像体积过大")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return problem(400, "invalid_request", "请求体只能包含单个 JSON 对象")
	}
	clean, err := validateAvatarURL(req.AvatarURL)
	if err != nil {
		return err
	}
	username := s.sessionUsername(r)
	if _, err := s.db.Exec(r.Context(), "UPDATE admins SET avatar_url=$1 WHERE username=$2", clean, username); err != nil {
		return err
	}
	action := "avatar_updated"
	if clean == "" {
		action = "avatar_reset"
	}
	s.recordAudit(r.Context(), r, username, action, username, "")
	return respond(w, 200, map[string]string{"avatar_url": clean})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) error {
	ip := clientIPWithProxy(r, s.cfg.TrustProxy)
	if !s.allowLogin("pwd:" + ip) {
		return problem(429, "rate_limited", "密码修改尝试过于频繁，请 15 分钟后再试。")
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if len(req.NewPassword) < 12 || len(req.NewPassword) > 72 {
		return problem(400, "invalid_password", "新密码长度需为 12–72 字节（中文字符占 3 字节）")
	}
	if req.CurrentPassword == req.NewPassword {
		return problem(400, "invalid_password", "新密码不能与当前密码相同")
	}
	cookie, err := r.Cookie("picdock_session")
	if err != nil {
		return problem(401, "unauthorized", "请先登录")
	}
	var username, hash string
	err = s.db.QueryRow(r.Context(), "SELECT a.username,a.password_hash FROM sessions s JOIN admins a ON a.username=s.username WHERE s.hash=$1 AND s.expires_at>NOW()", tokenHash(cookie.Value)).Scan(&username, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(401, "unauthorized", "登录已过期，请重新登录。")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.CurrentPassword)) != nil {
		return problem(401, "invalid_credentials", "当前密码错误")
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
	s.recordAudit(r.Context(), r, username, "password_changed", username, "")
	return respond(w, 200, map[string]bool{"changed": true})
}

type tokenView struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	StorageID   *string    `json:"storage_id"`
	StorageName *string    `json:"storage_name"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), `SELECT t.id,t.name,t.storage_id,s.name,t.created_at,t.last_used_at,t.expires_at FROM upload_tokens t LEFT JOIN storages s ON s.id=t.storage_id ORDER BY t.created_at DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []tokenView{}
	for rows.Next() {
		var t tokenView
		if err := rows.Scan(&t.ID, &t.Name, &t.StorageID, &t.StorageName, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt); err != nil {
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
		Name        string `json:"name"`
		StorageID   string `json:"storage_id"`
		ExpiresDays int    `json:"expires_days"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !validName(req.Name) {
		return problem(400, "invalid_name", "凭证名称长度需为 1–120 字节")
	}
	if req.ExpiresDays < 0 || req.ExpiresDays > 3650 {
		return problem(400, "invalid_expiry", "有效期需为 0（永不过期）或 1–3650 天")
	}
	var storageID *string
	if req.StorageID != "" {
		if err := parseID(req.StorageID); err != nil {
			return err
		}
		var exists bool
		if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM storages WHERE id=$1)", req.StorageID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return problem(404, "storage_not_found", "绑定的存储空间不存在")
		}
		storageID = &req.StorageID
	}
	var expiresAt *time.Time
	if req.ExpiresDays > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresDays) * 24 * time.Hour)
		expiresAt = &t
	}
	secret := "pd_" + randomSecret()
	id := uuid.NewString()
	if _, err := s.db.Exec(r.Context(), "INSERT INTO upload_tokens(id,name,hash,storage_id,expires_at,created_by) VALUES ($1,$2,$3,$4,$5,$6)", id, strings.TrimSpace(req.Name), tokenHash(secret), storageID, expiresAt, s.sessionUsername(r)); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "token_created", strings.TrimSpace(req.Name), id)
	return respond(w, 201, map[string]any{"id": id, "token": secret, "expires_at": expiresAt, "storage_id": storageID})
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
	s.recordAudit(r.Context(), r, s.sessionUsername(r), "token_revoked", req.ID, "")
	return respond(w, 200, map[string]bool{"revoked": true})
}
