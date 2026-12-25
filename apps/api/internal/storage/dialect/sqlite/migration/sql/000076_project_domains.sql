-- +goose Up
-- See the postgres peer (000089_project_domains.sql).
-- +goose StatementBegin
CREATE TABLE project_domains (
    project_id TEXT NOT NULL
    , id TEXT NOT NULL
    , hostname TEXT NOT NULL CHECK (hostname <> '')
    , verification_token TEXT NOT NULL CHECK (verification_token <> '')
    , created_at INTEGER NOT NULL
    , verified_at INTEGER
    , PRIMARY KEY (project_id, id)
    , UNIQUE (project_id, hostname)
    , FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX idx_project_domains_verified_hostname
    ON project_domains (hostname) WHERE verified_at IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE project_domains;
-- +goose StatementEnd
