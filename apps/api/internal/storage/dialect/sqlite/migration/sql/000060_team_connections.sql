-- +goose Up
-- +goose StatementBegin
-- A team's own sign-in; see the postgres migration (000072_team_connections.sql).
-- Times are unix nanos set in Go.
CREATE TABLE team_connections (
    project_id      TEXT    NOT NULL,
    team_id         TEXT    NOT NULL,
    connection_id   TEXT    NOT NULL,
    enabled         INTEGER NOT NULL,
    client_secret   TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL,
    PRIMARY KEY (project_id, team_id),
    CONSTRAINT chk_team_connections_client_secret CHECK (client_secret <> ''),
    CONSTRAINT fk_team_connections_team
        FOREIGN KEY (project_id, team_id) REFERENCES teams (project_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_team_connections_connection
        FOREIGN KEY (project_id, connection_id) REFERENCES idp_connections (project_id, id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX uq_team_connections_connection ON team_connections (project_id, connection_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE team_connection_domains (
    project_id  TEXT NOT NULL,
    domain      TEXT NOT NULL,
    team_id     TEXT NOT NULL,
    PRIMARY KEY (project_id, domain),
    CONSTRAINT chk_team_connection_domains_domain CHECK (domain <> ''),
    CONSTRAINT fk_team_connection_domains_connection
        FOREIGN KEY (project_id, team_id) REFERENCES team_connections (project_id, team_id) ON DELETE CASCADE
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_team_connection_domains_team ON team_connection_domains (project_id, team_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_team_connection_domains_team;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS team_connection_domains;
-- +goose StatementEnd
-- +goose StatementBegin
DROP INDEX IF EXISTS uq_team_connections_connection;
-- +goose StatementEnd
-- +goose StatementBegin
DROP TABLE IF EXISTS team_connections;
-- +goose StatementEnd
