package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func isBlockedMetadataIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

var objectTransport = func() *http.Transport {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if ip := net.ParseIP(host); ip != nil {
			if isBlockedMetadataIP(ip) {
				return nil, errors.New("link-local metadata addresses are blocked")
			}
			return dialer.DialContext(ctx, network, addr)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, ipAddr := range ips {
			if isBlockedMetadataIP(ipAddr.IP) {
				return nil, errors.New("link-local metadata addresses are blocked")
			}
		}
		if len(ips) == 0 {
			return nil, errors.New("no IP addresses resolved")
		}
		var lastErr error
		for _, ipAddr := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
	return transport
}()

type Config struct {
	Endpoint                string `json:"endpoint"`
	Region                  string `json:"region"`
	Bucket                  string `json:"bucket"`
	AccessKey               string `json:"access_key"`
	SecretKey               string `json:"secret_key"`
	Prefix                  string `json:"prefix"`
	PublicURL               string `json:"public_url"`
	PathStyle               bool   `json:"path_style"`
	QuotaEnabled            bool   `json:"quota_enabled,omitempty"`
	MaxStorageBytes         int64  `json:"max_storage_bytes,omitempty"`
	MaxMonthlyUploadObjects int64  `json:"max_monthly_upload_objects,omitempty"`
}

type Backend struct {
	kind   string
	root   string
	config Config
	s3     *minio.Client
	oss    *oss.Bucket
}

func Validate(kind string, c Config) error {
	if kind != "local" && kind != "minio" && kind != "s3" && kind != "oss" && !isGitKind(kind) {
		return errors.New("unsupported storage type")
	}
	if c.QuotaEnabled {
		if c.MaxStorageBytes <= 0 {
			return errors.New("quota storage limit is required")
		}
		if c.MaxMonthlyUploadObjects < 0 {
			return errors.New("invalid quota upload limit")
		}
	} else if c.MaxStorageBytes < 0 || c.MaxMonthlyUploadObjects < 0 {
		return errors.New("invalid quota limits")
	}
	if c.Prefix != "" {
		for _, segment := range strings.Split(c.Prefix, "/") {
			if segment == ".." || segment == "." || strings.ContainsAny(segment, "\\\x00") {
				return errors.New("invalid object prefix")
			}
		}
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("invalid public URL")
		}
	}
	if kind == "local" {
		return nil
	}
	if isGitKind(kind) {
		return validateGitConfig(kind, c)
	}
	if c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return errors.New("bucket and credentials are required")
	}
	if strings.ContainsAny(c.Bucket, "/\\\x00") {
		return errors.New("invalid bucket name")
	}
	if kind == "s3" && c.Endpoint == "" && c.Region == "" {
		return errors.New("S3 region is required")
	}
	if c.Endpoint == "" && kind != "s3" {
		return errors.New("endpoint is required")
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.Path != "" && u.Path != "/" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("endpoint must be an HTTP(S) origin")
		}
	}
	return nil
}

func New(kind, root string, c Config) (*Backend, error) {
	if err := Validate(kind, c); err != nil {
		return nil, err
	}
	b := &Backend{kind: kind, root: root, config: c}
	switch kind {
	case "local":
		if err := os.MkdirAll(root, 0750); err != nil {
			return nil, err
		}
	case "s3", "minio":
		endpoint := c.Endpoint
		if endpoint == "" {
			endpoint = "https://s3." + c.Region + ".amazonaws.com"
		}
		u, _ := url.Parse(endpoint)
		lookup := minio.BucketLookupAuto
		if c.PathStyle || kind == "minio" {
			lookup = minio.BucketLookupPath
		}
		client, err := minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Secure: u.Scheme == "https", Region: c.Region, BucketLookup: lookup, Transport: objectTransport})
		if err != nil {
			return nil, err
		}
		b.s3 = client
	case "oss":
		client, err := oss.New(c.Endpoint, c.AccessKey, c.SecretKey, oss.Timeout(15, 120))
		if err != nil {
			return nil, err
		}
		bucket, err := client.Bucket(c.Bucket)
		if err != nil {
			return nil, err
		}
		b.oss = bucket
	}
	return b, nil
}

