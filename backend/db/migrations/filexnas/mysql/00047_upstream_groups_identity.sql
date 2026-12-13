-- +goose Up
-- Applied transactionally by finishFilexnasUpgrade after upstream 95.
SELECT 1;
-- +goose Down
-- Restore a pre-upgrade backup to downgrade.
SELECT 1;
