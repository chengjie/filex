-- +goose Up
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
CREATE TABLE external_identities (
 identity_key CHAR(64) NOT NULL PRIMARY KEY,
 issuer TEXT NOT NULL,
 subject TEXT NOT NULL,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_external_identities_user ON external_identities(user_id);

-- +goose Down
-- Restore a pre-upgrade backup to downgrade without losing identity bindings.
SELECT 1;
