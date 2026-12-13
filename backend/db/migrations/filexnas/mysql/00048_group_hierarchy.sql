-- +goose Up
-- Organization structure only. Memberships, roles and grants remain upstream-owned.
CREATE TABLE filexnas_group_hierarchy (
 group_id BIGINT PRIMARY KEY,
 parent_group_id BIGINT NOT NULL,
 source_key VARCHAR(64) NOT NULL,
 FOREIGN KEY (group_id) REFERENCES user_groups(id) ON DELETE CASCADE,
 FOREIGN KEY (parent_group_id) REFERENCES user_groups(id) ON DELETE CASCADE,
 FOREIGN KEY (source_key) REFERENCES org_sync_state(source_key),
 CHECK (group_id <> parent_group_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE INDEX filexnas_group_hierarchy_parent ON filexnas_group_hierarchy(parent_group_id);
-- +goose Down
DROP TABLE filexnas_group_hierarchy;
