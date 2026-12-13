-- +goose Up
-- SQLite-only normalization; retain the shared local migration sequence.
SELECT 1;
-- +goose Down
SELECT 1;
