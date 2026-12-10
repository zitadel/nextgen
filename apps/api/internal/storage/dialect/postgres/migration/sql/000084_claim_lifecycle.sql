-- +goose Up
-- docs/design/api/on-ramp.md §1: an unclaimed project's claim window.
--
-- claim_window_ends_at is set when a project is created without a credential
-- and cleared when a person claims it. While it is set and past, the project
-- is stopped; a job deletes it ClaimGrace later. NULL means no window: the
-- project was created for a person, was claimed, or is the platform project.
ALTER TABLE zitadel_nextgen.projects ADD COLUMN claim_window_ends_at TIMESTAMPTZ;

CREATE INDEX idx_projects_claim_window_ends_at
    ON zitadel_nextgen.projects (claim_window_ends_at)
    WHERE claim_window_ends_at IS NOT NULL;

-- A claim challenge lives until the window ends and is reused, so the server
-- keeps its token, encrypted with the project's secret key, to hand the same
-- link out again. At most one challenge of a project is open.
ALTER TABLE zitadel_nextgen.claim_challenges ADD COLUMN token_encrypted TEXT;

-- Open challenges from before held no token and lived ten minutes.
DELETE FROM zitadel_nextgen.claim_challenges WHERE status = 'pending';

CREATE UNIQUE INDEX uq_claim_challenges_one_open
    ON zitadel_nextgen.claim_challenges (project_id)
    WHERE status = 'pending';

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.uq_claim_challenges_one_open;
ALTER TABLE zitadel_nextgen.claim_challenges DROP COLUMN token_encrypted;
DROP INDEX IF EXISTS zitadel_nextgen.idx_projects_claim_window_ends_at;
ALTER TABLE zitadel_nextgen.projects DROP COLUMN claim_window_ends_at;
