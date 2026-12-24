package app

import (
	"compress/gzip"
	"container/list"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wm1634208243/PicDock/internal/storage"
	"github.com/wm1634208243/PicDock/internal/web"
	"golang.org/x/crypto/bcrypt"
)

//go:embed schema.sql
var schema string

const AppVersion = "1.9.0"

type Server struct {
	cfg               Config
	db                *pgxpool.Pool
	cipher            cipher.AEAD
	loginMu           sync.Mutex
	loginAttempts     map[string]attempt
	uploadSlots       chan struct{}
	thumbnailSlots    chan struct{}
	imageCacheMu      sync.Mutex
	imageCache        map[string]*list.Element
	imageCacheOrder   *list.List
	storageCacheMu    sync.RWMutex
	storageCache      map[string]cachedStorage
	settingsCacheMu   sync.RWMutex
	settingsLoaded    bool
	settingsExpires   time.Time
	hotlinkAllowlist  []string
	imageCacheSeconds int
	lastCleanupMu     sync.RWMutex
	lastCleanupAt     *time.Time
	statsMu           sync.Mutex
	stats             statsBuffer
}

type cachedImage struct {
	storageID     string
	key           string
	mime          string
	extension     string
	size          int64
	width         int
	height        int
	sha256        string
	liveVideoKey  string
	liveVideoMime string
	liveVideoSize int64
	created       time.Time
	expires       time.Time
}

type cachedStorage struct {
	record  storageRecord
	backend *storage.Backend
}

type attempt struct {
	count int
	until time.Time
}

type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string                    { return e.message }
func problem(status int, code, message string) error { return &apiError{status, code, message} }

type handler func(http.ResponseWriter, *http.Request) error

