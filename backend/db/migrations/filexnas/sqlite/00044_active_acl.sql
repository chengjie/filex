-- +goose Up
-- No storage is automatically activated; existing grants remain untouched.
CREATE TABLE acl_active (
 storage_id INTEGER PRIMARY KEY,
 revision INTEGER NOT NULL,
 policies_json TEXT NOT NULL,
 blocked BOOLEAN NOT NULL DEFAULT FALSE,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
);
CREATE TABLE acl_operations (
 id VARCHAR(64) PRIMARY KEY,
 storage_id INTEGER NOT NULL,
 operation VARCHAR(16) NOT NULL,
 source_path TEXT NOT NULL,
 destination_path TEXT NOT NULL,
 before_json TEXT NOT NULL,
 after_json TEXT NOT NULL,
 state VARCHAR(16) NOT NULL,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE acl_operations;
DROP TABLE acl_active;
