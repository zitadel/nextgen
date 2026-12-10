-- +goose Up
-- docs/design/api/on-ramp.md §5: see the postgres migration. created_at is
-- unix nanos stamped in Go, as everywhere else in this dialect.
-- +goose StatementBegin
CREATE TABLE authorization_models (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    model       TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_authorization_models_id CHECK (id <> ''),
    CONSTRAINT chk_authorization_models_model CHECK (model <> ''),
    CONSTRAINT fk_authorization_models_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_authorization_models_project_created_at
    ON authorization_models (project_id, created_at DESC, id DESC);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE relation_tuples (
    project_id        TEXT    NOT NULL,
    object_type       TEXT    NOT NULL,
    object_id         TEXT    NOT NULL,
    relation          TEXT    NOT NULL,
    subject_type      TEXT    NOT NULL,
    subject_id        TEXT    NOT NULL,
    subject_relation  TEXT    NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL,
    PRIMARY KEY (project_id, object_type, object_id, relation, subject_type, subject_id, subject_relation),
    CONSTRAINT chk_relation_tuples_object_type CHECK (object_type <> ''),
    CONSTRAINT chk_relation_tuples_object_id CHECK (object_id <> ''),
    CONSTRAINT chk_relation_tuples_relation CHECK (relation <> ''),
    CONSTRAINT chk_relation_tuples_subject_type CHECK (subject_type <> ''),
    CONSTRAINT chk_relation_tuples_subject_id CHECK (subject_id <> ''),
    CONSTRAINT fk_relation_tuples_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_relation_tuples_subject
    ON relation_tuples (project_id, subject_type, subject_id, subject_relation);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_relation_tuples_subject;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS relation_tuples;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_authorization_models_project_created_at;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS authorization_models;
-- +goose StatementEnd
