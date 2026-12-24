package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	defaultGitHubAPIEndpoint = "https://api.github.com"
	defaultGiteeAPIEndpoint  = "https://gitee.com"
	defaultGitBranch         = "main"
	maxGitHubFileSize        = 95 << 20 // GitHub Contents API caps files at 100 MB.
	maxGiteeFileSize         = 50 << 20 // Keep base64 JSON payload reasonable on Gitee.
)

var (
	gitHTTPClient = &http.Client{
		Transport: objectTransport,
		Timeout:   2 * time.Minute,
	}
	gitRepoLocks sync.Map // map[string]*sync.Mutex
)

func lockGitRepo(key string) func() {
	v, _ := gitRepoLocks.LoadOrStore(key, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func isGitKind(kind string) bool {
	return kind == "github" || kind == "gitee"
}

func validateGitConfig(kind string, c Config) error {
	repo := strings.Trim(strings.TrimSpace(c.Bucket), "/")
	if err := validateGitRepo(repo); err != nil {
		return err
	}
	if strings.TrimSpace(c.SecretKey) == "" {
		return errors.New("access token is required")
	}
	if branch := strings.TrimSpace(c.Region); branch != "" {
		if err := validateGitBranch(branch); err != nil {
			return err
		}
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || (u.Path != "" && u.Path != "/") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("endpoint must be an HTTP(S) origin")
		}
	}
	return nil
}

func validateGitRepo(repo string) error {
	parts := strings.Split(repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return errors.New("repository must be in owner/repo format")
	}
	for _, seg := range parts {
		if seg == "." || seg == ".." || strings.ContainsAny(seg, "\\ \t\r\n\x00?#") {
			return errors.New("invalid repository name")
		}
	}
	return nil
}

func validateGitBranch(branch string) error {
	if strings.Contains(branch, "..") || strings.ContainsAny(branch, "\\ \t\r\n\x00?#") || strings.HasPrefix(branch, "/") || strings.HasSuffix(branch, "/") {
		return errors.New("invalid branch name")
	}
	return nil
}

func (b *Backend) gitOrigin() string {
	if ep := strings.TrimRight(strings.TrimSpace(b.config.Endpoint), "/"); ep != "" {
		return ep
	}
	if b.kind == "gitee" {
		return defaultGiteeAPIEndpoint
	}
	return defaultGitHubAPIEndpoint
}

func (b *Backend) gitRepo() (string, string) {
	parts := strings.SplitN(strings.Trim(strings.TrimSpace(b.config.Bucket), "/"), "/", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", ""
}

func (b *Backend) gitBranch() string {
	if br := strings.TrimSpace(b.config.Region); br != "" {
		return br
	}
	return defaultGitBranch
}

func (b *Backend) gitLockKey() string {
	return b.kind + "|" + b.gitOrigin() + "|" + strings.Trim(strings.TrimSpace(b.config.Bucket), "/") + "|" + b.gitBranch()
}

func escapeObjectPath(key string) string {
	parts := strings.Split(strings.Trim(key, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (b *Backend) gitContentsURL(key string) string {
	owner, repo := b.gitRepo()
	escapedRepo := url.PathEscape(owner) + "/" + url.PathEscape(repo)
	escapedPath := escapeObjectPath(key)
	if b.kind == "gitee" {
		return fmt.Sprintf("%s/api/v5/repos/%s/contents/%s", b.gitOrigin(), escapedRepo, escapedPath)
	}
	return fmt.Sprintf("%s/repos/%s/contents/%s", b.gitOrigin(), escapedRepo, escapedPath)
}

func (b *Backend) setGitHeaders(req *http.Request, accept string) {
	req.Header.Set("User-Agent", "PicDock")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(b.config.SecretKey))
	if b.kind == "github" {
		if accept != "" {
			req.Header.Set("Accept", accept)
		} else {
			req.Header.Set("Accept", "application/vnd.github+json")
		}
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	} else if accept != "" {
		req.Header.Set("Accept", accept)
	}
}

type gitFileMeta struct {
	SHA         string `json:"sha"`
	Content     string `json:"content"`
	Encoding    string `json:"encoding"`
	DownloadURL string `json:"download_url"`
	Type        string `json:"type"`
}

func (b *Backend) gitGetMeta(ctx context.Context, key string) (gitFileMeta, bool, error) {
	endpoint := b.gitContentsURL(key) + "?ref=" + url.QueryEscape(b.gitBranch())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return gitFileMeta{}, false, err
	}
	b.setGitHeaders(req, "")
	resp, err := gitHTTPClient.Do(req)
	if err != nil {
		return gitFileMeta{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return gitFileMeta{}, false, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 160<<20))
	if err != nil {
		return gitFileMeta{}, false, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return gitFileMeta{}, false, gitAPIError(b.kind, resp.StatusCode, body)
	}
	trimmed := bytes.TrimSpace(body)
	// Gitee returns [] or {} with HTTP 200 when a file does not exist.
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("[]")) || bytes.Equal(trimmed, []byte("{}")) || bytes.Equal(trimmed, []byte("null")) {
		return gitFileMeta{}, false, nil
	}
	if trimmed[0] == '[' {
		return gitFileMeta{}, false, nil
	}
	var meta gitFileMeta
	if err := json.Unmarshal(trimmed, &meta); err != nil {
		return gitFileMeta{}, false, err
	}
	if meta.SHA == "" {
		return gitFileMeta{}, false, nil
	}
	return meta, true, nil
}

func (b *Backend) gitFileLimit() int64 {
	if b.kind == "gitee" {
		return maxGiteeFileSize
	}
	return maxGitHubFileSize
}

func gitSizeLimitError(kind string, limit int64) error {
	return fmt.Errorf("file exceeds %s API size limit (%d MB)", kind, limit>>20)
}

func (b *Backend) gitPut(ctx context.Context, key string, r io.Reader, size int64) error {
	limit := b.gitFileLimit()
	if size > limit {
		return gitSizeLimitError(b.kind, limit)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return gitSizeLimitError(b.kind, limit)
	}

	unlock := lockGitRepo(b.gitLockKey())
	defer unlock()
	return b.gitPutLocked(ctx, key, data)
}

func (b *Backend) gitPutLocked(ctx context.Context, key string, data []byte) error {
	encoded := base64.StdEncoding.EncodeToString(data)
	for attempt := 0; attempt < 2; attempt++ {
		meta, exists, err := b.gitGetMeta(ctx, key)
		if err != nil {
			return err
		}
		method := http.MethodPut
		payload := map[string]any{
			"message": "upload " + key,
			"content": encoded,
			"branch":  b.gitBranch(),
		}
		if exists && meta.SHA != "" {
			payload["sha"] = meta.SHA
		}
		if b.kind == "gitee" {
			payload["access_token"] = strings.TrimSpace(b.config.SecretKey)
			if !exists {
				method = http.MethodPost
			}
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, b.gitContentsURL(key), bytes.NewReader(raw))
		if err != nil {
			return err
		}
		b.setGitHeaders(req, "")
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, err := gitHTTPClient.Do(req)
		if err != nil {
			return err
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		// Retry once if the remote branch head moved concurrently.
		if resp.StatusCode == http.StatusConflict && attempt == 0 {
			continue
		}
		return gitAPIError(b.kind, resp.StatusCode, respBody)
	}
	return errors.New("git repository upload conflict")
}

func (b *Backend) gitOpen(ctx context.Context, key string) (io.ReadCloser, error) {
	if b.kind == "github" {
		endpoint := b.gitContentsURL(key) + "?ref=" + url.QueryEscape(b.gitBranch())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		// application/vnd.github.raw+json streams raw bytes directly, including files > 1 MB.
		b.setGitHeaders(req, "application/vnd.github.raw+json")
		resp, err := gitHTTPClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return nil, os.ErrNotExist
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			return nil, gitAPIError(b.kind, resp.StatusCode, body)
		}
		return resp.Body, nil
	}

	// Gitee OpenAPI v5 returns JSON with base64 content (or download_url).
	meta, exists, err := b.gitGetMeta(ctx, key)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, os.ErrNotExist
	}
	if meta.Content != "" && (meta.Encoding == "" || strings.EqualFold(meta.Encoding, "base64")) {
		cleaned := strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, meta.Content)
		decoded, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(decoded)), nil
	}
	if meta.DownloadURL != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, meta.DownloadURL, nil)
		if err != nil {
			return nil, err
		}
		b.setGitHeaders(req, "*/*")
		resp, err := gitHTTPClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return nil, os.ErrNotExist
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
			return nil, gitAPIError(b.kind, resp.StatusCode, body)
		}
		return resp.Body, nil
	}
	return nil, os.ErrNotExist
}