func New(ctx context.Context, cfg Config) (*Server, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	// Parallel migrate holds one connection per in-flight image for the row lock,
	// and each worker may briefly need a second connection for quota reservation.
	if poolCfg.MaxConns < migratePoolSize() {
		poolCfg.MaxConns = migratePoolSize()
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, db: pool, loginAttempts: map[string]attempt{}, uploadSlots: make(chan struct{}, 4), thumbnailSlots: make(chan struct{}, 5), imageCache: make(map[string]*list.Element), imageCacheOrder: list.New(), storageCache: make(map[string]cachedStorage), imageCacheSeconds: 300}
	block, err := aes.NewCipher(cfg.EncryptionKey)
	if err == nil {
		s.cipher, err = cipher.NewGCM(block)
	}
	if err == nil {
		err = s.migrate(ctx)
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *Server) Close() { s.db.Close() }

func (s *Server) migrate(ctx context.Context) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(762019832)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, schema); err != nil {
		return err
	}
	var count int
	if err = tx.QueryRow(ctx, "SELECT COUNT(*) FROM admins").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if len(s.cfg.AdminPassword) < 12 || len(s.cfg.AdminPassword) > 72 {
			return errors.New("initial ADMIN_PASSWORD must contain 12–72 bytes")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(s.cfg.AdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO admins(username,password_hash,role,enabled,permissions) VALUES ($1,$2,'admin',TRUE,$3)", s.cfg.AdminUser, string(hash), allPermissions); err != nil {
			return err
		}
	}
	if err = tx.QueryRow(ctx, "SELECT COUNT(*) FROM storages").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		encrypted, err := s.encrypt(storage.Config{})
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO storages(id,name,kind,config,is_default) VALUES ($1,'Local','local',$2,TRUE)", uuid.NewString(), encrypted); err != nil {
			return err
		}
	}
	adminName := s.cfg.AdminUser
	_ = tx.QueryRow(ctx, "SELECT username FROM admins WHERE role='admin' ORDER BY CASE WHEN username=$1 THEN 0 ELSE 1 END, username LIMIT 1", s.cfg.AdminUser).Scan(&adminName)
	if _, err = tx.Exec(ctx, "UPDATE images SET uploaded_by=$1 WHERE uploaded_by IS NULL OR uploaded_by=''", adminName); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE upload_tokens SET created_by=$1 WHERE created_by IS NULL OR created_by=''", adminName); err != nil {
		return err
	}
	// Detect a changed encryption key before accepting requests.
	rows, err := tx.Query(ctx, "SELECT config FROM storages")
	if err != nil {
		return err
	}
	for rows.Next() {
		var data []byte
		if err = rows.Scan(&data); err != nil {
			break
		}
		if _, err = s.decrypt(data); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return fmt.Errorf("storage encryption key check failed: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *Server) encrypt(c storage.Config) ([]byte, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, s.cipher.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.cipher.Seal(nonce, nonce, data, nil), nil
}

func (s *Server) decrypt(data []byte) (storage.Config, error) {
	var c storage.Config
	n := s.cipher.NonceSize()
	if len(data) < n {
		return c, errors.New("invalid encrypted config")
	}
	plain, err := s.cipher.Open(nil, data[:n], data[n:], nil)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(plain, &c)
	return c, err
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.wrap(func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.db.Ping(ctx); err != nil {
			return problem(503, "database_unavailable", "Database unavailable")
		}
		return respond(w, 200, map[string]string{"status": "ok"})
	}))
	mux.HandleFunc("POST /api/login", s.wrap(s.login))
	mux.HandleFunc("POST /api/logout", s.wrap(s.admin(s.logout)))
	mux.HandleFunc("POST /api/session", s.wrap(s.admin(s.session)))
	mux.HandleFunc("POST /api/password", s.wrap(s.admin(s.changePassword)))
	mux.HandleFunc("POST /api/avatar", s.wrap(s.admin(s.updateAvatar)))
	mux.HandleFunc("POST /api/upload", s.wrap(s.uploadAuth(s.upload)))
	mux.HandleFunc("POST /api/images/list", s.wrap(s.require(PermImages, s.listImages)))
	mux.HandleFunc("POST /api/images/update", s.wrap(s.require(PermImages, s.updateImage)))
	mux.HandleFunc("POST /api/images/delete", s.wrap(s.require(PermImages, s.deleteImage)))
	mux.HandleFunc("POST /api/images/batch-delete", s.wrap(s.require(PermImages, s.batchDeleteImages)))
	mux.HandleFunc("POST /api/images/batch-album", s.wrap(s.require(PermImages, s.batchAlbumImages)))
	mux.HandleFunc("POST /api/images/batch-download", s.wrap(s.require(PermImages, s.batchDownloadImages)))
	mux.HandleFunc("POST /api/images/restore", s.wrap(s.require(PermImages, s.restoreImages)))
	mux.HandleFunc("POST /api/images/purge", s.wrap(s.require(PermImages, s.purgeImages)))
	mux.HandleFunc("POST /api/trash/empty", s.wrap(s.require(PermImages, s.emptyTrash)))
	mux.HandleFunc("POST /api/trash/settings", s.wrap(s.require(PermImages, s.trashSettings)))
	mux.HandleFunc("GET /api/trash/preview/{file}", s.wrap(s.require(PermImages, s.serveTrashPreview)))
	mux.HandleFunc("POST /api/albums/list", s.wrap(s.require(PermImages, s.listAlbums)))
	mux.HandleFunc("POST /api/albums/create", s.wrap(s.require(PermImages, s.createAlbum)))
	mux.HandleFunc("POST /api/albums/rename", s.wrap(s.require(PermImages, s.renameAlbum)))
	mux.HandleFunc("POST /api/albums/visibility", s.wrap(s.require(PermImages, s.setAlbumVisibility)))
	mux.HandleFunc("POST /api/albums/delete", s.wrap(s.require(PermImages, s.deleteAlbum)))
	mux.HandleFunc("POST /api/storages/list", s.wrap(s.requireAny(s.listStorages, PermStorage, PermImages, PermUpload, PermTokens)))
	mux.HandleFunc("POST /api/storages/create", s.wrap(s.require(PermStorage, s.createStorage)))
	mux.HandleFunc("POST /api/storages/update", s.wrap(s.require(PermStorage, s.updateStorage)))
	mux.HandleFunc("POST /api/storages/priority", s.wrap(s.require(PermStorage, s.updateStoragePriority)))
	mux.HandleFunc("POST /api/storages/default", s.wrap(s.require(PermStorage, s.defaultStorage)))
	mux.HandleFunc("POST /api/storages/delete", s.wrap(s.require(PermStorage, s.deleteStorage)))
	mux.HandleFunc("POST /api/storages/test", s.wrap(s.require(PermStorage, s.testStorage)))
	mux.HandleFunc("POST /api/storages/test-config", s.wrap(s.require(PermStorage, s.testStorageConfig)))
	mux.HandleFunc("POST /api/storages/migrate", s.wrap(s.require(PermStorage, s.migrateStorage)))
	mux.HandleFunc("POST /api/storages/compact-history", s.wrap(s.require(PermStorage, s.compactStorageHistory)))
	mux.HandleFunc("POST /api/tokens/list", s.wrap(s.require(PermTokens, s.listTokens)))
	mux.HandleFunc("POST /api/tokens/create", s.wrap(s.require(PermTokens, s.createToken)))
	mux.HandleFunc("POST /api/tokens/revoke", s.wrap(s.require(PermTokens, s.revokeToken)))
	mux.HandleFunc("POST /api/2fa/status", s.wrap(s.admin(s.totpStatus)))
	mux.HandleFunc("POST /api/2fa/setup", s.wrap(s.admin(s.totpSetup)))
	mux.HandleFunc("POST /api/2fa/enable", s.wrap(s.admin(s.totpEnable)))
	mux.HandleFunc("POST /api/2fa/disable", s.wrap(s.admin(s.totpDisable)))
	mux.HandleFunc("POST /api/audit/list", s.wrap(s.require(PermSettings, s.listAuditLogs)))
	mux.HandleFunc("POST /api/settings", s.wrap(s.admin(s.settingsHandler)))
	mux.HandleFunc("POST /api/skins/list", s.wrap(s.admin(s.listSkins)))
	mux.HandleFunc("POST /api/skins/save", s.wrap(s.require(PermSettings, s.saveSkin)))
	mux.HandleFunc("POST /api/skins/upload", s.wrap(s.require(PermSettings, s.uploadSkin)))
	mux.HandleFunc("POST /api/skins/install-url", s.wrap(s.require(PermSettings, s.installSkinFromURL)))
	mux.HandleFunc("GET /api/skins/export", s.wrap(s.require(PermSettings, s.exportSkinZip)))
	mux.HandleFunc("POST /api/skins/delete", s.wrap(s.require(PermSettings, s.deleteSkin)))
	mux.HandleFunc("POST /api/spa-themes/list", s.wrap(s.require(PermSettings, s.listSPAThemes)))
	mux.HandleFunc("POST /api/spa-themes/upload", s.wrap(s.require(PermSettings, s.uploadSPATheme)))
	mux.HandleFunc("POST /api/spa-themes/install-url", s.wrap(s.require(PermSettings, s.installSPAThemeFromURL)))
	mux.HandleFunc("POST /api/spa-themes/activate", s.wrap(s.require(PermSettings, s.activateSPATheme)))
	mux.HandleFunc("POST /api/spa-themes/settings", s.wrap(s.require(PermSettings, s.saveSPAThemeSettings)))
	mux.HandleFunc("POST /api/spa-themes/delete", s.wrap(s.require(PermSettings, s.deleteSPATheme)))
	mux.HandleFunc("GET /api/spa-themes/preview/{short}/{path...}", s.wrap(s.require(PermSettings, s.serveSPAThemePreview)))
	mux.HandleFunc("GET /api/spa-themes/template", s.wrap(s.require(PermSettings, s.downloadSPAThemeTemplate)))
	mux.HandleFunc("GET /api/guide/picgo-plugin", s.wrap(s.admin(s.downloadPicGoPlugin)))
	mux.HandleFunc("GET /api/docs/theme-development", s.wrap(s.admin(s.serveThemeDocs)))
	mux.HandleFunc("POST /api/users/list", s.wrap(s.require(PermUsers, s.listUsers)))
	mux.HandleFunc("POST /api/users/create", s.wrap(s.require(PermUsers, s.createUser)))
	mux.HandleFunc("POST /api/users/enabled", s.wrap(s.require(PermUsers, s.setUserEnabled)))
	mux.HandleFunc("POST /api/users/password", s.wrap(s.require(PermUsers, s.resetUserPassword)))
	mux.HandleFunc("POST /api/users/permissions", s.wrap(s.require(PermUsers, s.setUserPermissions)))
	mux.HandleFunc("POST /api/users/delete", s.wrap(s.require(PermUsers, s.deleteUser)))
	mux.HandleFunc("GET /api/public/site", s.wrap(s.publicSiteInfo))
	mux.HandleFunc("GET /api/public/albums", s.wrap(s.publicAlbums))
	mux.HandleFunc("GET /api/public/images", s.wrap(s.publicImages))
	mux.HandleFunc("GET /theme-assets/{id}/{path...}", s.wrap(s.serveThemeAsset))
	mux.HandleFunc("POST /api/system/info", s.wrap(s.require(PermSettings, s.systemInfo)))
	mux.HandleFunc("GET /api/system/export", s.wrap(s.require(PermSettings, s.exportMetadata)))
	mux.HandleFunc("POST /api/system/import", s.wrap(s.require(PermSettings, s.importMetadata)))
	mux.HandleFunc("POST /api/stats/overview", s.wrap(s.require(PermImages, s.statsOverview)))
	mux.HandleFunc("GET /i/{file}", s.wrap(s.serveImage))
	mux.HandleFunc("GET /t/{file}", s.wrap(s.serveThumbnail))
	mux.HandleFunc("GET /v/{file}", s.wrap(s.serveLiveVideo))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, problem(404, "not_found", "接口不存在"))
	})
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
	mux.Handle("/admin/", web.Handler())
	mux.HandleFunc("/", s.servePublicSPA)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if s.cfg.SecureCookie {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/admin") || strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob: http: https:; media-src 'self' blob: http: https:; font-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		}
		if shouldGzipRequest(r) {
			gz := gzip.NewWriter(w)
			gw := &gzipResponseWriter{ResponseWriter: w, gz: gz}
			defer func() {
				if gw.wroteHeader && !gw.passThrough {
					_ = gz.Close()
				}
			}()
			mux.ServeHTTP(gw, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func shouldGzipRequest(r *http.Request) bool {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return false
	}
	p := r.URL.Path
	if strings.HasPrefix(p, "/i/") || strings.HasPrefix(p, "/t/") || strings.HasPrefix(p, "/v/") || strings.HasPrefix(p, "/theme-assets/") {
		return false
	}
	if p == "/api/login" || p == "/api/session" || p == "/api/images/batch-download" || p == "/api/skins/export" || p == "/api/spa-themes/template" || p == "/api/guide/picgo-plugin" || strings.HasPrefix(p, "/api/trash/preview/") || strings.HasPrefix(p, "/api/spa-themes/preview/") {
		return false
	}
	return strings.HasPrefix(p, "/admin") || strings.HasPrefix(p, "/api/")
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	wroteHeader bool
	passThrough bool
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	if code == http.StatusNoContent || code == http.StatusNotModified || g.Header().Get("Content-Encoding") != "" {
		g.passThrough = true
		g.ResponseWriter.WriteHeader(code)
		return
	}
	ct := strings.ToLower(g.Header().Get("Content-Type"))
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "video/") || strings.Contains(ct, "application/zip") {
		g.passThrough = true
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.Header().Del("Content-Length")
	g.Header().Set("Content-Encoding", "gzip")
	g.Header().Add("Vary", "Accept-Encoding")
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.passThrough {
		return g.ResponseWriter.Write(p)
	}
	return g.gz.Write(p)
}

func (s *Server) wrap(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("request panic", "path", r.URL.Path, "panic", v)
				writeError(w, errors.New("unexpected error"))
			}
		}()
		if err := h(w, r); err != nil {
			writeError(w, err)
		}
	}
}

func respond(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
}

func writeError(w http.ResponseWriter, err error) {
	e := &apiError{500, "internal_error", "操作失败，请检查服务端日志后重试。"}
	if !errors.As(err, &e) {
		e = &apiError{500, "internal_error", "操作失败，请检查服务端日志后重试。"}
		slog.Error("request failed", "error", err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(e.status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]string{"code": e.code, "message": e.message}})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return problem(400, "invalid_request", "请求参数格式无效")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return problem(400, "invalid_request", "请求体只能包含单个 JSON 对象")
	}
	return nil
}

func parseID(value string) error {
	if _, err := uuid.Parse(value); err != nil {
		return problem(400, "invalid_id", "ID 格式无效")
	}
	return nil
}
func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
func randomSecret() string {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
func (s *Server) imageURL(id, ext string) string     { return s.cfg.PublicURL + "/i/" + id + "." + ext }
func (s *Server) liveVideoURL(id, ext string) string { return s.cfg.PublicURL + "/v/" + id + "." + ext }
func validName(name string) bool                     { return strings.TrimSpace(name) != "" && len(name) <= 120 }
