CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY);
CREATE TABLE IF NOT EXISTS admins (
 username TEXT PRIMARY KEY,
 password_hash TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
 hash TEXT PRIMARY KEY,
 username TEXT NOT NULL REFERENCES admins(username),
 expires_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS storages (
 id UUID PRIMARY KEY,
 name TEXT NOT NULL UNIQUE,
 kind TEXT NOT NULL CHECK (kind IN ('local','minio','s3','oss')),
 config BYTEA NOT NULL,
 is_default BOOLEAN NOT NULL DEFAULT FALSE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS one_default_storage ON storages(is_default) WHERE is_default;
CREATE TABLE IF NOT EXISTS upload_tokens (
 id UUID PRIMARY KEY,
 name TEXT NOT NULL,
 hash TEXT NOT NULL UNIQUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 last_used_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS images (
 id UUID PRIMARY KEY,
 storage_id UUID NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
 object_key TEXT NOT NULL,
 filename TEXT NOT NULL,
 mime TEXT NOT NULL,
 extension TEXT NOT NULL,
 size BIGINT NOT NULL CHECK (size > 0),
 width INTEGER NOT NULL,
 height INTEGER NOT NULL,
 sha256 TEXT NOT NULL,
 state TEXT NOT NULL CHECK (state IN ('pending','ready','deleting')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 UNIQUE(storage_id, object_key)
);
CREATE INDEX IF NOT EXISTS images_created_idx ON images(created_at DESC, id);
CREATE INDEX IF NOT EXISTS images_storage_created_idx ON images(storage_id, created_at DESC, id);
DROP INDEX IF EXISTS images_storage_idx;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX IF NOT EXISTS images_filename_trgm_idx ON images USING GIN (filename gin_trgm_ops);
ALTER TABLE images ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS images_deleted_idx ON images(deleted_at DESC, id) WHERE deleted_at IS NOT NULL;
CREATE TABLE IF NOT EXISTS settings (
 key TEXT PRIMARY KEY,
 value TEXT NOT NULL
);
INSERT INTO settings(key, value) VALUES ('trash_retention_days', '30') ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (1) ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (2) ON CONFLICT DO NOTHING;
