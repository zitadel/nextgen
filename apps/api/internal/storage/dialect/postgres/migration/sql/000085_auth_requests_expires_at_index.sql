-- +goose Up
-- Storing an authorization request deletes its project's long expired ones,
-- which this index finds.
CREATE INDEX IF NOT EXISTS idx_auth_requests_expires_at
    ON zitadel_nextgen.auth_requests (project_id, expires_at);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_auth_requests_expires_at;
