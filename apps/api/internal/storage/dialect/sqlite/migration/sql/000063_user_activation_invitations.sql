-- +goose Up
-- user_activation invitations bind to an existing user; invitation_login_url
-- is the app login page used when minting their links (ADR 086 amendment).
-- +goose StatementBegin
ALTER TABLE projects ADD COLUMN invitation_login_url TEXT
    CHECK (invitation_login_url IS NULL OR invitation_login_url <> '');
-- +goose StatementEnd

-- SQLite can't change a CHECK: rebuild invitations with the widened type list.
-- +goose StatementBegin
CREATE TABLE invitations_user_activation (
    project_id      TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    type            TEXT    NOT NULL,
    payload         TEXT    NOT NULL,
    metadata        TEXT,
    status          TEXT    NOT NULL DEFAULT 'pending',
    created_by      TEXT,
    created_by_type TEXT,
    created_at      INTEGER NOT NULL,
    expires_at      INTEGER NOT NULL,
    journey_id      TEXT    NOT NULL,
    responded_by    TEXT,
    responded_at    INTEGER,
    token_hash      TEXT    NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_invitations_id CHECK (id <> ''),
    CONSTRAINT chk_invitations_type CHECK (type IN ('project_member', 'user_activation')),
    CONSTRAINT chk_invitations_payload CHECK (json_type(payload) = 'object'),
    CONSTRAINT chk_invitations_status CHECK (status IN ('pending', 'accepted', 'rejected')),
    CONSTRAINT chk_invitations_journey_id CHECK (journey_id <> ''),
    CONSTRAINT chk_invitations_token_hash CHECK (length(token_hash) = 64),
    CONSTRAINT chk_invitations_responded CHECK (
        (status <> 'pending') = (responded_by IS NOT NULL AND responded_at IS NOT NULL)
    ),
    CONSTRAINT fk_invitations_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO invitations_user_activation
    (project_id, id, type, payload, metadata, status, created_by, created_by_type,
     created_at, expires_at, journey_id, responded_by, responded_at, token_hash)
SELECT project_id, id, type, payload, metadata, status, created_by, created_by_type,
     created_at, expires_at, journey_id, responded_by, responded_at, token_hash
FROM invitations;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE invitations;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE invitations_user_activation RENAME TO invitations;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_invitations_token_hash
    ON invitations (token_hash);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_invitations_project_created_at
    ON invitations (project_id, created_at DESC, id DESC);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_invitations_project_status_expires_at
    ON invitations (project_id, status, expires_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_invitations_project_type_user
    ON invitations (project_id, type, (json_extract(payload, '$.user_id')))
    WHERE type = 'user_activation' AND status = 'pending';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_invitations_project_type_user;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE invitations_project_member_only (
    project_id      TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    type            TEXT    NOT NULL,
    payload         TEXT    NOT NULL,
    metadata        TEXT,
    status          TEXT    NOT NULL DEFAULT 'pending',
    created_by      TEXT,
    created_by_type TEXT,
    created_at      INTEGER NOT NULL,
    expires_at      INTEGER NOT NULL,
    journey_id      TEXT    NOT NULL,
    responded_by    TEXT,
    responded_at    INTEGER,
    token_hash      TEXT    NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_invitations_id CHECK (id <> ''),
    CONSTRAINT chk_invitations_type CHECK (type IN ('project_member')),
    CONSTRAINT chk_invitations_payload CHECK (json_type(payload) = 'object'),
    CONSTRAINT chk_invitations_status CHECK (status IN ('pending', 'accepted', 'rejected')),
    CONSTRAINT chk_invitations_journey_id CHECK (journey_id <> ''),
    CONSTRAINT chk_invitations_token_hash CHECK (length(token_hash) = 64),
    CONSTRAINT chk_invitations_responded CHECK (
        (status <> 'pending') = (responded_by IS NOT NULL AND responded_at IS NOT NULL)
    ),
    CONSTRAINT fk_invitations_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO invitations_project_member_only
    (project_id, id, type, payload, metadata, status, created_by, created_by_type,
     created_at, expires_at, journey_id, responded_by, responded_at, token_hash)
SELECT project_id, id, type, payload, metadata, status, created_by, created_by_type,
     created_at, expires_at, journey_id, responded_by, responded_at, token_hash
FROM invitations
WHERE type = 'project_member';
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE invitations;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE invitations_project_member_only RENAME TO invitations;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_invitations_token_hash
    ON invitations (token_hash);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_invitations_project_created_at
    ON invitations (project_id, created_at DESC, id DESC);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_invitations_project_status_expires_at
    ON invitations (project_id, status, expires_at);
-- +goose StatementEnd

-- Match Postgres Down: clear the column this migration added so Up→Down→Up
-- does not fail with duplicate column name.
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN invitation_login_url;
-- +goose StatementEnd
