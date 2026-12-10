-- +goose Up
-- A team connection's issuer, copied from its document, where it never
-- changes: the token endpoint trusts assertions of an enabled team
-- connection's issuer and finds the connection by it.
ALTER TABLE team_connections ADD COLUMN issuer TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_team_connections_issuer ON team_connections (project_id, issuer);

-- +goose Down
DROP INDEX IF EXISTS idx_team_connections_issuer;
ALTER TABLE team_connections DROP COLUMN issuer;
