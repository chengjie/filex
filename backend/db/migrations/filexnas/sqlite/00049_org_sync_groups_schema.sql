-- +goose Up
-- Normalize the two historical SQLite forms without changing mappings.
CREATE TABLE filexnas_org_sync_groups_normalized (
 source_key VARCHAR(64) NOT NULL,
 group_id INTEGER PRIMARY KEY,
 FOREIGN KEY (source_key) REFERENCES org_sync_state(source_key),
 FOREIGN KEY (group_id) REFERENCES user_groups(id) ON DELETE CASCADE
);
INSERT INTO filexnas_org_sync_groups_normalized(source_key, group_id)
 SELECT source_key, group_id FROM org_sync_groups;
DROP TABLE org_sync_groups;
ALTER TABLE filexnas_org_sync_groups_normalized RENAME TO org_sync_groups;
-- +goose Down
-- The normalized schema remains compatible; data must not be rewritten on downgrade.
SELECT 1;
