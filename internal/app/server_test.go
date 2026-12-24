package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each integration run gets an isolated schema in the configured test database.
func testServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx := context.Background()
	base, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = base.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	databaseURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := databaseURL.Query()
	query.Set("search_path", schemaName)
	databaseURL.RawQuery = query.Encode()
	appCfg := Config{
		DatabaseURL:    databaseURL.String(),
		PublicURL:      "http://localhost",
		UploadDir:      t.TempDir(),
		AdminUser:      "admin",
		AdminPassword:  "test-admin-password",
		EncryptionKey:  bytes.Repeat([]byte{1}, 32),
		MaxUploadBytes: 1024 * 1024,
	}
	s, err := New(ctx, appCfg)
	if err != nil {
		t.Fatal(err)
	}
	var activeSchema string
	if err := s.db.QueryRow(ctx, "SELECT current_schema()").Scan(&activeSchema); err != nil || activeSchema != schemaName {
		t.Fatalf("integration schema isolation failed: %s, %v", activeSchema, err)
	}
	server := httptest.NewServer(s.Routes())
	s.cfg.PublicURL = server.URL
	t.Cleanup(func() {
		server.Close()
		s.Close()
		base.Exec(ctx, "DROP SCHEMA "+schemaName+" CASCADE")
		base.Close()
	})
	return s, server
}

func requestJSON(t *testing.T, client *http.Client, base, path string, body any, cookie *http.Cookie, expected int) map[string]any {
	t.Helper()
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", base+"/api/"+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result map[string]any
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != expected {
		t.Fatalf("%s: status=%d want=%d, body=%v", path, resp.StatusCode, expected, result)
	}
	return result
}

func loginTest(t *testing.T, server *httptest.Server) *http.Cookie {
	t.Helper()
	payload := `{"username":"admin","password":"test-admin-password"}`
	resp, err := http.Post(server.URL+"/api/login", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "picdock_session" {
			if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
				t.Fatal("insecure session cookie")
			}
			return c
		}
	}
	t.Fatal("missing session cookie")
	return nil
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	img.Set(0, 0, color.RGBA{R: 100, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadTest(t *testing.T, server *httptest.Server, cookie *http.Cookie, token, storageID string, data []byte, expected int) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "test-image.png")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	if storageID != "" {
		writer.WriteField("storage_id", storageID)
	}
	writer.Close()
	req, _ := http.NewRequest("POST", server.URL+"/api/upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if resp.StatusCode != expected {
		t.Fatalf("upload status=%d want=%d body=%v", resp.StatusCode, expected, result)
	}
	return result
}

func TestImageAndTokenLifecycle(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	requestJSON(t, client, server.URL, "images/list", map[string]any{}, nil, 401)
	cookie := loginTest(t, server)
	tokenResult := requestJSON(t, client, server.URL, "tokens/create", map[string]string{"name": "PicGo"}, cookie, 201)["data"].(map[string]any)
	token := tokenResult["token"].(string)
	var saved string
	if err := s.db.QueryRow(context.Background(), "SELECT hash FROM upload_tokens WHERE id=$1", tokenResult["id"]).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved == token || saved != tokenHash(token) {
		t.Fatal("upload token is not hashed")
	}
	picture := pngBytes(t)
	uploaded := uploadTest(t, server, nil, token, "", picture, 201)["data"].(map[string]any)
	imageURL := uploaded["url"].(string)
	resp, err := client.Get(imageURL)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Equal(got, picture) {
		t.Fatal("image direct URL mismatch")
	}
	thumbnailURL := strings.Replace(imageURL, "/i/", "/t/", 1)
	thumbnail, err := client.Get(thumbnailURL)
	if err != nil {
		t.Fatal(err)
	}
	thumbnailBytes, _ := io.ReadAll(thumbnail.Body)
	thumbnail.Body.Close()
	if thumbnail.StatusCode != 200 || thumbnail.Header.Get("Content-Type") != "image/jpeg" || len(thumbnailBytes) == 0 {
		t.Fatalf("thumbnail response status=%d type=%s", thumbnail.StatusCode, thumbnail.Header.Get("Content-Type"))
	}
	if _, err = os.Stat(s.thumbnailPath(uploaded["id"].(string))); err != nil {
		t.Fatalf("thumbnail was not cached: %v", err)
	}
	req, _ := http.NewRequest("GET", imageURL, nil)
	req.Header.Set("If-None-Match", resp.Header.Get("ETag"))
	cached, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	cached.Body.Close()
	if cached.StatusCode != 304 {
		t.Fatal("missing conditional response")
	}
	listed := requestJSON(t, client, server.URL, "images/list", map[string]any{"search": "test-image"}, cookie, 200)["data"].(map[string]any)
	if listed["total"].(float64) != 1 {
		t.Fatal(listed)
	}
	// Upload-only credentials cannot access administration.
	req, _ = http.NewRequest("POST", server.URL+"/api/images/list", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+token)
	denied, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	denied.Body.Close()
	if denied.StatusCode != 401 {
		t.Fatal("upload token accessed administration")
	}
	requestJSON(t, client, server.URL, "tokens/revoke", map[string]any{"id": tokenResult["id"]}, cookie, 200)
	uploadTest(t, server, nil, token, "", picture, 401)
	uploadTest(t, server, cookie, "", "", []byte("not an image"), 400)
	requestJSON(t, client, server.URL, "images/delete", map[string]any{"id": uploaded["id"]}, cookie, 200)
	requestJSON(t, client, server.URL, "images/delete", map[string]any{"id": uploaded["id"]}, cookie, 200)
	deletedThumbnail, err := client.Get(thumbnailURL)
	if err != nil {
		t.Fatal(err)
	}
	deletedThumbnail.Body.Close()
	if deletedThumbnail.StatusCode != 404 {
		t.Fatalf("deleted thumbnail status=%d", deletedThumbnail.StatusCode)
	}
	if _, err = os.Stat(s.thumbnailPath(uploaded["id"].(string))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted thumbnail cache remains: %v", err)
	}
	removed, err := client.Get(imageURL)
	if err != nil {
		t.Fatal(err)
	}
	removed.Body.Close()
	if removed.StatusCode != 404 {
		t.Fatal("deleted image remained public")
	}
}

