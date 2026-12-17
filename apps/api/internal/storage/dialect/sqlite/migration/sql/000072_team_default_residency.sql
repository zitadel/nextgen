-- +goose Up
-- See the postgres migration 000085_team_default_residency.sql.

-- +goose StatementBegin
ALTER TABLE teams ADD COLUMN default_residency TEXT CHECK (default_residency <> '');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE teams DROP COLUMN default_residency;
-- +goose StatementEnd
