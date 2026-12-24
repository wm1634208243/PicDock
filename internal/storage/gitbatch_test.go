package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestGitHubBatchCommit(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	blobs := map[string][]byte{}
	headSHA := "commit-head"
	treeSHA := "tree-head"
	blobCreates := 0
	treeCreates := 0
	commitCreates := 0
	refUpdates := 0
	contentsPuts := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-GitHub-Api-Version") == "" {
			http.Error(w, "missing version header", http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/blobs":
			blobCreates++
			var body struct {
				Content  string `json:"content"`
				Encoding string `json:"encoding"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			raw, err := base64.StdEncoding.DecodeString(body.Content)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			sha := "blob-" + string(raw)
			blobs[sha] = raw
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/pics/git/ref/heads/img-branch":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/pics/git/commits/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":  strings.TrimPrefix(r.URL.Path, "/repos/alice/pics/git/commits/"),
				"tree": map[string]string{"sha": treeSHA},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/trees":
			treeCreates++
			var body struct {
				BaseTree string `json:"base_tree"`
				Tree     []struct {
					Path string `json:"path"`
					SHA  string `json:"sha"`
				} `json:"tree"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.BaseTree != treeSHA {
				http.Error(w, "wrong base tree", http.StatusConflict)
				return
			}
			if len(body.Tree) != 3 {
				t.Errorf("expected 3 tree entries, got %d", len(body.Tree))
			}
			for _, entry := range body.Tree {
				data, ok := blobs[entry.SHA]
				if !ok {
					http.Error(w, "missing blob", http.StatusBadRequest)
					return
				}
				files[entry.Path] = data
			}
			treeSHA = "tree-batch"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": treeSHA})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/commits":
			commitCreates++
			var body struct {
				Tree    string   `json:"tree"`
				Parents []string `json:"parents"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.Tree != "tree-batch" || len(body.Parents) != 1 || body.Parents[0] != headSHA {
				t.Errorf("unexpected commit body: %+v head=%s", body, headSHA)
			}
			headSHA = "commit-batch"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": headSHA})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/pics/git/refs/heads/img-branch":
			refUpdates++
			var body struct {
				SHA   string `json:"sha"`
				Force bool   `json:"force"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.Force {
				t.Error("batch ref update must not force")
			}
			if body.SHA != headSHA {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "Update is not a fast forward"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		case strings.HasPrefix(r.URL.Path, "/repos/alice/pics/contents/"):
			path := strings.TrimPrefix(r.URL.Path, "/repos/alice/pics/contents/")
			if r.Method == http.MethodPut || r.Method == http.MethodPost {
				contentsPuts++
				http.Error(w, "batch path should not use contents API", http.StatusInternalServerError)
				return
			}
			data, ok := files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if r.Header.Get("Accept") == "application/vnd.github.raw+json" {
				_, _ = w.Write(data)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "sha-" + path, "type": "file"})
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("github", "", Config{
		Endpoint:  srv.URL,
		Bucket:    "alice/pics",
		Region:    "img-branch",
		Prefix:    "album",
		SecretKey: "ghp_testtoken",
	})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "a.png", Data: []byte("aaa"), Size: 3},
		{Key: "b.png", Data: []byte("bbb"), Size: 3},
		{Key: "c.png", Data: []byte("ccc"), Size: 3},
	})
	if len(failed) != 0 {
		t.Fatalf("unexpected batch failures: %v", failed)
	}
	if blobCreates != 3 || treeCreates != 1 || commitCreates != 1 || refUpdates != 1 {
		t.Fatalf("expected 3 blobs and 1 tree/commit/ref, got blobs=%d trees=%d commits=%d refs=%d", blobCreates, treeCreates, commitCreates, refUpdates)
	}
	if contentsPuts != 0 {
		t.Fatalf("batch commit used contents API %d times", contentsPuts)
	}
	for _, key := range []string{"a.png", "b.png", "c.png"} {
		rc, err := b.Open(context.Background(), key)
		if err != nil {
			t.Fatalf("open %s: %v", key, err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if string(got) != strings.Repeat(string(key[0]), 3) {
			t.Fatalf("content mismatch for %s: %q", key, got)
		}
	}
}

func TestGitHubBatchCommitRetriesMovedHead(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{"album/keep.png": []byte("keep")}
	blobs := map[string][]byte{}
	headSHA := "commit-head"
	treeSHA := "tree-head"
	refUpdates := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/blobs":
			var body struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := base64.StdEncoding.DecodeString(body.Content)
			sha := "blob-" + string(raw)
			blobs[sha] = raw
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/pics/git/ref/heads/img-branch":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/pics/git/commits/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":  strings.TrimPrefix(r.URL.Path, "/repos/alice/pics/git/commits/"),
				"tree": map[string]string{"sha": treeSHA},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/trees":
			var body struct {
				BaseTree string `json:"base_tree"`
				Tree     []struct {
					Path string `json:"path"`
					SHA  string `json:"sha"`
				} `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.BaseTree != treeSHA {
				http.Error(w, "stale base tree", http.StatusConflict)
				return
			}
			for _, entry := range body.Tree {
				files[entry.Path] = blobs[entry.SHA]
			}
			treeSHA = "tree-" + headSHA
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": treeSHA})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/commits":
			var body struct {
				Parents []string `json:"parents"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Parents) != 1 || body.Parents[0] != headSHA {
				w.WriteHeader(http.StatusConflict)
				return
			}
			headSHA = "commit-next"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": headSHA})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/pics/git/refs/heads/img-branch":
			refUpdates++
			if refUpdates == 1 {
				// Another writer moved the branch while this batch was building a commit.
				headSHA = "commit-moved"
				treeSHA = "tree-moved"
				files["album/other.png"] = []byte("other")
				w.WriteHeader(http.StatusUnprocessableEntity)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "Update is not a fast forward"})
				return
			}
			var body struct {
				SHA string `json:"sha"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.SHA != headSHA {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/pics/contents/"):
			path := strings.TrimPrefix(r.URL.Path, "/repos/alice/pics/contents/")
			data, ok := files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(data)
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("github", "", Config{
		Endpoint:  srv.URL,
		Bucket:    "alice/pics",
		Region:    "img-branch",
		Prefix:    "album",
		SecretKey: "ghp_testtoken",
	})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "one.png", Data: []byte("one"), Size: 3},
		{Key: "two.png", Data: []byte("two"), Size: 3},
	})
	if len(failed) != 0 {
		t.Fatalf("moved head should retry, got %v", failed)
	}
	if refUpdates != 2 {
		t.Fatalf("expected 1 conflict and 1 successful ref update, got %d", refUpdates)
	}
	for key, want := range map[string]string{"one.png": "one", "two.png": "two", "keep.png": "keep", "other.png": "other"} {
		rc, err := b.Open(context.Background(), key)
		if err != nil {
			t.Fatalf("open %s: %v", key, err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestGitHubBatchCommitSkipsOversizedFile(t *testing.T) {
	var mu sync.Mutex
	committed := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/blobs":
			var body struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := base64.StdEncoding.DecodeString(body.Content)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "blob-" + string(raw)})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/pics/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "commit-head"}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/pics/git/commits/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"tree": map[string]string{"sha": "tree-head"}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/trees":
			var body struct {
				Tree []struct {
					Path string `json:"path"`
				} `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Tree) != 2 {
				t.Errorf("oversized file should be omitted, got %d entries", len(body.Tree))
			}
			for _, entry := range body.Tree {
				committed[entry.Path] = true
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "tree-batch"})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/pics/git/commits":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "commit-batch"})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/pics/git/refs/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "commit-batch"}})
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("github", "", Config{Endpoint: srv.URL, Bucket: "alice/pics", SecretKey: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "ok-a.png", Data: []byte("a"), Size: 1},
		{Key: "huge.png", Data: []byte("x"), Size: maxGitHubFileSize + 1},
		{Key: "ok-b.png", Data: []byte("b"), Size: 1},
	})
	if failed["huge.png"] == nil {
		t.Fatal("expected oversized file to fail")
	}
	if failed["ok-a.png"] != nil || failed["ok-b.png"] != nil {
		t.Fatalf("successful files should not fail: %v", failed)
	}
	if !committed["ok-a.png"] || !committed["ok-b.png"] || committed["huge.png"] {
		t.Fatalf("unexpected committed paths: %v", committed)
	}
}

