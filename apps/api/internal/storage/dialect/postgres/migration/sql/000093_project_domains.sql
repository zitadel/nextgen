-- +goose Up
-- The hostnames a project serves its login on (ADR 104). A hostname may be
-- pending in several projects and is verified in one: the partial unique index
-- is what makes a hostname name one project. A name the deployment gave the
-- project has an empty verification_token: there is nothing to prove.
CREATE TABLE zitadel_nextgen.project_domains (
    project_id TEXT COLLATE "C" NOT NULL
    , id TEXT COLLATE "C" NOT NULL
    , hostname TEXT COLLATE "C" NOT NULL CHECK (hostname <> '')
    , verification_token TEXT COLLATE "C" NOT NULL
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()
    , verified_at TIMESTAMPTZ
    , PRIMARY KEY (project_id, id)
    , UNIQUE (project_id, hostname)
    , FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX idx_project_domains_verified_hostname
    ON zitadel_nextgen.project_domains (hostname) WHERE verified_at IS NOT NULL;

-- +goose Down
DROP TABLE zitadel_nextgen.project_domains;
