package storage

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

const (
	gitBatchAttempts         = 4
	maxGitHubBlobConcurrency = 4
	maxGitHubBatchBytes      = 80 << 20 // Bound memory and tree size per GitHub commit.
	maxGiteeBatchPayload     = 32 << 20 // Gitee inlines every file as base64 in one JSON POST.
)

type gitBatchFile struct {
	key  string
	data []byte
}

func (b *Backend) gitPutBatch(ctx context.Context, objects []BatchObject) map[string]error {
	failed := map[string]error{}
	limit := b.gitFileLimit()
	ready := make([]gitBatchFile, 0, len(objects))
	seen := map[string]int{}
	for _, obj := range objects {
		if obj.Key == "" {
			continue
		}
		size := obj.Size
		if size <= 0 {
			size = int64(len(obj.Data))
		}
		if size > limit || int64(len(obj.Data)) > limit {
			failed[obj.Key] = gitSizeLimitError(b.kind, limit)
			continue
		}
		if idx, ok := seen[obj.Key]; ok {
			ready[idx] = gitBatchFile{key: obj.Key, data: obj.Data}
			continue
		}
		seen[obj.Key] = len(ready)
		ready = append(ready, gitBatchFile{key: obj.Key, data: obj.Data})
	}
	if len(ready) == 0 {
		return failed
	}

	unlock := lockGitRepo(b.gitLockKey())
	defer unlock()

	var groups [][]gitBatchFile
	if b.kind == "gitee" {
		groups = splitGiteeBatch(ready)
	} else {
		groups = splitGitHubBatch(ready)
	}
	for _, group := range groups {
		var err error
		if b.kind == "gitee" {
			err = b.giteeCommitFiles(ctx, group)
		} else {
			err = b.githubCommitFiles(ctx, group, failed)
		}
		if err != nil {
			for _, file := range group {
				if _, already := failed[file.key]; !already {
					failed[file.key] = err
				}
			}
		}
	}
	return failed
}

func splitGitHubBatch(files []gitBatchFile) [][]gitBatchFile {
	return splitBatchBySize(files, maxGitHubBatchBytes, func(file gitBatchFile) int64 {
		return int64(len(file.data))
	})
}

func splitGiteeBatch(files []gitBatchFile) [][]gitBatchFile {
	return splitBatchBySize(files, maxGiteeBatchPayload, func(file gitBatchFile) int64 {
		// Base64 expands by 4/3, plus JSON overhead for path and field names.
		return int64(base64.StdEncoding.EncodedLen(len(file.data)) + len(file.key) + 96)
	})
}

func splitBatchBySize(files []gitBatchFile, limit int64, sizeOf func(gitBatchFile) int64) [][]gitBatchFile {
	if len(files) == 0 {
		return nil
	}
	var groups [][]gitBatchFile
	var current []gitBatchFile
	var used int64
	for _, file := range files {
		n := sizeOf(file)
		if len(current) > 0 && used+n > limit {
			groups = append(groups, current)
			current = nil
			used = 0
		}
		current = append(current, file)
		used += n
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}
	return groups
}

