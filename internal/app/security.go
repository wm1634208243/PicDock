package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

type adminUserKey struct{}

func (s *Server) sessionUsername(r *http.Request) string {
	if u, ok := r.Context().Value(adminUserKey{}).(string); ok && u != "" {
		return u
	}
	return "admin"
}

func (s *Server) encryptSecret(plain []byte) ([]byte, error) {
	nonce := make([]byte, s.cipher.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.cipher.Seal(nonce, nonce, plain, nil), nil
}

func (s *Server) decryptSecret(data []byte) ([]byte, error) {
	n := s.cipher.NonceSize()
	if len(data) < n {
		return nil, errors.New("invalid encrypted secret")
	}
	return s.cipher.Open(nil, data[:n], data[n:], nil)
}

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func generateTOTPSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return totpBase32.EncodeToString(raw), nil
}

func totpCodeAt(secret string, at time.Time) (string, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := totpBase32.DecodeString(clean)
	if err != nil || len(key) < 10 {
		return "", errors.New("invalid TOTP secret")
	}
	counter := uint64(at.Unix() / 30)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])) % 1_000_000
	return fmt.Sprintf("%06d", code), nil
}

// verifyTOTP checks a 6-digit RFC 6238 TOTP code within ±1 time step (±30s clock skew).
func verifyTOTP(secret, code string, now time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	for _, delta := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		expected, err := totpCodeAt(secret, now.Add(delta))
		if err != nil {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

func buildOtpAuthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func (s *Server) totpStatus(w http.ResponseWriter, r *http.Request) error {
	username := s.sessionUsername(r)
	var enabled bool
	if err := s.db.QueryRow(r.Context(), "SELECT totp_enabled FROM admins WHERE username=$1", username).Scan(&enabled); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"enabled": enabled})
}

func (s *Server) totpSetup(w http.ResponseWriter, r *http.Request) error {
	username := s.sessionUsername(r)
	var enabled bool
	if err := s.db.QueryRow(r.Context(), "SELECT totp_enabled FROM admins WHERE username=$1", username).Scan(&enabled); err != nil {
		return err
	}
	if enabled {
		return problem(409, "totp_already_enabled", "两步验证已开启，如需重置请先关闭。")
	}
	secret, err := generateTOTPSecret()
	if err != nil {
		return err
	}
	enc, err := s.encryptSecret([]byte(secret))
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE admins SET totp_secret=$1, totp_enabled=FALSE WHERE username=$2", enc, username); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{
		"secret":      secret,
		"otpauth_uri": buildOtpAuthURI("PicDock", username, secret),
	})
}

func (s *Server) totpEnable(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Code string `json:"code"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := s.sessionUsername(r)
	var enc []byte
	var enabled bool
	if err := s.db.QueryRow(r.Context(), "SELECT totp_secret, totp_enabled FROM admins WHERE username=$1", username).Scan(&enc, &enabled); err != nil {
		return err
	}
	if enabled {
		return respond(w, 200, map[string]any{"enabled": true})
	}
	if len(enc) == 0 {
		return problem(400, "totp_not_setup", "请先生成两步验证密钥。")
	}
	plain, err := s.decryptSecret(enc)
	if err != nil {
		return err
	}
	if !verifyTOTP(string(plain), req.Code, time.Now().UTC()) {
		return problem(400, "invalid_totp", "验证码无效或已过期，请核对手机验证器时间后重试。")
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE admins SET totp_enabled=TRUE WHERE username=$1", username); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, username, "totp_enabled", username, "")
	return respond(w, 200, map[string]any{"enabled": true})
}

func (s *Server) totpDisable(w http.ResponseWriter, r *http.Request) error {
	ip := clientIPWithProxy(r, s.cfg.TrustProxy)
	if !s.allowLogin("2fa:" + ip) {
		return problem(429, "rate_limited", "尝试次数过多，请 15 分钟后再试。")
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	username := s.sessionUsername(r)
	var hash string
	var enc []byte
	var enabled bool
	err := s.db.QueryRow(r.Context(), "SELECT password_hash, totp_secret, totp_enabled FROM admins WHERE username=$1", username).Scan(&hash, &enc, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(401, "unauthorized", "请先登录")
	}
	if err != nil {
		return err
	}
	if !enabled {
		return respond(w, 200, map[string]any{"enabled": false})
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		return problem(401, "invalid_credentials", "当前密码错误")
	}
	plain, err := s.decryptSecret(enc)
	if err != nil || !verifyTOTP(string(plain), req.Code, time.Now().UTC()) {
		return problem(400, "invalid_totp", "两步验证码无效")
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE admins SET totp_secret=NULL, totp_enabled=FALSE WHERE username=$1", username); err != nil {
		return err
	}
	s.recordAudit(r.Context(), r, username, "totp_disabled", username, "")
	return respond(w, 200, map[string]any{"enabled": false})
}

func (s *Server) recordAudit(ctx context.Context, r *http.Request, actor, action, target, detail string) {
	if s.db == nil {
		return
	}
	ip := ""
	if r != nil {
		ip = clientIPWithProxy(r, s.cfg.TrustProxy)
	}
	if len(detail) > 240 {
		detail = detail[:240]
	}
	if len(target) > 120 {
		target = target[:120]
	}
	auditCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, _ = s.db.Exec(auditCtx, "INSERT INTO audit_logs(actor, action, target, detail, ip) VALUES ($1,$2,$3,$4,$5)", actor, action, target, detail, ip)
}

func (s *Server) pruneOldAuditLogs(ctx context.Context) {
	if s.db == nil {
		return
	}
	_, _ = s.db.Exec(ctx, "DELETE FROM audit_logs WHERE created_at < NOW() - INTERVAL '180 days'")
}

func (s *Server) listAuditLogs(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Limit int `json:"limit"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.Query(r.Context(), `
SELECT id, actor, action, target, detail, ip, created_at
FROM audit_logs
ORDER BY created_at DESC, id DESC
LIMIT $1`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	type auditItem struct {
		ID        int64     `json:"id"`
		Actor     string    `json:"actor"`
		Action    string    `json:"action"`
		Target    string    `json:"target"`
		Detail    string    `json:"detail"`
		IP        string    `json:"ip"`
		CreatedAt time.Time `json:"created_at"`
	}
	items := []auditItem{}
	for rows.Next() {
		var it auditItem
		if err := rows.Scan(&it.ID, &it.Actor, &it.Action, &it.Target, &it.Detail, &it.IP, &it.CreatedAt); err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items})
}
