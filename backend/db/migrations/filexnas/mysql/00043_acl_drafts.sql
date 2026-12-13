-- +goose Up
-- Staged policies only. No running authorization reads this table.
CREATE TABLE acl_drafts (
 storage_id BIGINT PRIMARY KEY,
 revision BIGINT NOT NULL,
 policies_json MEDIUMTEXT NOT NULL,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE acl_drafts;
