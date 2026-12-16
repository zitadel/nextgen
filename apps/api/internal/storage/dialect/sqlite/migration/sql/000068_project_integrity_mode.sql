-- +goose Up
-- See the postgres migration 000081_project_integrity_mode.sql.
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN integrity_mode TEXT NOT NULL DEFAULT 'off'
    CHECK (integrity_mode IN ('off', 'validate_on_save', 'pinned_logins'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN integrity_mode;
-- +goose StatementEnd