func TestDefaultStorageAndCleanup(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	first := uploadTest(t, server, cookie, "", "", pngBytes(t), 201)["data"].(map[string]any)
	second := requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "Second", "kind": "local", "config": map[string]any{}}, cookie, 201)["data"].(map[string]any)
	requestJSON(t, client, server.URL, "storages/default", map[string]any{"id": second["id"]}, cookie, 200)
	resp, err := client.Get(first["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("default storage change broke historical image")
	}
	requestJSON(t, client, server.URL, "storages/delete", map[string]any{"id": first["storage_id"]}, cookie, 409)
	requestJSON(t, client, server.URL, "storages/delete", map[string]any{"id": second["id"]}, cookie, 409)
	requestJSON(t, client, server.URL, "storages/test", map[string]any{"id": second["id"]}, cookie, 200)
	// Simulate an interrupted upload and verify durable cleanup.
	if _, err = s.db.Exec(context.Background(), "UPDATE images SET state='pending',created_at=$1 WHERE id=$2", time.Now().Add(-2*time.Hour), first["id"]); err != nil {
		t.Fatal(err)
	}
	s.cleanup(context.Background())
	var count int
	if err = s.db.QueryRow(context.Background(), "SELECT COUNT(*) FROM images WHERE id=$1", first["id"]).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale pending record remains: %v", err)
	}
	requestJSON(t, client, server.URL, "storages/delete", map[string]any{"id": first["storage_id"]}, cookie, 200)
}

func TestPasswordChange(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	requestJSON(t, client, server.URL, "password", map[string]string{"current_password": "test-admin-password", "new_password": "replacement-password"}, nil, 401)
	cookie := loginTest(t, server)
	requestJSON(t, client, server.URL, "password", map[string]string{"current_password": "wrong-password-xx", "new_password": "replacement-password"}, cookie, 401)
	requestJSON(t, client, server.URL, "password", map[string]string{"current_password": "test-admin-password", "new_password": "short"}, cookie, 400)
	requestJSON(t, client, server.URL, "password", map[string]string{"current_password": "test-admin-password", "new_password": "test-admin-password"}, cookie, 400)
	req, _ := http.NewRequest("POST", server.URL+"/api/password", strings.NewReader(`{"current_password":"test-admin-password","new_password":"replacement-password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	req.Header.Set("Origin", "https://other.example")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatal("cross-site password change accepted")
	}
	other := loginTest(t, server)
	requestJSON(t, client, server.URL, "password", map[string]string{"current_password": "test-admin-password", "new_password": "replacement-password"}, cookie, 200)
	var hash string
	if err := s.db.QueryRow(context.Background(), "SELECT password_hash FROM admins WHERE username='admin'").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash == "replacement-password" || strings.HasPrefix(hash, "replacement") {
		t.Fatal("admin password stored in plaintext")
	}
	requestJSON(t, client, server.URL, "session", map[string]any{}, cookie, 200)
	requestJSON(t, client, server.URL, "session", map[string]any{}, other, 401)
	oldLogin, err := http.Post(server.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"test-admin-password"}`))
	if err != nil {
		t.Fatal(err)
	}
	oldLogin.Body.Close()
	if oldLogin.StatusCode != 401 {
		t.Fatal("old password still accepted")
	}
	newLogin, err := http.Post(server.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"replacement-password"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer newLogin.Body.Close()
	if newLogin.StatusCode != 200 {
		t.Fatalf("new password login failed: %d", newLogin.StatusCode)
	}
}

func TestCSRFAndValidation(t *testing.T) {
	_, server := testServer(t)
	cookie := loginTest(t, server)
	req, _ := http.NewRequest("POST", server.URL+"/api/tokens/create", strings.NewReader(`{"name":"cross-site"}`))
	req.AddCookie(cookie)
	req.Header.Set("Origin", "https://other.example")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatal("cross-site write accepted")
	}
	requestJSON(t, server.Client(), server.URL, "images/delete", map[string]string{"id": "not-a-uuid"}, cookie, 400)
	requestJSON(t, server.Client(), server.URL, "images/list", map[string]any{"page": 99999999}, cookie, 400)
	requestJSON(t, server.Client(), server.URL, "storages/create", map[string]any{"name": "bad", "kind": "local", "config": map[string]string{"prefix": "../escape"}}, cookie, 400)
}

