-- +goose Up
-- docs/design/api/on-ramp.md §1: an unclaimed project's claim window; see the
-- postgres migration for what each column means.
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN claim_window_ends_at INTEGER;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_projects_claim_window_ends_at
    ON projects (claim_window_ends_at)
    WHERE claim_window_ends_at IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE claim_challenges ADD COLUMN token_encrypted TEXT;
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM claim_challenges WHERE status = 'pending';
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_claim_challenges_one_open
    ON claim_challenges (project_id)
    WHERE status = 'pending';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_claim_challenges_one_open;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE claim_challenges DROP COLUMN token_encrypted;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_projects_claim_window_ends_at;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN claim_window_ends_at;
-- +goose StatementEnd
