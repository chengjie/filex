-- +goose Up
CREATE TABLE org_sync_state (
 source_key VARCHAR(64) PRIMARY KEY,
 provider_id INTEGER NOT NULL UNIQUE,
 status_json TEXT NOT NULL,
 FOREIGN KEY (provider_id) REFERENCES providers(id)
);
CREATE TABLE org_sync_users (
 source_key VARCHAR(64) NOT NULL,
 user_id INTEGER PRIMARY KEY,
 FOREIGN KEY (source_key) REFERENCES org_sync_state(source_key),
 FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE org_sync_groups (
 source_key VARCHAR(64) NOT NULL,
 group_id INTEGER PRIMARY KEY,
 FOREIGN KEY (source_key) REFERENCES org_sync_state(source_key),
 FOREIGN KEY (group_id) REFERENCES user_groups(id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE org_sync_groups;
DROP TABLE org_sync_users;
DROP TABLE org_sync_state;
