-- +goose Up
-- No storage is automatically activated; existing grants remain untouched.
CREATE TABLE acl_active (
 storage_id BIGINT PRIMARY KEY,
 revision BIGINT NOT NULL,
 policies_json MEDIUMTEXT NOT NULL,
 blocked BOOLEAN NOT NULL DEFAULT FALSE,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE acl_operations (
 id VARCHAR(64) PRIMARY KEY,
 storage_id BIGINT NOT NULL,
 operation VARCHAR(16) NOT NULL,
 source_path MEDIUMTEXT NOT NULL,
 destination_path MEDIUMTEXT NOT NULL,
 before_json MEDIUMTEXT NOT NULL,
 after_json MEDIUMTEXT NOT NULL,
 state VARCHAR(16) NOT NULL,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
-- +goose Down
DROP TABLE acl_operations;
DROP TABLE acl_active;
