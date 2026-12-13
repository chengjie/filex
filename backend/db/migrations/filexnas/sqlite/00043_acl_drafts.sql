-- +goose Up
-- Staged policies only. No running authorization reads this table.
CREATE TABLE acl_drafts (
 storage_id INTEGER PRIMARY KEY,
 revision INTEGER NOT NULL,
 policies_json TEXT NOT NULL,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE acl_drafts;
