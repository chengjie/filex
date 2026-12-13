-- +goose NO TRANSACTION
-- +goose Up
-- SQLite needs a table rebuild to relax NOT NULL. Keep references pointing to
-- users and preserve IDs, all columns/indexes and the AUTOINCREMENT high water.
PRAGMA foreign_keys=OFF;
BEGIN IMMEDIATE;
CREATE TEMP TABLE users_sequence_backup AS SELECT seq FROM sqlite_sequence WHERE name='users';
CREATE TABLE users_optional_email (
id INTEGER PRIMARY KEY AUTOINCREMENT,
 email TEXT UNIQUE,
 password_hash TEXT,
 role TEXT NOT NULL DEFAULT 'user',
 totp_secret TEXT,
 locale TEXT NOT NULL DEFAULT 'en',
 timezone TEXT NOT NULL DEFAULT 'UTC',
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 last_login_at DATETIME,
 totp_pending_secret TEXT,
 totp_enabled INTEGER NOT NULL DEFAULT 0,
 totp_recovery_codes_json TEXT NOT NULL DEFAULT '[]',
 quota_bytes BIGINT NOT NULL DEFAULT 0,
 usage_bytes BIGINT NOT NULL DEFAULT 0,
 display_name TEXT NOT NULL DEFAULT '',
 provider_id INTEGER,
 oidc_subject TEXT,
 enabled BOOLEAN NOT NULL DEFAULT 1,
 avatar_url TEXT,
 username TEXT
);
INSERT INTO users_optional_email (id, email, password_hash, role, totp_secret, locale, timezone, created_at, updated_at, last_login_at, totp_pending_secret, totp_enabled, totp_recovery_codes_json, quota_bytes, usage_bytes, display_name, provider_id, oidc_subject, enabled, avatar_url, username) SELECT id, email, password_hash, role, totp_secret, locale, timezone, created_at, updated_at, last_login_at, totp_pending_secret, totp_enabled, totp_recovery_codes_json, quota_bytes, usage_bytes, display_name, provider_id, oidc_subject, enabled, avatar_url, username FROM users;
DROP TABLE users;
ALTER TABLE users_optional_email RENAME TO users;
UPDATE sqlite_sequence SET seq=MAX(seq,COALESCE((SELECT seq FROM users_sequence_backup),0)) WHERE name='users';
DROP TABLE users_sequence_backup;
CREATE INDEX idx_users_provider ON users(provider_id);
CREATE UNIQUE INDEX users_username_uidx ON users(username);
CREATE TABLE IF NOT EXISTS external_identities (
 identity_key CHAR(64) NOT NULL PRIMARY KEY,
 issuer TEXT NOT NULL,
 subject TEXT NOT NULL,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_external_identities_user ON external_identities(user_id);
COMMIT;
PRAGMA foreign_keys=ON;

-- +goose Down
-- Data-preserving forward-only migration. Restore a pre-upgrade backup to downgrade.
SELECT 1;
