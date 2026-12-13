-- +goose Up
-- Additive: existing personal grants and storage RBAC settings are preserved.
CREATE TABLE user_groups (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 provider_id BIGINT NOT NULL,
 name VARCHAR(128) NOT NULL,
 source VARCHAR(16) NOT NULL DEFAULT 'manual',
 external_id VARCHAR(128),
 enabled BOOLEAN NOT NULL DEFAULT 1,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 FOREIGN KEY (provider_id) REFERENCES providers(id),
 UNIQUE (provider_id, name),
 UNIQUE (provider_id, source, external_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE group_memberships (
 group_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 source VARCHAR(16) NOT NULL DEFAULT 'manual',
 PRIMARY KEY (group_id, user_id),
 FOREIGN KEY (group_id) REFERENCES user_groups(id) ON DELETE CASCADE,
 FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE INDEX idx_group_memberships_user ON group_memberships(user_id);
CREATE TABLE group_grants (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 group_id BIGINT NOT NULL,
 storage_id BIGINT NOT NULL,
 path_prefix VARCHAR(512) COLLATE utf8mb4_bin NOT NULL DEFAULT '',
 is_dir BOOLEAN NOT NULL DEFAULT 1,
 level VARCHAR(16) NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 UNIQUE (storage_id, path_prefix, group_id),
 FOREIGN KEY (group_id) REFERENCES user_groups(id) ON DELETE CASCADE,
 FOREIGN KEY (storage_id) REFERENCES storages(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE INDEX idx_group_grants_group ON group_grants(group_id);

-- +goose Down
DROP TABLE group_grants;
DROP TABLE group_memberships;
DROP TABLE user_groups;
