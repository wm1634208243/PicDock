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
 kind TEXT NOT NULL CHECK (kind IN ('local','minio','s3','oss','github','gitee')),
 config BYTEA NOT NULL,
 is_default BOOLEAN NOT NULL DEFAULT FALSE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS one_default_storage ON storages(is_default) WHERE is_default;
CREATE TABLE IF NOT EXISTS albums (
 id UUID PRIMARY KEY,
 name TEXT NOT NULL UNIQUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS upload_tokens (
 id UUID PRIMARY KEY,
 name TEXT NOT NULL,
 hash TEXT NOT NULL UNIQUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 last_used_at TIMESTAMPTZ
);
ALTER TABLE upload_tokens ADD COLUMN IF NOT EXISTS storage_id UUID REFERENCES storages(id) ON DELETE SET NULL;
ALTER TABLE upload_tokens ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;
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
ALTER TABLE images ADD COLUMN IF NOT EXISTS alt TEXT NOT NULL DEFAULT '';
ALTER TABLE images ADD COLUMN IF NOT EXISTS tags TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE images ADD COLUMN IF NOT EXISTS album_id UUID REFERENCES albums(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS images_album_idx ON images(album_id, created_at DESC, id) WHERE album_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS images_sha256_idx ON images(sha256) WHERE state = 'ready' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS images_tags_gin_idx ON images USING GIN (tags);
CREATE TABLE IF NOT EXISTS settings (
 key TEXT PRIMARY KEY,
 value TEXT NOT NULL
);
INSERT INTO settings(key, value) VALUES ('trash_retention_days', '30') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('dedupe_mode', 'off') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('hotlink_allowlist', '') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('custom_copy_template', '![{alt}]({url})') ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS skins (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '',
 mode TEXT NOT NULL CHECK (mode IN ('light','dark')),
 payload JSONB NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO schema_migrations(version) VALUES (1) ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (2) ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (3) ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (4) ON CONFLICT DO NOTHING;
ALTER TABLE albums ADD COLUMN IF NOT EXISTS is_public BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS spa_theme_configs (
 short TEXT PRIMARY KEY,
 config JSONB NOT NULL DEFAULT '{}'::jsonb,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO settings(key, value) VALUES ('public_gallery_enabled', 'false') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('public_gallery_scope', 'albums') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('public_gallery_title', 'PicDock 画廊') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('public_gallery_subtitle', '精选公开图片与相册') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('active_public_theme', 'default') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('public_custom_head', '') ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('public_custom_body', '') ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (5) ON CONFLICT DO NOTHING;
ALTER TABLE storages DROP CONSTRAINT IF EXISTS storages_kind_check;
ALTER TABLE storages ADD CONSTRAINT storages_kind_check CHECK (kind IN ('local','minio','s3','oss','github','gitee'));
INSERT INTO schema_migrations(version) VALUES (6) ON CONFLICT DO NOTHING;
ALTER TABLE images ADD COLUMN IF NOT EXISTS live_video_key TEXT NOT NULL DEFAULT '';
ALTER TABLE images ADD COLUMN IF NOT EXISTS live_video_mime TEXT NOT NULL DEFAULT '';
ALTER TABLE images ADD COLUMN IF NOT EXISTS live_video_size BIGINT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS images_alt_trgm_idx ON images USING GIN (alt gin_trgm_ops);
INSERT INTO settings(key, value) VALUES ('strip_exif', 'true') ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (7) ON CONFLICT DO NOTHING;
ALTER TABLE images ADD COLUMN IF NOT EXISTS views BIGINT NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS daily_stats (
 day DATE PRIMARY KEY,
 views BIGINT NOT NULL DEFAULT 0,
 live_views BIGINT NOT NULL DEFAULT 0,
 hotlink_blocked BIGINT NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS daily_referers (
 day DATE NOT NULL,
 host TEXT NOT NULL,
 hits BIGINT NOT NULL DEFAULT 0,
 blocked BIGINT NOT NULL DEFAULT 0,
 PRIMARY KEY (day, host)
);
CREATE INDEX IF NOT EXISTS daily_referers_day_idx ON daily_referers(day DESC);
INSERT INTO schema_migrations(version) VALUES (8) ON CONFLICT DO NOTHING;
INSERT INTO settings(key, value) VALUES ('image_cache_seconds', '300') ON CONFLICT DO NOTHING;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS totp_secret BYTEA;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS totp_enabled BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS audit_logs (
 id BIGSERIAL PRIMARY KEY,
 actor TEXT NOT NULL,
 action TEXT NOT NULL,
 target TEXT NOT NULL DEFAULT '',
 detail TEXT NOT NULL DEFAULT '',
 ip TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS audit_logs_created_idx ON audit_logs(created_at DESC);
INSERT INTO schema_migrations(version) VALUES (9) ON CONFLICT DO NOTHING;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS avatar_url TEXT NOT NULL DEFAULT '';
INSERT INTO schema_migrations(version) VALUES (10) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS storage_quota_usage (
 storage_id UUID NOT NULL REFERENCES storages(id) ON DELETE CASCADE,
 period_start DATE NOT NULL,
 objects BIGINT NOT NULL DEFAULT 0 CHECK (objects >= 0),
 bytes BIGINT NOT NULL DEFAULT 0 CHECK (bytes >= 0),
 PRIMARY KEY (storage_id, period_start)
);
INSERT INTO schema_migrations(version) VALUES (11) ON CONFLICT DO NOTHING;
ALTER TABLE storages ADD COLUMN IF NOT EXISTS priority INT NOT NULL DEFAULT 100;
INSERT INTO schema_migrations(version) VALUES (12) ON CONFLICT DO NOTHING;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version = 13) THEN
    ALTER TABLE storages ALTER COLUMN priority SET DEFAULT 1;
    UPDATE storages SET priority = 1 WHERE priority = 100;
    INSERT INTO schema_migrations(version) VALUES (13) ON CONFLICT DO NOTHING;
  END IF;
END $$;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user';
ALTER TABLE admins ADD COLUMN IF NOT EXISTS enabled BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS permissions TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE admins DROP CONSTRAINT IF EXISTS admins_role_check;
ALTER TABLE admins ADD CONSTRAINT admins_role_check CHECK (role IN ('admin', 'user'));
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version = 14) THEN
    UPDATE admins SET role = 'admin', enabled = TRUE, permissions = ARRAY['images','upload','storage','tokens','users','settings'];
    INSERT INTO schema_migrations(version) VALUES (14) ON CONFLICT DO NOTHING;
  END IF;
END $$;
ALTER TABLE images ADD COLUMN IF NOT EXISTS uploaded_by TEXT;
CREATE INDEX IF NOT EXISTS images_uploaded_by_idx ON images(uploaded_by, created_at DESC, id);
ALTER TABLE upload_tokens ADD COLUMN IF NOT EXISTS created_by TEXT;
INSERT INTO schema_migrations(version) VALUES (15) ON CONFLICT DO NOTHING;