func TestClientIPAndTags(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/login", nil)
	req.RemoteAddr = "127.0.0.1:4321"
	req.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
	if got := clientIP(req); got != "203.0.113.10" {
		t.Fatalf("expected proxied IP 203.0.113.10, got %s", got)
	}
	req2 := httptest.NewRequest("POST", "/api/login", nil)
	req2.RemoteAddr = "198.51.100.5:5555"
	req2.Header.Set("X-Forwarded-For", "203.0.113.99")
	if got := clientIP(req2); got != "198.51.100.5" {
		t.Fatalf("untrusted remote should ignore XFF, got %s", got)
	}
	tags := normalizeTags([]string{"壁纸, 封面，壁纸", "blog;cover"})
	if len(tags) != 4 || tags[0] != "壁纸" || tags[1] != "封面" || tags[2] != "blog" || tags[3] != "cover" {
		t.Fatalf("unexpected normalized tags: %#v", tags)
	}
}

func TestHotlinkAllowlist(t *testing.T) {
	s := &Server{
		cfg:              Config{PublicURL: "https://img.example.com"},
		settingsLoaded:   true,
		settingsExpires:  time.Now().Add(time.Minute),
		hotlinkAllowlist: []string{"allowed.test", "*.blog.test"},
	}
	direct := httptest.NewRequest("GET", "/i/test.png", nil)
	if err := s.checkHotlink(direct); err != nil {
		t.Fatalf("empty referer should pass: %v", err)
	}
	sameSite := httptest.NewRequest("GET", "/i/test.png", nil)
	sameSite.Header.Set("Referer", "https://img.example.com/")
	if err := s.checkHotlink(sameSite); err != nil {
		t.Fatalf("same host referer should pass: %v", err)
	}
	allowed := httptest.NewRequest("GET", "/i/test.png", nil)
	allowed.Header.Set("Referer", "https://posts.blog.test/article")
	if err := s.checkHotlink(allowed); err != nil {
		t.Fatalf("wildcard referer should pass: %v", err)
	}
	blocked := httptest.NewRequest("GET", "/i/test.png", nil)
	blocked.Header.Set("Referer", "https://evil.test/steal")
	if err := s.checkHotlink(blocked); err == nil {
		t.Fatal("disallowed referer should be rejected")
	}
}