func (b *Backend) gitDelete(ctx context.Context, key string) error {
	unlock := lockGitRepo(b.gitLockKey())
	defer unlock()

	for attempt := 0; attempt < 2; attempt++ {
		meta, exists, err := b.gitGetMeta(ctx, key)
		if err != nil {
			return err
		}
		if !exists {
			return nil
		}
		payload := map[string]any{
			"message": "delete " + key,
			"sha":     meta.SHA,
			"branch":  b.gitBranch(),
		}
		if b.kind == "gitee" {
			payload["access_token"] = strings.TrimSpace(b.config.SecretKey)
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, b.gitContentsURL(key), bytes.NewReader(raw))
		if err != nil {
			return err
		}
		b.setGitHeaders(req, "")
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, err := gitHTTPClient.Do(req)
		if err != nil {
			return err
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
			return nil
		}
		if resp.StatusCode == http.StatusConflict && attempt == 0 {
			continue
		}
		return gitAPIError(b.kind, resp.StatusCode, respBody)
	}
	return errors.New("git repository delete conflict")
}

// GitCompactResult describes the outcome of squashing a GitHub branch into a single orphan commit.
type GitCompactResult struct {
	Branch         string `json:"branch"`
	PreviousSHA    string `json:"previous_sha"`
	NewSHA         string `json:"new_sha"`
	AlreadyCompact bool   `json:"already_compact"`
}

