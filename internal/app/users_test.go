package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func loginAs(t *testing.T, server *httptest.Server, username, password string) *http.Cookie {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{"username": username, "password": password})
	resp, err := http.Post(server.URL+"/api/login", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("login %s failed: %d", username, resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "picdock_session" {
			return c
		}
	}
	t.Fatal("missing session cookie")
	return nil
}

func TestCreateUserPermissionDenialAndLastAdmin(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	adminCookie := loginTest(t, server)

	created := requestJSON(t, client, server.URL, "users/create", map[string]any{
		"username":    "editor",
		"password":    "editor-password",
		"role":        "user",
		"permissions": []string{"images", "upload"},
	}, adminCookie, 201)
	data, _ := created["data"].(map[string]any)
	if data["username"] != "editor" || data["role"] != "user" {
		t.Fatalf("unexpected created user: %v", created)
	}

	listed := requestJSON(t, client, server.URL, "users/list", map[string]any{}, adminCookie, 200)
	users, _ := listed["data"].([]any)
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %v", listed)
	}

	editorCookie := loginAs(t, server, "editor", "editor-password")
	session := requestJSON(t, client, server.URL, "session", map[string]any{}, editorCookie, 200)
	sessData, _ := session["data"].(map[string]any)
	if sessData["username"] != "editor" || sessData["role"] != "user" {
		t.Fatalf("unexpected session: %v", session)
	}

	requestJSON(t, client, server.URL, "images/list", map[string]any{"page": 1}, editorCookie, 200)
	requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "Nope", "kind": "local", "config": map[string]any{}}, editorCookie, 403)
	requestJSON(t, client, server.URL, "tokens/list", map[string]any{}, editorCookie, 403)
	requestJSON(t, client, server.URL, "users/list", map[string]any{}, editorCookie, 403)
	requestJSON(t, client, server.URL, "settings", map[string]any{"dedupe_mode": "reuse"}, editorCookie, 403)
	requestJSON(t, client, server.URL, "settings", map[string]any{}, editorCookie, 200)

	requestJSON(t, client, server.URL, "users/enabled", map[string]any{"username": "admin", "enabled": false}, adminCookie, 400)
	requestJSON(t, client, server.URL, "users/delete", map[string]any{"username": "admin"}, adminCookie, 400)
	requestJSON(t, client, server.URL, "users/permissions", map[string]any{"username": "admin", "role": "user", "permissions": []string{"images"}}, adminCookie, 400)

	requestJSON(t, client, server.URL, "users/create", map[string]any{
		"username": "second-admin",
		"password": "second-admin-pw",
		"role":     "admin",
	}, adminCookie, 201)
	requestJSON(t, client, server.URL, "users/enabled", map[string]any{"username": "admin", "enabled": false}, adminCookie, 200)
	secondCookie := loginAs(t, server, "second-admin", "second-admin-pw")
	requestJSON(t, client, server.URL, "users/enabled", map[string]any{"username": "second-admin", "enabled": false}, secondCookie, 400)
}

func TestDisabledUserCannotLogin(t *testing.T) {
	_, server := testServer(t)
	client := server.Client()
	adminCookie := loginTest(t, server)
	requestJSON(t, client, server.URL, "users/create", map[string]any{
		"username":    "tempuser",
		"password":    "tempuser-password",
		"permissions": []string{"upload"},
	}, adminCookie, 201)
	requestJSON(t, client, server.URL, "users/enabled", map[string]any{"username": "tempuser", "enabled": false}, adminCookie, 200)
	payload := `{"username":"tempuser","password":"tempuser-password"}`
	resp, err := http.Post(server.URL+"/api/login", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("disabled login status=%d", resp.StatusCode)
	}
}

func TestSchemaMigrationPreservesBootstrapAdmin(t *testing.T) {
	dsn := getenvTestDB(t)
	ctx := context.Background()
	base, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "mig_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = base.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		base.Exec(ctx, "DROP SCHEMA "+schemaName+" CASCADE")
		base.Close()
	})
	databaseURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := databaseURL.Query()
	query.Set("search_path", schemaName)
	databaseURL.RawQuery = query.Encode()
	legacy, err := pgxpool.New(ctx, databaseURL.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.Exec(ctx, `
		CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY);
		CREATE TABLE admins (username TEXT PRIMARY KEY, password_hash TEXT NOT NULL);
		INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10),(11),(12),(13);
	`); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("legacy-admin-password"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.Exec(ctx, "INSERT INTO admins(username,password_hash) VALUES ('legacy-admin',$1)", string(hash)); err != nil {
		t.Fatal(err)
	}
	legacy.Close()

	cfg := Config{
		DatabaseURL:    databaseURL.String(),
		PublicURL:      "http://localhost",
		UploadDir:      t.TempDir(),
		AdminUser:      "admin",
		AdminPassword:  "test-admin-password",
		EncryptionKey:  bytes.Repeat([]byte{1}, 32),
		MaxUploadBytes: 1024 * 1024,
	}
	s, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var role string
	var enabled bool
	var username string
	if err := s.db.QueryRow(ctx, "SELECT username, role, enabled FROM admins WHERE username='legacy-admin'").Scan(&username, &role, &enabled); err != nil {
		t.Fatal(err)
	}
	if username != "legacy-admin" || role != "admin" || !enabled {
		t.Fatalf("legacy admin not preserved: %s %s %v", username, role, enabled)
	}
	var count int
	if err := s.db.QueryRow(ctx, "SELECT COUNT(*) FROM admins").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("bootstrap should not replace existing admin, count=%d", count)
	}

	server := httptest.NewServer(s.Routes())
	defer server.Close()
	s.cfg.PublicURL = server.URL
	loginAs(t, server, "legacy-admin", "legacy-admin-password")
}

func getenvTestDB(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	return dsn
}