func TestRecycleBinAndAlbums(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	album := requestJSON(t, client, server.URL, "albums/create", map[string]string{"name": "Wallpapers"}, cookie, 201)["data"].(map[string]any)
	uploaded := uploadTest(t, server, cookie, "", "", pngBytes(t), 201)["data"].(map[string]any)
	id := uploaded["id"].(string)

	requestJSON(t, client, server.URL, "images/update", map[string]any{
		"id": id, "alt": "hero", "tags": []string{"night", "4k"}, "album_id": album["id"],
	}, cookie, 200)
	filtered := requestJSON(t, client, server.URL, "images/list", map[string]any{"album_id": album["id"], "search": "hero"}, cookie, 200)["data"].(map[string]any)
	if filtered["total"].(float64) != 1 {
		t.Fatalf("expected 1 image in album, got %v", filtered)
	}

	// Soft-delete -> restore -> soft-delete -> auto-purge.
	requestJSON(t, client, server.URL, "images/batch-delete", map[string]any{"ids": []string{id}}, cookie, 200)
	trashed := requestJSON(t, client, server.URL, "images/list", map[string]any{"trashed": true}, cookie, 200)["data"].(map[string]any)
	if trashed["total"].(float64) != 1 {
		t.Fatalf("expected 1 trashed image, got %v", trashed)
	}
	requestJSON(t, client, server.URL, "images/restore", map[string]any{"ids": []string{id}}, cookie, 200)
	resp, err := client.Get(uploaded["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("restored image status=%d", resp.StatusCode)
	}
	requestJSON(t, client, server.URL, "settings", map[string]any{"trash_retention_days": 1, "dedupe_mode": "reuse"}, cookie, 200)
	// Verify SHA-256 reuse mode returns duplicate=true.
	reused := uploadTest(t, server, cookie, "", "", pngBytes(t), 200)["data"].(map[string]any)
	if reused["duplicate"] != true || reused["id"] != id {
		t.Fatalf("expected dedupe reuse, got %v", reused)
	}
	requestJSON(t, client, server.URL, "images/delete", map[string]any{"id": id}, cookie, 200)
	if _, err := s.db.Exec(context.Background(), "UPDATE images SET deleted_at=$1 WHERE id=$2", time.Now().Add(-48*time.Hour), id); err != nil {
		t.Fatal(err)
	}
	s.cleanup(context.Background())
	var count int
	if err := s.db.QueryRow(context.Background(), "SELECT COUNT(*) FROM images WHERE id=$1", id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired trashed image was not physically purged: count=%d err=%v", count, err)
	}
}

func TestStorageUpdateMigrateAndTokenBinding(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	second := requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "Second", "kind": "local", "config": map[string]any{}}, cookie, 201)["data"].(map[string]any)
	requestJSON(t, client, server.URL, "storages/update", map[string]any{"id": second["id"], "name": "Backup", "config": map[string]any{}}, cookie, 200)
	tokenRes := requestJSON(t, client, server.URL, "tokens/create", map[string]any{"name": "Bound", "storage_id": second["id"], "expires_days": 7}, cookie, 201)["data"].(map[string]any)
	uploaded := uploadTest(t, server, nil, tokenRes["token"].(string), "", pngBytes(t), 201)["data"].(map[string]any)
	if uploaded["storage_id"] != second["id"] {
		t.Fatalf("token binding ignored: got %v want %v", uploaded["storage_id"], second["id"])
	}
	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	defaultID := storages[0].(map[string]any)["id"].(string)
	migrated := requestJSON(t, client, server.URL, "storages/migrate", map[string]any{"source_id": second["id"], "target_id": defaultID, "limit": 20}, cookie, 200)["data"].(map[string]any)
	if migrated["migrated"].(float64) != 1 || migrated["remaining"].(float64) != 0 {
		t.Fatalf("unexpected migration result: %v", migrated)
	}
	requestJSON(t, client, server.URL, "storages/delete", map[string]any{"id": second["id"]}, cookie, 200)
}

func TestSkinValidationAndSanitization(t *testing.T) {
	id, name, _, mode, clean, err := validateSkinInput("Ocean-Blue", "海盐蓝", "测试", "light", skinPayload{
		GalleryLayout: "mosaic",
		NavStyle:      "floating",
		ControlShape:  "pill",
		Variables: map[string]string{
			"--bg":        "#eff6ff",
			"--accent":    "#0284c7",
			"--not-valid": "red",
		},
		Wallpaper:        "/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png",
		WallpaperBlur:    99,
		WallpaperOpacity: 40,
		CustomCSS:        ".brand { letter-spacing: 0.02em; }",
	})
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if id != "ocean-blue" || name != "海盐蓝" || mode != "light" {
		t.Fatalf("unexpected metadata: %s %s %s", id, name, mode)
	}
	if clean.GalleryLayout != "mosaic" || clean.NavStyle != "floating" || clean.ControlShape != "pill" {
		t.Fatalf("unexpected structural fields: gallery=%s nav=%s shape=%s", clean.GalleryLayout, clean.NavStyle, clean.ControlShape)
	}
	if _, _, _, _, fallbackClean, err := validateSkinInput("fallback-struct", "默认", "", "light", skinPayload{
		GalleryLayout: "invalid-grid",
		NavStyle:      "invalid-nav",
		ControlShape:  "invalid-shape",
	}); err != nil || fallbackClean.GalleryLayout != "grid" || fallbackClean.NavStyle != "default" || fallbackClean.ControlShape != "default" {
		t.Fatalf("invalid structural values should normalize to defaults, got err=%v clean=%+v", err, fallbackClean)
	}
	if _, ok := clean.Variables["--not-valid"]; ok {
		t.Fatal("unknown token should be stripped")
	}
	if clean.WallpaperBlur != 24 {
		t.Fatalf("expected blur clamped to 24, got %d", clean.WallpaperBlur)
	}
	if _, _, _, _, _, err := validateSkinInput("magazine", "dup", "", "light", skinPayload{}); err == nil {
		t.Fatal("reserved skin ID should be rejected")
	}
	if _, _, _, _, _, err := validateSkinInput("bad-css", "bad", "", "light", skinPayload{CustomCSS: "@import url('https://evil.test/x.css');"}); err == nil {
		t.Fatal("unsafe @import CSS should be rejected")
	}
	if _, _, _, _, _, err := validateSkinInput("bad-wp", "bad", "", "light", skinPayload{Wallpaper: "javascript:alert(1)"}); err == nil {
		t.Fatal("javascript wallpaper URL should be rejected")
	}
	if _, _, _, _, _, err := validateSkinInput("bad-var", "bad", "", "light", skinPayload{Variables: map[string]string{"--bg": "#fff; color:red"}}); err == nil {
		t.Fatal("injected CSS variable value should be rejected")
	}
}