func TestGiteeBatchCommit(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	headSHA := "gitee-head"
	commitPosts := 0
	contentsWrites := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v5/repos/bob/img/branches/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "main", "commit": map[string]string{"sha": headSHA}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/"):
			path := strings.TrimPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/")
			data, ok := files[path]
			if !ok {
				_, _ = w.Write([]byte("[]"))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":      "sha-" + path,
				"encoding": "base64",
				"content":  base64.StdEncoding.EncodeToString(data),
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v5/repos/bob/img/commits":
			commitPosts++
			var body struct {
				AccessToken string `json:"access_token"`
				Branch      string `json:"branch"`
				StartBranch string `json:"start_branch"`
				Actions     []struct {
					Action   string `json:"action"`
					Path     string `json:"path"`
					Content  string `json:"content"`
					Encoding string `json:"encoding"`
				} `json:"actions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.AccessToken != "gitee_tok" || body.Branch != "main" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if body.StartBranch != headSHA {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "conflict: branch head changed"})
				return
			}
			if len(body.Actions) != 3 {
				t.Errorf("expected 3 actions in one commit, got %d", len(body.Actions))
			}
			for _, action := range body.Actions {
				if action.Action != "create" || action.Encoding != "base64" {
					t.Errorf("unexpected action: %+v", action)
				}
				raw, err := base64.StdEncoding.DecodeString(action.Content)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				files[action.Path] = raw
			}
			headSHA = "gitee-batch"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": headSHA})
		case (r.Method == http.MethodPost || r.Method == http.MethodPut) && strings.Contains(r.URL.Path, "/contents/"):
			contentsWrites++
			http.Error(w, "batch path should not use contents API", http.StatusInternalServerError)
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("gitee", "", Config{Endpoint: srv.URL, Bucket: "bob/img", SecretKey: "gitee_tok"})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "a.png", Data: []byte("aaa"), Size: 3},
		{Key: "b.png", Data: []byte("bbb"), Size: 3},
		{Key: "c.png", Data: []byte("ccc"), Size: 3},
	})
	if len(failed) != 0 {
		t.Fatalf("unexpected batch failures: %v", failed)
	}
	if commitPosts != 1 {
		t.Fatalf("expected 1 Gitee batch commit, got %d", commitPosts)
	}
	if contentsWrites != 0 {
		t.Fatalf("Gitee batch used contents writes %d times", contentsWrites)
	}
	for _, key := range []string{"a.png", "b.png", "c.png"} {
		rc, err := b.Open(context.Background(), key)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if !bytes.Equal(got, []byte(strings.Repeat(string(key[0]), 3))) {
			t.Fatalf("content mismatch for %s: %q", key, got)
		}
	}
}

func TestGiteeBatchCommitRetriesMovedHead(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	headSHA := "gitee-head"
	commitPosts := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v5/repos/bob/img/branches/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": headSHA})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/"):
			path := strings.TrimPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/")
			data, ok := files[path]
			if !ok {
				_, _ = w.Write([]byte("[]"))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":      "sha-" + path,
				"encoding": "base64",
				"content":  base64.StdEncoding.EncodeToString(data),
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v5/repos/bob/img/commits":
			commitPosts++
			var body struct {
				StartBranch string `json:"start_branch"`
				Actions     []struct {
					Path    string `json:"path"`
					Content string `json:"content"`
				} `json:"actions"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if commitPosts == 1 {
				headSHA = "gitee-moved"
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "conflict: branch head changed"})
				return
			}
			if body.StartBranch != headSHA {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "conflict: stale start_branch"})
				return
			}
			for _, action := range body.Actions {
				raw, _ := base64.StdEncoding.DecodeString(action.Content)
				files[action.Path] = raw
			}
			headSHA = "gitee-batch"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": headSHA})
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("gitee", "", Config{Endpoint: srv.URL, Bucket: "bob/img", SecretKey: "gitee_tok"})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "one.png", Data: []byte("one"), Size: 3},
		{Key: "two.png", Data: []byte("two"), Size: 3},
	})
	if len(failed) != 0 {
		t.Fatalf("moved head should retry, got %v", failed)
	}
	if commitPosts != 2 {
		t.Fatalf("expected conflict retry, got %d commit posts", commitPosts)
	}
	rc, err := b.Open(context.Background(), "one.png")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != "one" {
		t.Fatalf("got %q", got)
	}
}

