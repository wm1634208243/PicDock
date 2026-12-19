package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestGitConfigValidation(t *testing.T) {
	for _, kind := range []string{"github", "gitee"} {
		if err := Validate(kind, Config{Bucket: "owner/repo", Region: "main", SecretKey: "tok"}); err != nil {
			t.Fatalf("%s valid config failed: %v", kind, err)
		}
		if err := Validate(kind, Config{Bucket: "only-one-part", SecretKey: "tok"}); err == nil {
			t.Fatalf("%s should reject repo without slash", kind)
		}
		if err := Validate(kind, Config{Bucket: "owner/../evil", SecretKey: "tok"}); err == nil {
			t.Fatalf("%s should reject traversal repo", kind)
		}
		if err := Validate(kind, Config{Bucket: "owner/repo", SecretKey: ""}); err == nil {
			t.Fatalf("%s should reject missing token", kind)
		}
		if err := Validate(kind, Config{Bucket: "owner/repo", Region: "bad..branch", SecretKey: "tok"}); err == nil {
			t.Fatalf("%s should reject invalid branch", kind)
		}
		if err := Validate(kind, Config{Bucket: "owner/repo", SecretKey: "tok", Endpoint: "https://api.example.com/v1"}); err == nil {
			t.Fatalf("%s should reject endpoint with path", kind)
		}
	}
}

func TestGitHubStorageLifecycleAndConflictRetry(t *testing.T) {
	type fileRec struct {
		sha  string
		data []byte
	}
	var mu sync.Mutex
	files := map[string]fileRec{}
	conflicts := 0
	var lastAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuth = r.Header.Get("Authorization")
		if r.Header.Get("X-GitHub-Api-Version") == "" {
			http.Error(w, "missing version header", http.StatusBadRequest)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/repos/alice/pics/contents/")
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			rec, ok := files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if r.Header.Get("Accept") == "application/vnd.github.raw+json" {
				_, _ = w.Write(rec.data)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": rec.sha, "type": "file"})
		case http.MethodPut:
			var body struct {
				Content string `json:"content"`
				SHA     string `json:"sha"`
				Branch  string `json:"branch"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.Branch != "img-branch" {
				http.Error(w, "wrong branch", http.StatusBadRequest)
				return
			}
			if conflicts == 0 {
				conflicts++
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "sha mismatch"})
				return
			}
			raw, err := base64.StdEncoding.DecodeString(body.Content)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			files[path] = fileRec{sha: "sha-" + path, data: raw}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"sha": "sha-" + path}})
		case http.MethodDelete:
			var body struct {
				SHA    string `json:"sha"`
				Branch string `json:"branch"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			rec, ok := files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if body.SHA != rec.sha || body.Branch != "img-branch" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			delete(files, path)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	b, err := New("github", "", Config{
		Endpoint:  srv.URL,
		Bucket:    "alice/pics",
		Region:    "img-branch",
		Prefix:    "album",
		SecretKey: "ghp_testtoken",
		PublicURL: "https://cdn.jsdelivr.net/gh/alice/pics@img-branch",
	})
	if err != nil {
		t.Fatal(err)
	}
	lifecycle(t, b)
	if lastAuth != "Bearer ghp_testtoken" {
		t.Fatalf("unexpected auth header: %q", lastAuth)
	}
	if conflicts != 1 {
		t.Fatalf("expected 1 retried conflict, got %d", conflicts)
	}
	if err := b.Delete(context.Background(), "missing.png"); err != nil {
		t.Fatalf("delete missing should be idempotent, got: %v", err)
	}
	if _, err := b.Open(context.Background(), "missing.png"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist for missing file, got: %v", err)
	}
	if got := b.PublicURL("2026/test.png"); got != "https://cdn.jsdelivr.net/gh/alice/pics@img-branch/album/2026/test.png" {
		t.Fatalf("unexpected public URL: %s", got)
	}
}

func TestGiteeStorageLifecycle(t *testing.T) {
	type fileRec struct {
		sha  string
		data []byte
	}
	var mu sync.Mutex
	files := map[string]fileRec{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/")
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			if r.Header.Get("Authorization") != "Bearer gitee_tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			rec, ok := files[path]
			if !ok {
				// Gitee returns [] with HTTP 200 when a path does not exist.
				_, _ = w.Write([]byte("[]"))
				return
			}
			encoded := base64.StdEncoding.EncodeToString(rec.data)
			// Wrap with newline to mimic Gitee base64 formatting.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":      rec.sha,
				"encoding": "base64",
				"content":  encoded + "\n",
			})
		case http.MethodPost, http.MethodPut:
			var body struct {
				AccessToken string `json:"access_token"`
				Content     string `json:"content"`
				Branch      string `json:"branch"`
				SHA         string `json:"sha"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.AccessToken != "gitee_tok" || body.Branch != "main" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, exists := files[path]
			if r.Method == http.MethodPost && exists {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if r.Method == http.MethodPut && (!exists || body.SHA != files[path].sha) {
				w.WriteHeader(http.StatusConflict)
				return
			}
			raw, err := base64.StdEncoding.DecodeString(body.Content)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			files[path] = fileRec{sha: "gitee-sha-1", data: raw}
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			var body struct {
				AccessToken string `json:"access_token"`
				SHA         string `json:"sha"`
				Branch      string `json:"branch"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			rec, ok := files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if body.AccessToken != "gitee_tok" || body.SHA != rec.sha || body.Branch != "main" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			delete(files, path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	b, err := New("gitee", "", Config{
		Endpoint:  srv.URL,
		Bucket:    "bob/img",
		SecretKey: "gitee_tok",
	})
	if err != nil {
		t.Fatal(err)
	}
	lifecycle(t, b)

	// Verify update via PUT when file already exists.
	ctx := context.Background()
	if err := b.Put(ctx, "overwrite.png", bytes.NewReader([]byte("v1")), 2, "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(ctx, "overwrite.png", bytes.NewReader([]byte("v2")), 2, "image/png"); err != nil {
		t.Fatal(err)
	}
	rc, err := b.Open(ctx, "overwrite.png")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != "v2" {
		t.Fatalf("expected updated content v2, got %q", got)
	}
	if pub := b.PublicURL("overwrite.png"); pub != "" {
		t.Fatalf("empty PublicURL should stay empty for proxy mode, got %q", pub)
	}
}