func TestCustomSkinLifecycle(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	saved := requestJSON(t, client, server.URL, "skins/save", map[string]any{
		"id":          "forest-test",
		"name":        "森林绿",
		"description": "护眼皮肤",
		"mode":        "light",
		"variables":   map[string]string{"--bg": "#f2f6f2", "--accent": "#2d6a4f"},
	}, cookie, 200)["data"].(map[string]any)
	if saved["id"] != "forest-test" {
		t.Fatalf("unexpected saved skin: %v", saved)
	}
	list := requestJSON(t, client, server.URL, "skins/list", map[string]any{}, cookie, 200)["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("expected 1 skin, got %d", len(list))
	}
	requestJSON(t, client, server.URL, "skins/delete", map[string]string{"id": "forest-test"}, cookie, 200)
	listAfter := requestJSON(t, client, server.URL, "skins/list", map[string]any{}, cookie, 200)["data"].([]any)
	if len(listAfter) != 0 {
		t.Fatalf("expected 0 skins after delete, got %d", len(listAfter))
	}
}

func makeTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestThemeZipParsingAndSecurity(t *testing.T) {
	// Valid zip wrapped in a single top-level directory (GitHub release style).
	minVal := float64(0)
	maxVal := float64(24)
	manifest, _ := json.Marshal(themeManifest{
		Schema:        "picdock-theme/v2",
		Short:         "aurora-glass",
		Name:          "毛玻璃顶栏",
		Description:   "测试主题包",
		Author:        "tester",
		Version:       "1.0.0",
		Mode:          "light",
		Layout:        "topbar",
		Density:       "spacious",
		Font:          "serif",
		SurfaceStyle:  "glass",
		GalleryLayout: "mosaic",
		NavStyle:      "floating",
		ControlShape:  "pill",
		Wallpaper:     "wallpaper.png",
		Variables:     map[string]string{"--accent": "#6366f1"},
		ConfigSchema: []skinConfigField{
			{Key: "radius", Label: "圆角", Type: "range", CSSVar: "--radius", Unit: "px", Min: &minVal, Max: &maxVal, Default: 12},
		},
		ConfigValues: map[string]any{"radius": 99},
	})
	rawZip := makeTestZip(t, map[string]string{
		"aurora-glass-1.0.0/picdock-theme.json": string(manifest),
		"aurora-glass-1.0.0/theme.css":          ".brand { letter-spacing: 0.01em; }",
		"aurora-glass-1.0.0/preview.png":        "pngdata",
		"aurora-glass-1.0.0/wallpaper.png":      "wpdata",
	})
	pack, err := parseThemeZipBytes(rawZip)
	if err != nil {
		t.Fatalf("expected valid theme zip, got error: %v", err)
	}
	if pack.id != "aurora-glass" || pack.payload.Layout != "topbar" || pack.payload.SurfaceStyle != "glass" {
		t.Fatalf("unexpected parsed pack metadata: %+v", pack.payload)
	}
	if pack.payload.GalleryLayout != "mosaic" || pack.payload.NavStyle != "floating" || pack.payload.ControlShape != "pill" {
		t.Fatalf("unexpected parsed structural metadata: %+v", pack.payload)
	}
	if pack.payload.Preview != "/theme-assets/aurora-glass/preview.png" {
		t.Fatalf("expected auto-detected preview URL, got %s", pack.payload.Preview)
	}
	if pack.payload.Wallpaper != "/theme-assets/aurora-glass/wallpaper.png" {
		t.Fatalf("expected rewritten wallpaper URL, got %s", pack.payload.Wallpaper)
	}
	if pack.payload.ConfigValues["radius"] != float64(24) {
		t.Fatalf("expected config range value clamped to 24, got %v", pack.payload.ConfigValues["radius"])
	}

	// Reject zip-slip traversal.
	if _, err := parseThemeZipBytes(makeTestZip(t, map[string]string{
		"../evil.css": "body{}",
	})); err == nil {
		t.Fatal("expected zip-slip path to be rejected")
	}

	// Reject JavaScript files inside theme archives.
	if _, err := parseThemeZipBytes(makeTestZip(t, map[string]string{
		"picdock-theme.json": string(manifest),
		"inject.js":          "alert(1)",
	})); err == nil {
		t.Fatal("expected .js file inside theme zip to be rejected")
	}

	// Reject unsafe CSS inside theme.css.
	if _, err := parseThemeZipBytes(makeTestZip(t, map[string]string{
		"picdock-theme.json": string(manifest),
		"theme.css":          "@import url('https://evil.example/x.css');",
	})); err == nil {
		t.Fatal("expected unsafe CSS inside theme zip to be rejected")
	}
}