func TestGiteeBatchCommitSkipsOversizedFile(t *testing.T) {
	var mu sync.Mutex
	var actionPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v5/repos/bob/img/branches/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "head"}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/"):
			_, _ = w.Write([]byte("[]"))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v5/repos/bob/img/commits":
			var body struct {
				Actions []struct {
					Path string `json:"path"`
				} `json:"actions"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			for _, action := range body.Actions {
				actionPaths = append(actionPaths, action.Path)
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "batch"})
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("gitee", "", Config{Endpoint: srv.URL, Bucket: "bob/img", SecretKey: "gitee_tok"})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "ok.png", Data: []byte("ok"), Size: 2},
		{Key: "huge.png", Data: []byte("x"), Size: maxGiteeFileSize + 1},
	})
	if failed["huge.png"] == nil {
		t.Fatal("expected oversized Gitee file to fail")
	}
	if failed["ok.png"] != nil {
		t.Fatalf("ok file failed: %v", failed["ok.png"])
	}
	if len(actionPaths) != 1 || actionPaths[0] != "ok.png" {
		t.Fatalf("oversized file should be omitted from the commit, got %v", actionPaths)
	}
}

func TestGiteeBatchCommitFailsTogetherOnAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v5/repos/bob/img/branches/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "head"}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v5/repos/bob/img/contents/"):
			_, _ = w.Write([]byte("[]"))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v5/repos/bob/img/commits":
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "payload too large"})
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := New("gitee", "", Config{Endpoint: srv.URL, Bucket: "bob/img", SecretKey: "gitee_tok"})
	if err != nil {
		t.Fatal(err)
	}
	failed := b.PutBatch(context.Background(), []BatchObject{
		{Key: "a.png", Data: []byte("a"), Size: 1},
		{Key: "b.png", Data: []byte("b"), Size: 1},
	})
	if failed["a.png"] == nil || failed["b.png"] == nil {
		t.Fatalf("Gitee rejects a batch commit as a whole, got %v", failed)
	}
}
