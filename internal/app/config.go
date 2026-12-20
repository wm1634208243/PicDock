package app

import (
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Addr           string
	DatabaseURL    string
	PublicURL      string
	UploadDir      string
	AdminUser      string
	AdminPassword  string
	EncryptionKey  []byte
	MaxUploadBytes int64
	SecureCookie   bool
	TrustProxy     bool
}

func LoadConfig() (Config, error) {
	c := Config{Addr: env("LISTEN_ADDR", ":8080"), DatabaseURL: os.Getenv("DATABASE_URL"), PublicURL: strings.TrimRight(env("PUBLIC_URL", "http://localhost:8080"), "/"), UploadDir: env("UPLOAD_DIR", "./data/uploads"), AdminUser: env("ADMIN_USERNAME", "admin"), AdminPassword: os.Getenv("ADMIN_PASSWORD"), TrustProxy: strings.EqualFold(env("TRUST_PROXY", "false"), "true")}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return c, errors.New("PUBLIC_URL must be an HTTP(S) origin")
	}
	c.SecureCookie = u.Scheme == "https"
	c.EncryptionKey, err = base64.StdEncoding.DecodeString(os.Getenv("ENCRYPTION_KEY"))
	if err != nil || len(c.EncryptionKey) != 32 {
		return c, errors.New("ENCRYPTION_KEY must be 32 random bytes encoded as base64")
	}
	mb, err := strconv.ParseInt(env("MAX_UPLOAD_MB", "20"), 10, 64)
	if err != nil || mb < 1 || mb > 512 {
		return c, errors.New("MAX_UPLOAD_MB must be between 1 and 512")
	}
	c.MaxUploadBytes = mb * 1024 * 1024
	c.UploadDir, err = filepath.Abs(c.UploadDir)
	return c, err
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