func TestGitHubThemeURLValidation(t *testing.T) {
	if _, err := validateGitHubDownloadURL("https://raw.githubusercontent.com/user/repo/main/theme.json"); err != nil {
		t.Fatalf("expected raw GitHub URL allowed, got %v", err)
	}
	if _, err := validateGitHubDownloadURL("https://github.com/user/repo/releases/download/v1/theme.zip"); err != nil {
		t.Fatalf("expected github.com release URL allowed, got %v", err)
	}
	if _, err := validateGitHubDownloadURL("http://raw.githubusercontent.com/user/repo/main/theme.json"); err == nil {
		t.Fatal("expected non-HTTPS URL to be rejected")
	}
	if _, err := validateGitHubDownloadURL("https://169.254.169.254/latest/meta-data/"); err == nil {
		t.Fatal("expected non-GitHub SSRF host to be rejected")
	}
}

func TestSPAThemeZipAndManifestValidation(t *testing.T) {
	manifestBytes, _ := json.Marshal(spaThemeManifest{
		Name:        "Waterfall Pro",
		Short:       "waterfall-pro",
		Description: "Pluggable SPA gallery theme",
		Version:     "1.2.0",
		Author:      "tester",
		Configuration: spaThemeConfiguration{
			Type: "managed",
			Name: "主题选项",
			Data: []spaThemeConfigItem{
				{Key: "columns", Name: "列数", Type: "select", Options: "2,3,4", Default: "4"},
			},
		},
	})
	rawZip := makeTestZip(t, map[string]string{
		"waterfall-pro-v1.2.0/picdock-spa-theme.json": string(manifestBytes),
		"waterfall-pro-v1.2.0/preview.png":            "png",
		"waterfall-pro-v1.2.0/dist/index.html":        "<!doctype html><html><head><title>Theme</title></head><body><div id='app'></div></body></html>",
		"waterfall-pro-v1.2.0/dist/assets/index.js":   "console.log('ok')",
	})
	pack, err := parseSPAThemeZip(rawZip)
	if err != nil {
		t.Fatalf("expected valid SPA theme zip, got %v", err)
	}
	if pack.manifest.Short != "waterfall-pro" || pack.manifest.Preview != "preview.png" {
		t.Fatalf("unexpected manifest: %+v", pack.manifest)
	}
	if _, ok := pack.files["dist/assets/index.js"]; !ok {
		t.Fatal("expected stripped dist/assets/index.js")
	}

	// Reject reserved short "default".
	badDefault, _ := json.Marshal(spaThemeManifest{Name: "Bad", Short: "default"})
	if _, err := parseSPAThemeZip(makeTestZip(t, map[string]string{
		"picdock-spa-theme.json": string(badDefault),
		"dist/index.html":        "<html></html>",
	})); err == nil {
		t.Fatal("expected reserved default short to be rejected")
	}

	// Reject missing dist/index.html.
	if _, err := parseSPAThemeZip(makeTestZip(t, map[string]string{
		"picdock-spa-theme.json": string(manifestBytes),
	})); err == nil {
		t.Fatal("expected missing dist/index.html to be rejected")
	}

	// Reject disallowed server-side extension (.php).
	if _, err := parseSPAThemeZip(makeTestZip(t, map[string]string{
		"picdock-spa-theme.json": string(manifestBytes),
		"dist/index.html":        "<html></html>",
		"dist/shell.php":         "<?php echo 1;",
	})); err == nil {
		t.Fatal("expected .php file to be rejected")
	}

	// Reject unsafe redirect target.
	badRedirect := spaThemeManifest{
		Name:          "Evil",
		Short:         "evil-redir",
		Configuration: spaThemeConfiguration{Type: "redirect", Data: "https://evil.example/"},
	}
	if err := validateSPAManifest(&badRedirect, false); err == nil {
		t.Fatal("expected external redirect target to be rejected")
	}
}

func TestPublicSPAInjection(t *testing.T) {
	html := `<!doctype html><html><head><title>Old Title</title></head><body><div id="app"></div></body></html>`
	out := injectPublicSPAHTML(html, serverSettings{
		PublicGalleryTitle:    `我的 <画廊>`,
		PublicGallerySubtitle: "sub</script><script>alert(1)</script>",
		PublicGalleryScope:    "albums",
		ActivePublicTheme:     "default",
		PublicCustomHead:      `<meta name="x-test" content="1">`,
		PublicCustomBody:      `<!-- footer -->`,
	}, map[string]any{"columns": "4"})
	if !strings.Contains(out, "<title>我的 &lt;画廊&gt;</title>") {
		t.Fatalf("expected escaped title, got %s", out)
	}
	if strings.Contains(out, `sub</script>`) {
		t.Fatalf("expected </script> to be escaped in JSON payload, got %s", out)
	}
	if !strings.Contains(out, `window.__PICDOCK_THEME_CONFIG__={"columns":"4"}`) {
		t.Fatalf("expected theme config injected, got %s", out)
	}
	if !strings.Contains(out, `<meta name="x-test" content="1">`) || !strings.Contains(out, `<!-- footer -->`) {
		t.Fatalf("expected custom head/body injected, got %s", out)
	}
}

