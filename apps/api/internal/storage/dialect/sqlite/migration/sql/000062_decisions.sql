-- +goose Up
-- +goose StatementBegin
-- Decisions and their approvals; see the postgres migration. Times are unix
-- nanos set in Go; context, act, scopes and outcome_detail are JSON text.
CREATE TABLE decisions (
    project_id              TEXT    NOT NULL,
    id                      TEXT    NOT NULL,
    application_id          TEXT    NOT NULL,
    application_revision_id TEXT    NOT NULL,
    api                     TEXT    NOT NULL,
    asked_by                TEXT    NOT NULL,
    action                  TEXT    NOT NULL,
    rule                    TEXT    NOT NULL,
    decision                TEXT    NOT NULL,
    reason                  TEXT    NOT NULL,
    status                  TEXT    NOT NULL,
    context                 TEXT    NOT NULL,
    resource                TEXT    NOT NULL,
    user_id                 TEXT    NOT NULL,
    client_id               TEXT    NOT NULL,
    act                     TEXT,
    delegation_id           TEXT    NOT NULL,
    grantor                 TEXT    NOT NULL,
    scopes                  TEXT    NOT NULL,
    approval_id             TEXT,
    approval_status         TEXT    NOT NULL,
    approvals_required      INTEGER NOT NULL,
    approvals_given         INTEGER NOT NULL,
    outcome_detail          TEXT,
    created_at              INTEGER NOT NULL,
    updated_at              INTEGER NOT NULL,
    expires_at              INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_decisions_id CHECK (id <> ''),
    CONSTRAINT chk_decisions_decision CHECK (decision IN ('allow', 'deny', 'ask')),
    CONSTRAINT fk_decisions_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_decisions_id ON decisions (id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE UNIQUE INDEX uq_decisions_approval_id ON decisions (approval_id) WHERE approval_id IS NOT NULL;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX idx_decisions_lapse ON decisions (status, expires_at) WHERE status IN ('allowed', 'pending');
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE approval_answers (
    project_id  TEXT    NOT NULL,
    approval_id TEXT    NOT NULL,
    decision_id TEXT    NOT NULL,
    approver_id TEXT    NOT NULL,
    answer      TEXT    NOT NULL,
    method      TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, approval_id, approver_id),
    CONSTRAINT chk_approval_answers_answer CHECK (answer IN ('approve', 'decline')),
    CONSTRAINT fk_approval_answers_decision
        FOREIGN KEY (project_id, decision_id) REFERENCES decisions (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS approval_answers;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_decisions_lapse;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_decisions_approval_id;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_decisions_id;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS decisions;
-- +goose StatementEnd