func (b *Backend) githubCommitFiles(ctx context.Context, files []gitBatchFile, failed map[string]error) error {
	blobs, blobFailed := b.githubCreateBlobs(ctx, files)
	for key, err := range blobFailed {
		failed[key] = err
	}
	ready := make([]gitBatchFile, 0, len(files))
	for _, file := range files {
		if _, bad := blobFailed[file.key]; bad {
			continue
		}
		if blobs[file.key] == "" {
			failed[file.key] = errors.New("GitHub blob SHA missing")
			continue
		}
		ready = append(ready, file)
	}
	if len(ready) == 0 {
		return nil
	}

	repoURL := b.gitRepoAPIURL()
	branch := b.gitBranch()
	escapedBranch := escapeObjectPath(branch)

	for attempt := 0; attempt < gitBatchAttempts; attempt++ {
		headSHA, treeSHA, empty, err := b.githubBranchHead(ctx, repoURL, escapedBranch)
		if err != nil {
			return err
		}
		if empty {
			// GitHub cannot create a ref in an empty repository. Seed the branch
			// with the Contents API, then batch any remaining files.
			if err := b.gitPutLocked(ctx, ready[0].key, ready[0].data); err != nil {
				return err
			}
			ready = ready[1:]
			if len(ready) == 0 {
				return nil
			}
			continue
		}

		treeEntries := make([]map[string]string, 0, len(ready))
		for _, file := range ready {
			treeEntries = append(treeEntries, map[string]string{
				"path": file.key,
				"mode": "100644",
				"type": "blob",
				"sha":  blobs[file.key],
			})
		}
		var tree struct {
			SHA string `json:"sha"`
		}
		status, body, err := b.gitJSON(ctx, http.MethodPost, repoURL+"/git/trees", map[string]any{
			"base_tree": treeSHA,
			"tree":      treeEntries,
		}, &tree)
		if err != nil {
			return err
		}
		if status < 200 || status >= 300 {
			return gitAPIError("github", status, body)
		}
		if tree.SHA == "" {
			return errors.New("GitHub create tree returned empty SHA")
		}

		var commit struct {
			SHA string `json:"sha"`
		}
		status, body, err = b.gitJSON(ctx, http.MethodPost, repoURL+"/git/commits", map[string]any{
			"message": githubBatchMessage(ready),
			"tree":    tree.SHA,
			"parents": []string{headSHA},
		}, &commit)
		if err != nil {
			return err
		}
		if status < 200 || status >= 300 {
			return gitAPIError("github", status, body)
		}
		if commit.SHA == "" {
			return errors.New("GitHub create commit returned empty SHA")
		}

		status, body, err = b.gitJSON(ctx, http.MethodPatch, repoURL+"/git/refs/heads/"+escapedBranch, map[string]any{
			"sha":   commit.SHA,
			"force": false,
		}, nil)
		if err != nil {
			return err
		}
		if status >= 200 && status < 300 {
			return nil
		}
		if gitHeadMoved(status) && attempt+1 < gitBatchAttempts {
			continue
		}
		return gitAPIError("github", status, body)
	}
	return errors.New("git repository upload conflict")
}

func (b *Backend) githubCreateBlobs(ctx context.Context, files []gitBatchFile) (map[string]string, map[string]error) {
	blobs := map[string]string{}
	failed := map[string]error{}
	var mu sync.Mutex
	sem := make(chan struct{}, maxGitHubBlobConcurrency)
	var wg sync.WaitGroup
	repoURL := b.gitRepoAPIURL()
	for _, file := range files {
		wg.Add(1)
		go func(file gitBatchFile) {
			defer wg.Done()
			select {
			case <-ctx.Done():
				mu.Lock()
				failed[file.key] = ctx.Err()
				mu.Unlock()
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()

			var created struct {
				SHA string `json:"sha"`
			}
			status, body, err := b.gitJSON(ctx, http.MethodPost, repoURL+"/git/blobs", map[string]any{
				"content":  base64.StdEncoding.EncodeToString(file.data),
				"encoding": "base64",
			}, &created)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed[file.key] = err
				return
			}
			if status < 200 || status >= 300 {
				failed[file.key] = gitAPIError("github", status, body)
				return
			}
			if created.SHA == "" {
				failed[file.key] = errors.New("GitHub create blob returned empty SHA")
				return
			}
			blobs[file.key] = created.SHA
		}(file)
	}
	wg.Wait()
	return blobs, failed
}

func (b *Backend) githubBranchHead(ctx context.Context, repoURL, escapedBranch string) (headSHA, treeSHA string, empty bool, err error) {
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	status, body, err := b.gitJSON(ctx, http.MethodGet, repoURL+"/git/ref/heads/"+escapedBranch, nil, &ref)
	if err != nil {
		return "", "", false, err
	}
	if status == http.StatusNotFound || status == http.StatusConflict {
		return "", "", true, nil
	}
	if status < 200 || status >= 300 {
		return "", "", false, gitAPIError("github", status, body)
	}
	if ref.Object.SHA == "" {
		return "", "", false, errors.New("GitHub branch ref returned empty commit SHA")
	}

	var commit struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	status, body, err = b.gitJSON(ctx, http.MethodGet, repoURL+"/git/commits/"+url.PathEscape(ref.Object.SHA), nil, &commit)
	if err != nil {
		return "", "", false, err
	}
	if status < 200 || status >= 300 {
		return "", "", false, gitAPIError("github", status, body)
	}
	if commit.Tree.SHA == "" {
		return "", "", false, errors.New("GitHub commit returned empty tree SHA")
	}
	return ref.Object.SHA, commit.Tree.SHA, false, nil
}