func (b *Backend) gitRepoAPIURL() string {
	owner, repo := b.gitRepo()
	escapedRepo := url.PathEscape(owner) + "/" + url.PathEscape(repo)
	if b.kind == "gitee" {
		return fmt.Sprintf("%s/api/v5/repos/%s", b.gitOrigin(), escapedRepo)
	}
	return fmt.Sprintf("%s/repos/%s", b.gitOrigin(), escapedRepo)
}

func (b *Backend) gitJSON(ctx context.Context, method, endpoint string, payload any, out any) (int, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	b.setGitHeaders(req, "")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	resp, err := gitHTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if out != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return resp.StatusCode, respBody, err
		}
	}
	return resp.StatusCode, respBody, nil
}

// CompactGitHistory squashes the configured GitHub branch history into a single root commit
// while keeping the current tree intact.
func (b *Backend) CompactGitHistory(ctx context.Context) (GitCompactResult, error) {
	if b.kind != "github" {
		return GitCompactResult{}, errors.New("history compaction is only supported for github storage")
	}
	unlock := lockGitRepo(b.gitLockKey())
	defer unlock()

	branch := b.gitBranch()
	escapedBranch := escapeObjectPath(branch)
	repoURL := b.gitRepoAPIURL()

	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	status, body, err := b.gitJSON(ctx, http.MethodGet, repoURL+"/git/ref/heads/"+escapedBranch, nil, &ref)
	if err != nil {
		return GitCompactResult{}, err
	}
	if status == http.StatusNotFound || status == http.StatusConflict {
		return GitCompactResult{}, fmt.Errorf("GitHub branch %q not found or repository is empty", branch)
	}
	if status < 200 || status >= 300 {
		return GitCompactResult{}, gitAPIError("github", status, body)
	}
	headSHA := ref.Object.SHA
	if headSHA == "" {
		return GitCompactResult{}, errors.New("GitHub branch ref returned empty commit SHA")
	}

	var commit struct {
		SHA  string `json:"sha"`
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
		Parents []struct {
			SHA string `json:"sha"`
		} `json:"parents"`
	}
	status, body, err = b.gitJSON(ctx, http.MethodGet, repoURL+"/git/commits/"+url.PathEscape(headSHA), nil, &commit)
	if err != nil {
		return GitCompactResult{}, err
	}
	if status < 200 || status >= 300 {
		return GitCompactResult{}, gitAPIError("github", status, body)
	}
	if len(commit.Parents) == 0 {
		return GitCompactResult{
			Branch:         branch,
			PreviousSHA:    headSHA,
			NewSHA:         headSHA,
			AlreadyCompact: true,
		}, nil
	}
	if commit.Tree.SHA == "" {
		return GitCompactResult{}, errors.New("GitHub commit returned empty tree SHA")
	}

	var newCommit struct {
		SHA string `json:"sha"`
	}
	status, body, err = b.gitJSON(ctx, http.MethodPost, repoURL+"/git/commits", map[string]any{
		"message": "chore(picdock): compact repository history",
		"tree":    commit.Tree.SHA,
		"parents": []string{},
	}, &newCommit)
	if err != nil {
		return GitCompactResult{}, err
	}
	if status < 200 || status >= 300 {
		return GitCompactResult{}, gitAPIError("github", status, body)
	}
	if newCommit.SHA == "" {
		return GitCompactResult{}, errors.New("GitHub create commit returned empty SHA")
	}

	status, body, err = b.gitJSON(ctx, http.MethodPatch, repoURL+"/git/refs/heads/"+escapedBranch, map[string]any{
		"sha":   newCommit.SHA,
		"force": true,
	}, nil)
	if err != nil {
		return GitCompactResult{}, err
	}
	if status < 200 || status >= 300 {
		return GitCompactResult{}, gitAPIError("github", status, body)
	}
	return GitCompactResult{
		Branch:         branch,
		PreviousSHA:    headSHA,
		NewSHA:         newCommit.SHA,
		AlreadyCompact: false,
	}, nil
}

func gitAPIError(kind string, status int, body []byte) error {
	var parsed struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &parsed)
	msg := strings.TrimSpace(parsed.Message)
	if len(msg) > 180 {
		msg = msg[:180]
	}
	label := "GitHub"
	if kind == "gitee" {
		label = "Gitee"
	}
	if msg != "" {
		return fmt.Errorf("%s API error (%d): %s", label, status, msg)
	}
	return fmt.Errorf("%s API error (%d)", label, status)
}
