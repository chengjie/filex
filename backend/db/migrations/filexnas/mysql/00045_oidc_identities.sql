-- +goose Up
ALTER TABLE users MODIFY COLUMN email VARCHAR(190) NULL;
CREATE TABLE external_identities (
 identity_key CHAR(64) NOT NULL PRIMARY KEY,
 issuer TEXT NOT NULL,
 subject TEXT NOT NULL,
 user_id BIGINT NOT NULL,
 FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_external_identities_user ON external_identities(user_id);

-- +goose Down
SELECT 1;