func TestEmbeddedGuideAssets(t *testing.T) {
	srv := &Server{cfg: Config{PublicURL: "https://img.example.com"}}
	// Test PicGo plugin zip download.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/guide/picgo-plugin", nil)
	if err := srv.downloadPicGoPlugin(rec, req); err != nil {
		t.Fatalf("downloadPicGoPlugin failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid plugin zip: %v", err)
	}
	found := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		found[f.Name] = string(b)
	}
	if found["picgo-plugin-picdock/package.json"] == "" || found["picgo-plugin-picdock/index.js"] == "" {
		t.Fatalf("missing plugin files in zip: %v", found)
	}
	if !strings.Contains(found["picgo-plugin-picdock/README.txt"], "https://img.example.com") {
		t.Fatalf("expected PUBLIC_URL pre-filled in README.txt, got: %s", found["picgo-plugin-picdock/README.txt"])
	}

	// Test embedded theme docs (zh & en).
	for _, lang := range []string{"zh", "en"} {
		docRec := httptest.NewRecorder()
		docReq := httptest.NewRequest("GET", "/api/docs/theme-development?lang="+lang, nil)
		if err := srv.serveThemeDocs(docRec, docReq); err != nil {
			t.Fatalf("serveThemeDocs(%s) failed: %v", lang, err)
		}
		if !strings.Contains(docRec.Body.String(), "picdock-spa-theme.json") {
			t.Fatalf("expected manifest docs in lang=%s", lang)
		}
	}
}

func TestStorageQuotaGuardBlocksSecondUpload(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	storage := storages[0].(map[string]any)
	storageID := storage["id"].(string)

	requestJSON(t, client, server.URL, "storages/update", map[string]any{
		"id":   storageID,
		"name": "Local",
		"config": map[string]any{
			"quota_enabled":              true,
			"max_storage_bytes":          1024 * 1024,
			"max_monthly_upload_objects": 1,
		},
	}, cookie, 200)

	data := pngBytes(t)
	uploadTest(t, server, cookie, "", storageID, data, 201)
	uploadTest(t, server, cookie, "", storageID, data, 413)

	storages = requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	quota := storages[0].(map[string]any)
	if quota["quota_monthly_objects"].(float64) != 1 {
		t.Fatalf("monthly quota usage = %v, want 1", quota["quota_monthly_objects"])
	}
	if _, ok := quota["quota_stored_bytes"].(float64); !ok {
		t.Fatalf("quota stored bytes missing: %v", quota["quota_stored_bytes"])
	}
}

func TestStorageQuotaFailoverUsesPriorityOrder(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)

	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	primaryID := storages[0].(map[string]any)["id"].(string)

	// Cap primary storage at 1 object with priority 1.
	requestJSON(t, client, server.URL, "storages/update", map[string]any{
		"id":       primaryID,
		"name":     "Local",
		"priority": 1,
		"config": map[string]any{
			"quota_enabled":              true,
			"max_storage_bytes":          1024 * 1024,
			"max_monthly_upload_objects": 1,
		},
	}, cookie, 200)

	// Add two backup storages with different priorities (lower number = higher priority).
	backupLowID := requestJSON(t, client, server.URL, "storages/create", map[string]any{
		"name":     "Backup-Low",
		"kind":     "local",
		"priority": 20,
		"config":   map[string]any{},
	}, cookie, 201)["data"].(map[string]any)["id"].(string)

	backupHighID := requestJSON(t, client, server.URL, "storages/create", map[string]any{
		"name":     "Backup-High",
		"kind":     "local",
		"priority": 5,
		"config":   map[string]any{},
	}, cookie, 201)["data"].(map[string]any)["id"].(string)

	// Enable automatic quota failover.
	requestJSON(t, client, server.URL, "settings", map[string]any{
		"storage_quota_failover": true,
	}, cookie, 200)

	data := pngBytes(t)
	first := uploadTest(t, server, cookie, "", primaryID, data, 201)["data"].(map[string]any)
	if first["storage_id"].(string) != primaryID {
		t.Fatalf("first upload storage_id=%v want=%s", first["storage_id"], primaryID)
	}

	second := uploadTest(t, server, cookie, "", primaryID, data, 201)["data"].(map[string]any)
	if second["storage_id"].(string) != backupHighID {
		t.Fatalf("failover storage_id=%v want=%s (not %s)", second["storage_id"], backupHighID, backupLowID)
	}
	if second["failover"] != true {
		t.Fatalf("expected failover=true, got %v", second["failover"])
	}

	// Quick inline priority update should reorder failover without sending full config.
	requestJSON(t, client, server.URL, "storages/priority", map[string]any{
		"id":       backupLowID,
		"priority": 1,
	}, cookie, 200)
	third := uploadTest(t, server, cookie, "", primaryID, data, 201)["data"].(map[string]any)
	if third["storage_id"].(string) != backupLowID {
		t.Fatalf("after priority update failover storage_id=%v want=%s", third["storage_id"], backupLowID)
	}

	// Default storage must stay first in storages/list even with a larger priority number.
	requestJSON(t, client, server.URL, "storages/priority", map[string]any{
		"id":       primaryID,
		"priority": 50,
	}, cookie, 200)
	listed := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	if len(listed) != 3 {
		t.Fatalf("storages/list len=%d want=3", len(listed))
	}
	gotOrder := []string{
		listed[0].(map[string]any)["id"].(string),
		listed[1].(map[string]any)["id"].(string),
		listed[2].(map[string]any)["id"].(string),
	}
	wantOrder := []string{primaryID, backupLowID, backupHighID}
	if gotOrder[0] != wantOrder[0] || gotOrder[1] != wantOrder[1] || gotOrder[2] != wantOrder[2] {
		t.Fatalf("storages/list order=%v want=%v", gotOrder, wantOrder)
	}
}