func githubBatchMessage(files []gitBatchFile) string {
	if len(files) == 1 {
		return "upload " + files[0].key
	}
	return fmt.Sprintf("upload %d files", len(files))
}

func (b *Backend) giteeCommitFiles(ctx context.Context, files []gitBatchFile) error {
	repoURL := b.gitRepoAPIURL()
	branch := b.gitBranch()
	escapedBranch := escapeObjectPath(branch)

	for attempt := 0; attempt < gitBatchAttempts; attempt++ {
		headSHA, err := b.giteeBranchHead(ctx, repoURL, escapedBranch)
		if err != nil {
			return err
		}
		actions, err := b.giteeBatchActions(ctx, files)
		if err != nil {
			return err
		}
		payload := map[string]any{
			"access_token": strings.TrimSpace(b.config.SecretKey),
			"branch":       branch,
			"message":      giteeBatchMessage(files),
			"actions":      actions,
		}
		if headSHA != "" {
			payload["start_branch"] = headSHA
		}
		var created struct {
			SHA string `json:"sha"`
		}
		status, body, err := b.gitJSON(ctx, http.MethodPost, repoURL+"/commits", payload, &created)
		if err != nil {
			return err
		}
		if status >= 200 && status < 300 {
			return nil
		}
		if (gitHeadMoved(status) || giteeConflictBody(body)) && attempt+1 < gitBatchAttempts {
			continue
		}
		return gitAPIError("gitee", status, body)
	}
	return errors.New("git repository upload conflict")
}

func (b *Backend) giteeBranchHead(ctx context.Context, repoURL, escapedBranch string) (string, error) {
	status, body, err := b.gitJSON(ctx, http.MethodGet, repoURL+"/branches/"+escapedBranch, nil, nil)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", nil
	}
	if status < 200 || status >= 300 {
		return "", gitAPIError("gitee", status, body)
	}
	var parsed struct {
		Commit json.RawMessage `json:"commit"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Commit) == 0 || string(parsed.Commit) == "null" {
		return "", nil
	}
	if parsed.Commit[0] == '"' {
		var sha string
		if err := json.Unmarshal(parsed.Commit, &sha); err != nil {
			return "", err
		}
		return sha, nil
	}
	var obj struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(parsed.Commit, &obj); err != nil {
		return "", err
	}
	return obj.SHA, nil
}

func (b *Backend) giteeBatchActions(ctx context.Context, files []gitBatchFile) ([]map[string]any, error) {
	actions := make([]map[string]any, 0, len(files))
	for _, file := range files {
		meta, exists, err := b.gitGetMeta(ctx, file.key)
		if err != nil {
			return nil, err
		}
		action := map[string]any{
			"action":   "create",
			"path":     file.key,
			"content":  base64.StdEncoding.EncodeToString(file.data),
			"encoding": "base64",
		}
		if exists {
			action["action"] = "update"
			if meta.SHA != "" {
				// Official schema: last_commit_id is the file's latest commit SHA.
				// Contents GET exposes the blob SHA; Gitee also accepts that value
				// on update in practice, and a moved head retriggers this lookup.
				action["last_commit_id"] = meta.SHA
			}
		}
		actions = append(actions, action)
	}
	return actions, nil
}

func giteeBatchMessage(files []gitBatchFile) string {
	if len(files) == 1 {
		return "upload " + files[0].key
	}
	return fmt.Sprintf("upload %d files", len(files))
}

func gitHeadMoved(status int) bool {
	return status == http.StatusConflict || status == http.StatusUnprocessableEntity
}

func giteeConflictBody(body []byte) bool {
	msg := strings.ToLower(string(body))
	for _, needle := range []string{"conflict", "changed", "fast-forward", "fast forward", "过期", "冲突", "已变更"} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}
