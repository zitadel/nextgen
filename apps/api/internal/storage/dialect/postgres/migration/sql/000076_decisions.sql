-- +goose Up
-- What Zitadel decided when an API asked about an action, and what became of
-- it (docs/design/api/agent-authority.md §3, §4). The decision's approval,
-- when its rule asked, shares the row: it belongs to one decision and is
-- bound to what it asked. id and approval_id are unique across projects, as
-- the runtime calls name only them. application_revision_id is the revision
-- whose rules decided. user_id, client_id and the delegation have no FK: the
-- record outlives what it names.
CREATE TABLE zitadel_nextgen.decisions (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , application_id TEXT COLLATE "C" NOT NULL
    , application_revision_id TEXT COLLATE "C" NOT NULL
    , api TEXT COLLATE "C" NOT NULL
    , asked_by TEXT COLLATE "C" NOT NULL
    , action TEXT COLLATE "C" NOT NULL
    , rule TEXT COLLATE "C" NOT NULL
    , decision TEXT COLLATE "C" NOT NULL CHECK (decision IN ('allow', 'deny', 'ask'))
    , reason TEXT COLLATE "C" NOT NULL
    , status TEXT COLLATE "C" NOT NULL
    , context JSONB NOT NULL
    , resource TEXT NOT NULL
    , user_id TEXT COLLATE "C" NOT NULL
    , client_id TEXT COLLATE "C" NOT NULL
    , act JSONB
    , delegation_id TEXT COLLATE "C" NOT NULL
    , grantor TEXT COLLATE "C" NOT NULL
    , scopes TEXT[] NOT NULL
    , approval_id TEXT COLLATE "C"
    , approval_status TEXT COLLATE "C" NOT NULL
    , approvals_required INT NOT NULL
    , approvals_given INT NOT NULL
    , outcome_detail JSONB
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , expires_at TIMESTAMPTZ NOT NULL

    , PRIMARY KEY (project_id, id)
);

CREATE UNIQUE INDEX uq_decisions_id ON zitadel_nextgen.decisions (id);
CREATE UNIQUE INDEX uq_decisions_approval_id
    ON zitadel_nextgen.decisions (approval_id) WHERE approval_id IS NOT NULL;
-- The job that ends lapsed decisions reads the ones still open.
CREATE INDEX idx_decisions_lapse
    ON zitadel_nextgen.decisions (status, expires_at)
    WHERE status IN ('allowed', 'pending');

-- One answer per person to an approval.
CREATE TABLE zitadel_nextgen.approval_answers (
    project_id TEXT COLLATE "C" NOT NULL
    , approval_id TEXT COLLATE "C" NOT NULL
    , decision_id TEXT COLLATE "C" NOT NULL
    , approver_id TEXT COLLATE "C" NOT NULL
    , answer TEXT COLLATE "C" NOT NULL CHECK (answer IN ('approve', 'decline'))
    , method TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, approval_id, approver_id)
    , FOREIGN KEY (project_id, decision_id)
        REFERENCES zitadel_nextgen.decisions (project_id, id)
        ON DELETE CASCADE
);

-- +goose Down
DROP TABLE IF EXISTS zitadel_nextgen.approval_answers;
DROP TABLE IF EXISTS zitadel_nextgen.decisions;
