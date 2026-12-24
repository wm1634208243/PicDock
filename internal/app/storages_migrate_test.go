package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestMigrateConcurrencyFormula(t *testing.T) {
	got := migrateConcurrency()
	if got < minMigrateConcurrency || got > maxMigrateConcurrency {
		t.Fatalf("migrateConcurrency()=%d, want between %d and %d", got, minMigrateConcurrency, maxMigrateConcurrency)
	}
	if migratePoolSize() < int32(maxMigrateConcurrency*2) {
		t.Fatalf("pool size %d is too small for migrate ceiling %d", migratePoolSize(), maxMigrateConcurrency)
	}
}

func TestForEachBoundedLimitsConcurrencyAndContinuesOnError(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	var current, peak atomic.Int32
	ok, failed, firstErr := forEachBounded(context.Background(), ids, 4, func(id string) error {
		n := current.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		current.Add(-1)
		if id == "c" {
			return errors.New("boom")
		}
		return nil
	})
	if ok != 7 || failed != 1 {
		t.Fatalf("ok=%d failed=%d", ok, failed)
	}
	if firstErr == nil || firstErr.Error() != "boom" {
		t.Fatalf("firstErr=%v", firstErr)
	}
	if peak.Load() < 2 {
		t.Fatalf("expected overlapping work, peak=%d", peak.Load())
	}
	if peak.Load() > 4 {
		t.Fatalf("concurrency exceeded limit, peak=%d", peak.Load())
	}
}

func TestConcurrentStorageMigrate(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	source := requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "MigrateSrc", "kind": "local", "config": map[string]any{}}, cookie, 201)["data"].(map[string]any)
	sourceID := source["id"].(string)
	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	targetID := storages[0].(map[string]any)["id"].(string)

	const n = 8
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		uploaded := uploadTest(t, server, cookie, "", sourceID, pngBytesVariant(t, uint8(10+i)), 201)["data"].(map[string]any)
		ids = append(ids, uploaded["id"].(string))
	}

	var current, peak atomic.Int32
	migrateImageHook = func() {
		cur := current.Add(1)
		for {
			old := peak.Load()
			if cur <= old || peak.CompareAndSwap(old, cur) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		current.Add(-1)
	}
	t.Cleanup(func() { migrateImageHook = nil })

	migrated := requestJSON(t, client, server.URL, "storages/migrate", map[string]any{"source_id": sourceID, "target_id": targetID, "limit": 20}, cookie, 200)["data"].(map[string]any)
	if migrated["migrated"].(float64) != n || migrated["remaining"].(float64) != 0 || migrated["failed"].(float64) != 0 {
		t.Fatalf("unexpected migration result: %v", migrated)
	}
	if peak.Load() < 2 {
		t.Fatalf("expected concurrent migrate, peak=%d", peak.Load())
	}
	if peak.Load() > int32(migrateConcurrency()) {
		t.Fatalf("migrate concurrency %d exceeded limit %d", peak.Load(), migrateConcurrency())
	}

	for _, id := range ids {
		var storageID, key string
		if err := s.db.QueryRow(context.Background(), "SELECT storage_id, object_key FROM images WHERE id=$1", id).Scan(&storageID, &key); err != nil {
			t.Fatal(err)
		}
		if storageID != targetID {
			t.Fatalf("image %s stayed on %s", id, storageID)
		}
		if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, targetID, key)); err != nil {
			t.Fatalf("destination object missing for %s: %v", id, err)
		}
		if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, sourceID, key)); !os.IsNotExist(err) {
			t.Fatalf("source object still present for %s: %v", id, err)
		}
	}
}

func TestStorageMigratePartialFailure(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	source := requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "PartialSrc", "kind": "local", "config": map[string]any{}}, cookie, 201)["data"].(map[string]any)
	sourceID := source["id"].(string)
	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	targetID := storages[0].(map[string]any)["id"].(string)

	okIDs := make([]string, 0, 4)
	for i := 0; i < 4; i++ {
		uploaded := uploadTest(t, server, cookie, "", sourceID, pngBytesVariant(t, uint8(40+i)), 201)["data"].(map[string]any)
		okIDs = append(okIDs, uploaded["id"].(string))
	}
	broken := uploadTest(t, server, cookie, "", sourceID, pngBytesVariant(t, 99), 201)["data"].(map[string]any)
	brokenID := broken["id"].(string)
	var brokenKey string
	if err := s.db.QueryRow(context.Background(), "SELECT object_key FROM images WHERE id=$1", brokenID).Scan(&brokenKey); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.cfg.UploadDir, sourceID, brokenKey)); err != nil {
		t.Fatal(err)
	}

	result := requestJSON(t, client, server.URL, "storages/migrate", map[string]any{"source_id": sourceID, "target_id": targetID, "limit": 20}, cookie, 200)["data"].(map[string]any)
	if result["migrated"].(float64) != 4 || result["failed"].(float64) != 1 || result["remaining"].(float64) != 1 {
		t.Fatalf("unexpected partial migration result: %v", result)
	}

	var brokenStorage string
	if err := s.db.QueryRow(context.Background(), "SELECT storage_id FROM images WHERE id=$1", brokenID).Scan(&brokenStorage); err != nil {
		t.Fatal(err)
	}
	if brokenStorage != sourceID {
		t.Fatalf("failed image moved to %s", brokenStorage)
	}
	if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, targetID, brokenKey)); !os.IsNotExist(err) {
		t.Fatalf("failed image should not land on destination: %v", err)
	}

	for _, id := range okIDs {
		var storageID, key string
		if err := s.db.QueryRow(context.Background(), "SELECT storage_id, object_key FROM images WHERE id=$1", id).Scan(&storageID, &key); err != nil {
			t.Fatal(err)
		}
		if storageID != targetID {
			t.Fatalf("successful image %s stayed on %s", id, storageID)
		}
		if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, sourceID, key)); !os.IsNotExist(err) {
			t.Fatalf("source object still present after successful migrate of %s: %v", id, err)
		}
		if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, targetID, key)); err != nil {
			t.Fatalf("destination object missing for %s: %v", id, err)
		}
	}
}

