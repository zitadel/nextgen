-- +goose Up
-- A project's own event destinations (agent-authority.md §6): a webhook or an
-- OTLP/HTTP endpoint, with where its delivery stands. The cursor is the last
-- event delivered, keyset-ordered like the events list.
CREATE TABLE zitadel_nextgen.destinations (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , name TEXT NOT NULL CHECK (name <> '')
    , type TEXT NOT NULL CHECK (type IN ('webhook', 'otlp'))
    , url TEXT NOT NULL CHECK (url <> '')
    , encrypted_secret TEXT
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , cursor_created_at TIMESTAMPTZ NOT NULL
    , cursor_event_id TEXT COLLATE "C" NOT NULL DEFAULT ''
    , last_delivered_at TIMESTAMPTZ
    , last_error TEXT
    , last_error_at TIMESTAMPTZ
    , failing_since TIMESTAMPTZ
    , attempts INTEGER NOT NULL DEFAULT 0
    , next_attempt_at TIMESTAMPTZ
    , paused_at TIMESTAMPTZ
    , PRIMARY KEY (project_id, id)
    , UNIQUE (project_id, name)
);

-- The delivery job reads the destinations due.
CREATE INDEX idx_destinations_due
    ON zitadel_nextgen.destinations (next_attempt_at)
    WHERE paused_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.destinations;