func (b *Backend) Kind() string {
	return b.kind
}

func (b *Backend) objectKey(key string) string {
	prefix := strings.Trim(b.config.Prefix, "/")
	if prefix == "" {
		return key
	}
	return prefix + "/" + key
}

func (b *Backend) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	key = b.objectKey(key)
	switch b.kind {
	case "local":
		target := filepath.Join(b.root, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(target), 0750); err != nil {
			return err
		}
		f, err := os.OpenFile(target+".part", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, copyErr := io.Copy(f, r)
		syncErr := f.Sync()
		closeErr := f.Close()
		if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
			return err
		}
		return os.Rename(f.Name(), target)
	case "s3", "minio":
		_, err := b.s3.PutObject(ctx, b.config.Bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
		return err
	case "oss":
		return b.oss.PutObject(key, r, oss.ContentType(contentType), oss.WithContext(ctx))
	case "github", "gitee":
		return b.gitPut(ctx, key, r, size)
	}
	return errors.New("unsupported storage")
}

// BatchObject is one file in a multi-object write.
type BatchObject struct {
	Key  string
	Data []byte
	Size int64
}

// PutBatch writes objects to the backend. GitHub and Gitee destinations pack
// as many files as practical into each commit; other backends write each
// object independently. The returned map contains an error for every key
// that was not stored.
func (b *Backend) PutBatch(ctx context.Context, objects []BatchObject) map[string]error {
	failed := map[string]error{}
	if len(objects) == 0 {
		return failed
	}
	if isGitKind(b.kind) {
		prefixed := make([]BatchObject, len(objects))
		for i, obj := range objects {
			prefixed[i] = obj
			prefixed[i].Key = b.objectKey(obj.Key)
		}
		inner := b.gitPutBatch(ctx, prefixed)
		for _, obj := range objects {
			if err := inner[b.objectKey(obj.Key)]; err != nil {
				failed[obj.Key] = err
			}
		}
		return failed
	}
	for _, obj := range objects {
		size := obj.Size
		if size <= 0 {
			size = int64(len(obj.Data))
		}
		if err := b.Put(ctx, obj.Key, bytes.NewReader(obj.Data), size, ""); err != nil {
			failed[obj.Key] = err
		}
	}
	return failed
}

func (b *Backend) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	key = b.objectKey(key)
	switch b.kind {
	case "local":
		return os.Open(filepath.Join(b.root, filepath.FromSlash(key)))
	case "s3", "minio":
		obj, err := b.s3.GetObject(ctx, b.config.Bucket, key, minio.GetObjectOptions{})
		if err != nil {
			return nil, err
		}
		if _, err := obj.Stat(); err != nil {
			obj.Close()
			return nil, err
		}
		return obj, nil
	case "oss":
		return b.oss.GetObject(key, oss.WithContext(ctx))
	case "github", "gitee":
		return b.gitOpen(ctx, key)
	}
	return nil, errors.New("unsupported storage")
}

func (b *Backend) Delete(ctx context.Context, key string) error {
	key = b.objectKey(key)
	switch b.kind {
	case "local":
		target := filepath.Join(b.root, filepath.FromSlash(key))
		var failures []error
		for _, file := range []string{target, target + ".part"} {
			if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
				failures = append(failures, err)
			}
		}
		return errors.Join(failures...)
	case "s3", "minio":
		return b.s3.RemoveObject(ctx, b.config.Bucket, key, minio.RemoveObjectOptions{})
	case "oss":
		return b.oss.DeleteObject(key, oss.WithContext(ctx))
	case "github", "gitee":
		return b.gitDelete(ctx, key)
	}
	return errors.New("unsupported storage")
}

func (b *Backend) PublicURL(key string) string {
	if b.kind == "local" || b.config.PublicURL == "" {
		return ""
	}
	parts := strings.Split(b.objectKey(key), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return fmt.Sprintf("%s/%s", strings.TrimRight(b.config.PublicURL, "/"), strings.Join(parts, "/"))
}
