-- +goose Up
-- One immutable revision of how a project sends mail (the login config's
-- `email`, on-ramp.md §4). A login config is the only writer and pins a
-- revision under kind email.
CREATE TABLE zitadel_nextgen.email_settings (
    project_id   TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id         TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , definition JSONB NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    , PRIMARY KEY (project_id, id)
);

CREATE INDEX idx_email_settings_project_created_at
    ON zitadel_nextgen.email_settings (project_id, created_at DESC, id DESC);

-- A project's dev inbox: what it would have sent while unclaimed or without
-- an email provider, kept 24 hours. A write deletes the project's expired
-- messages, so no job sweeps it.
CREATE TABLE zitadel_nextgen.dev_inbox_messages (
    project_id   TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id         TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , user_id    TEXT COLLATE "C" NOT NULL DEFAULT ''
    , template   TEXT NOT NULL
    , sender     TEXT NOT NULL
    , recipient  TEXT NOT NULL
    , subject    TEXT NOT NULL
    , text_body  TEXT NOT NULL
    , html_body  TEXT NOT NULL
    , code       TEXT NOT NULL DEFAULT ''
    , link       TEXT NOT NULL DEFAULT ''
    , created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    , PRIMARY KEY (project_id, id)
);

CREATE INDEX idx_dev_inbox_messages_project_created_at
    ON zitadel_nextgen.dev_inbox_messages (project_id, created_at DESC, id DESC);

-- The address a user proved they control, with an email code or because the
-- app that imported or vouched for them said so. The user's email is
-- verified while its attribute still holds this address, so changing the
-- email needs no reset here.
CREATE TABLE zitadel_nextgen.user_verified_emails (
    project_id    TEXT COLLATE "C" NOT NULL
    , user_id     TEXT COLLATE "C" NOT NULL
    , email       TEXT NOT NULL
    , verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    , PRIMARY KEY (project_id, user_id)
    , FOREIGN KEY (project_id, user_id)
        REFERENCES zitadel_nextgen.users (project_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.user_verified_emails;
DROP TABLE IF EXISTS zitadel_nextgen.dev_inbox_messages;
DROP TABLE IF EXISTS zitadel_nextgen.email_settings;
