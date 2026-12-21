-- +goose Up
-- ADR 103 §4: a cell's outbox. What a cell owes the platform (a project's
-- summary after its name or origins changed, a project's deletion, the
-- request.api events of platform people) waits here until the platform
-- answers it with 2xx. item_key makes two items the same: a newer summary
-- replaces the waiting one (revision grows, so a send that read the older one
-- does not delete it), an event is kept once.
CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_outbox(
    seq BIGINT GENERATED ALWAYS AS IDENTITY
    , kind TEXT COLLATE "C" NOT NULL CHECK (kind IN ('summary', 'deletion', 'event'))
    , item_key TEXT COLLATE "C" NOT NULL CHECK (item_key <> '')
    , project_id TEXT COLLATE "C" NOT NULL CHECK (project_id <> '')
    , payload JSONB NOT NULL
    , revision BIGINT NOT NULL DEFAULT 1
    , attempts INTEGER NOT NULL DEFAULT 0
    , next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , last_error TEXT
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (seq)
    , UNIQUE (item_key)
);

CREATE INDEX IF NOT EXISTS cell_outbox_due
    ON zitadel_nextgen.cell_outbox (next_attempt_at, seq);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.cell_outbox;