func TestStorageMigrateLiveVideoStaysWithImage(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	source := requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "LiveSrc", "kind": "local", "config": map[string]any{}}, cookie, 201)["data"].(map[string]any)
	sourceID := source["id"].(string)
	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	targetID := storages[0].(map[string]any)["id"].(string)

	uploaded := uploadLiveTest(t, server, cookie, sourceID, pngBytes(t), miniMP4(), 201)["data"].(map[string]any)
	id := uploaded["id"].(string)
	var key, liveKey string
	if err := s.db.QueryRow(context.Background(), "SELECT object_key, live_video_key FROM images WHERE id=$1", id).Scan(&key, &liveKey); err != nil {
		t.Fatal(err)
	}
	if liveKey == "" {
		t.Fatal("expected live video key")
	}

	result := requestJSON(t, client, server.URL, "storages/migrate", map[string]any{"source_id": sourceID, "target_id": targetID, "limit": 20}, cookie, 200)["data"].(map[string]any)
	if result["migrated"].(float64) != 1 || result["remaining"].(float64) != 0 {
		t.Fatalf("unexpected live migration result: %v", result)
	}
	var storageID string
	if err := s.db.QueryRow(context.Background(), "SELECT storage_id FROM images WHERE id=$1", id).Scan(&storageID); err != nil {
		t.Fatal(err)
	}
	if storageID != targetID {
		t.Fatalf("live image stayed on %s", storageID)
	}
	for _, object := range []string{key, liveKey} {
		if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, targetID, object)); err != nil {
			t.Fatalf("destination object %s missing: %v", object, err)
		}
		if _, err := os.Stat(filepath.Join(s.cfg.UploadDir, sourceID, object)); !os.IsNotExist(err) {
			t.Fatalf("source object %s still present: %v", object, err)
		}
	}
}

func TestStorageMigrateAllFailedKeepsErrorResponse(t *testing.T) {
	s, server := testServer(t)
	client := server.Client()
	cookie := loginTest(t, server)
	source := requestJSON(t, client, server.URL, "storages/create", map[string]any{"name": "FailSrc", "kind": "local", "config": map[string]any{}}, cookie, 201)["data"].(map[string]any)
	sourceID := source["id"].(string)
	storages := requestJSON(t, client, server.URL, "storages/list", map[string]any{}, cookie, 200)["data"].([]any)
	targetID := storages[0].(map[string]any)["id"].(string)

	uploaded := uploadTest(t, server, cookie, "", sourceID, pngBytes(t), 201)["data"].(map[string]any)
	id := uploaded["id"].(string)
	var key string
	if err := s.db.QueryRow(context.Background(), "SELECT object_key FROM images WHERE id=$1", id).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.cfg.UploadDir, sourceID, key)); err != nil {
		t.Fatal(err)
	}
	requestJSON(t, client, server.URL, "storages/migrate", map[string]any{"source_id": sourceID, "target_id": targetID, "limit": 20}, cookie, 502)
	var storageID string
	if err := s.db.QueryRow(context.Background(), "SELECT storage_id FROM images WHERE id=$1", id).Scan(&storageID); err != nil {
		t.Fatal(err)
	}
	if storageID != sourceID {
		t.Fatalf("failed image moved to %s", storageID)
	}
}

func miniMP4() []byte {
	return []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0x00, 0x00, 0x00, 0x00, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}
}

func uploadLiveTest(t *testing.T, server *httptest.Server, cookie *http.Cookie, storageID string, image, video []byte, expected int) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "live.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(image); err != nil {
		t.Fatal(err)
	}
	live, err := writer.CreateFormFile("live_video", "live.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = live.Write(video); err != nil {
		t.Fatal(err)
	}
	if storageID != "" {
		if err = writer.WriteField("storage_id", storageID); err != nil {
			t.Fatal(err)
		}
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", server.URL+"/api/upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result map[string]any
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != expected {
		t.Fatalf("live upload status=%d want=%d body=%v", resp.StatusCode, expected, result)
	}
	return result
}
