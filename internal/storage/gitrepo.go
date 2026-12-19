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

func (b *Backend) gitPut(ctx context.Context, key string, r io.Reader, size int64) error {
	limit := int64(maxGitHubFileSize)
	if b.kind == "gitee" {
		limit = maxGiteeFileSize
	}
	if size > limit {
		return fmt.Errorf("file exceeds %s API size limit (%d MB)", b.kind, limit>>20)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return fmt.Errorf("file exceeds %s API size limit (%d MB)", b.kind, limit>>20)
	}

	unlock := lockGitRepo(b.gitLockKey())
	defer unlock()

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
