package storage

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func TestLocalLifecycle(t *testing.T) {
	b, err := New("local", t.TempDir(), Config{Prefix: "album"})
	if err != nil {
		t.Fatal(err)
	}
	lifecycle(t, b)
	if err := b.Delete(context.Background(), "missing.png"); err != nil {
		t.Fatal(err)
	}
}

func lifecycle(t *testing.T, b *Backend) {
	t.Helper()
	ctx := context.Background()
	content := []byte("picture bytes")
	if err := b.Put(ctx, "2026/test.png", bytes.NewReader(content), int64(len(content)), "image/png"); err != nil {
		t.Fatal(err)
	}
	object, err := b.Open(ctx, "2026/test.png")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := io.ReadAll(object)
	object.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, content) {
		t.Fatalf("object mismatch: %q", actual)
	}
	if err := b.Delete(ctx, "2026/test.png"); err != nil {
		t.Fatal(err)
	}
	if object, err := b.Open(ctx, "2026/test.png"); err == nil {
		object.Close()
		t.Fatal("deleted object remained readable")
	}
}

func TestOSSProtocolLifecycle(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "OSS ") {
			t.Error("missing OSS signature")
		}
		if !strings.HasPrefix(r.URL.Path, "/picdock/album/") {
			t.Errorf("unexpected object path: %s", r.URL.Path)
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PUT":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			objects[r.URL.Path] = body
			w.Header().Set("ETag", `"test"`)
			w.WriteHeader(200)
		case "GET":
			data, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				return
			}
			w.Write(data)
		case "DELETE":
			delete(objects, r.URL.Path)
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected method: %s", r.Method)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	b, err := New("oss", "", Config{Endpoint: server.URL, Bucket: "picdock", AccessKey: "test-access", SecretKey: "test-secret", Prefix: "album"})
	if err != nil {
		t.Fatal(err)
	}
	lifecycle(t, b)
}

func TestS3CompatibleLifecycle(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT is required for the MinIO/S3 integration test")
	}
	access := os.Getenv("TEST_S3_ACCESS_KEY")
	secret := os.Getenv("TEST_S3_SECRET_KEY")
	client, err := minio.New(strings.TrimPrefix(endpoint, "http://"), &minio.Options{Creds: credentials.NewStaticV4(access, secret, ""), Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	bucket := "picdock-integration"
	exists, err := client.BucketExists(context.Background(), bucket)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		if err = client.MakeBucket(context.Background(), bucket, minio.MakeBucketOptions{Region: "us-east-1"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"minio", "s3"} {
		t.Run(kind, func(t *testing.T) {
			b, err := New(kind, "", Config{Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, AccessKey: access, SecretKey: secret, Prefix: kind, PathStyle: true})
			if err != nil {
				t.Fatal(err)
			}
			lifecycle(t, b)
		})
	}
}

func TestValidationAndPublicURL(t *testing.T) {
	for _, c := range []Config{
		{Prefix: "../escape"},
		{Prefix: "a/../b"},
		{PublicURL: "javascript:alert(1)"},
		{PublicURL: "https://user:password@host"},
		{Prefix: "a\\b"},
		{QuotaEnabled: true},
		{QuotaEnabled: true, MaxStorageBytes: 100, MaxMonthlyUploadObjects: -1},
		{MaxStorageBytes: -1},
	} {
		if Validate("local", c) == nil {
			t.Fatalf("unsafe config accepted: %+v", c)
		}
	}
	b, err := New("s3", "", Config{Region: "us-east-1", Bucket: "picdock", AccessKey: "test", SecretKey: "test", Prefix: "album", PublicURL: "https://cdn.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.PublicURL("a b.png"); got != "https://cdn.example.com/album/a%20b.png" {
		t.Fatal(got)
	}
}

func TestIsBlockedMetadataIP(t *testing.T) {
	blocked := []string{"169.254.169.254", "169.254.170.2", "fe80::1"}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if !isBlockedMetadataIP(ip) {
			t.Fatalf("expected metadata IP %s to be blocked", raw)
		}
	}
	allowed := []string{"127.0.0.1", "10.0.0.5", "192.168.1.10", "8.8.8.8"}
	for _, raw := range allowed {
		ip := net.ParseIP(raw)
		if isBlockedMetadataIP(ip) {
			t.Fatalf("expected normal/LAN IP %s to be allowed", raw)
		}
	}
}
