-- +goose Up
-- docs/design/api/on-ramp.md §5: a project's own authorization model and the
-- relations it writes about its own objects.
--
-- One immutable revision of a project's authorization model, the OpenFGA DSL
-- its login config carries under `authorization`. The login config is the
-- only writer and pins a revision under kind authorization.
CREATE TABLE zitadel_nextgen.authorization_models (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id         TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , model      TEXT NOT NULL CHECK (model <> '')
    , created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()

    , PRIMARY KEY (project_id, id)
);

-- A build reuses the newest revision with the same model.
CREATE INDEX idx_authorization_models_project_created_at
    ON zitadel_nextgen.authorization_models (project_id, created_at DESC, id DESC);

-- One relation: subject holds relation on object. subject_relation is
-- 'member' for the members of a team, else ''. A relation has no id of its
-- own: it is the whole row.
CREATE TABLE zitadel_nextgen.relation_tuples (
    project_id       TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , object_type      TEXT COLLATE "C" NOT NULL CHECK (object_type <> '')
    , object_id        TEXT COLLATE "C" NOT NULL CHECK (object_id <> '')
    , relation         TEXT COLLATE "C" NOT NULL CHECK (relation <> '')
    , subject_type     TEXT COLLATE "C" NOT NULL CHECK (subject_type <> '')
    , subject_id       TEXT COLLATE "C" NOT NULL CHECK (subject_id <> '')
    , subject_relation TEXT COLLATE "C" NOT NULL DEFAULT ''
    , created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()

    , PRIMARY KEY (project_id, object_type, object_id, relation, subject_type, subject_id, subject_relation)
);

-- Queries by subject ("what does this user hold"), and the count a model
-- change runs for a type used as a subject.
CREATE INDEX idx_relation_tuples_subject
    ON zitadel_nextgen.relation_tuples (project_id, subject_type, subject_id, subject_relation);

-- +goose Down
DROP INDEX IF EXISTS zitadel_nextgen.idx_relation_tuples_subject;
DROP TABLE IF EXISTS zitadel_nextgen.relation_tuples;
DROP INDEX IF EXISTS zitadel_nextgen.idx_authorization_models_project_created_at;
DROP TABLE IF EXISTS zitadel_nextgen.authorization_models;