func TestCompactStorageHistoryEndpoint(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)

	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	localID := storages[0].(map[string]any)["id"].(string)
	requestJSON(t, client, server.URL, "storages/compact-history", map[string]any{"id": localID}, cookie, 400)

	var mu sync.Mutex
	headSHA := "old-sha"
	parents := []string{"parent-sha"}
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/pics/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/pics/git/commits/"+headSHA:
			ps := make([]map[string]string, 0, len(parents))
			for _, p := range parents {
				ps = append(ps, map[string]string{"sha": p})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":     headSHA,
				"tree":    map[string]string{"sha": "tree-abc"},
				"parents": ps,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/commits":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "new-sha"})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/pics/git/refs/heads/main":
			headSHA = "new-sha"
			parents = nil
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	ghID := requestJSON(t, client, server.URL, "storages/create", map[string]any{
		"name": "GH Backup",
		"kind": "github",
		"config": map[string]any{
			"endpoint":   ghSrv.URL,
			"bucket":     "alice/pics",
			"region":     "main",
			"secret_key": "ghp_testtoken",
		},
	}, cookie, 201)["data"].(map[string]any)["id"].(string)

	first := requestJSON(t, client, server.URL, "storages/compact-history", map[string]any{"id": ghID}, cookie, 200)["data"].(map[string]any)
	if first["already_compact"] != false || first["new_sha"] != "new-sha" {
		t.Fatalf("unexpected first compact response: %v", first)
	}
	second := requestJSON(t, client, server.URL, "storages/compact-history", map[string]any{"id": ghID}, cookie, 200)["data"].(map[string]any)
	if second["already_compact"] != true || second["new_sha"] != "new-sha" {
		t.Fatalf("unexpected second compact response: %v", second)
	}
}

func uniquePNG(t *testing.T, mark byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	img.Set(0, 0, color.RGBA{R: mark, G: mark / 2, B: 255 - mark, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestListImagesPageSize(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	for i := 1; i <= 5; i++ {
		uploadTest(t, server, cookie, "", "", uniquePNG(t, byte(i*20)), 201)
	}

	listed := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1}, cookie, 200)["data"].(map[string]any)
	if listed["page_size"].(float64) != 24 {
		t.Fatalf("default page_size=%v", listed["page_size"])
	}
	if listed["total"].(float64) != 5 || len(listed["items"].([]any)) != 5 {
		t.Fatalf("expected 5 images on the default page, got %v", listed)
	}

	page1 := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1, "page_size": 2}, cookie, 200)["data"].(map[string]any)
	if page1["page_size"].(float64) != 2 || len(page1["items"].([]any)) != 2 || page1["total"].(float64) != 5 {
		t.Fatalf("page_size=2 first page: %v", page1)
	}
	page3 := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 3, "page_size": 2}, cookie, 200)["data"].(map[string]any)
	if len(page3["items"].([]any)) != 1 {
		t.Fatalf("page_size=2 last page: %v", page3)
	}

	clampedLow := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1, "page_size": -4}, cookie, 200)["data"].(map[string]any)
	if clampedLow["page_size"].(float64) != 1 || len(clampedLow["items"].([]any)) != 1 {
		t.Fatalf("negative page_size should clamp to 1, got %v", clampedLow)
	}
	clampedHigh := requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1, "page_size": 250}, cookie, 200)["data"].(map[string]any)
	if clampedHigh["page_size"].(float64) != 100 || len(clampedHigh["items"].([]any)) != 5 {
		t.Fatalf("oversized page_size should clamp to 100, got %v", clampedHigh)
	}
}
