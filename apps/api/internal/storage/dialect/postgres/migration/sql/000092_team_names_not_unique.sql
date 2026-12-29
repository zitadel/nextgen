-- +goose Up
-- A team is known by its id. A sign-up names a team after its person, and two
-- people may share a name, so a name is no longer the project's to give once.
DROP INDEX zitadel_nextgen.uq_teams_project_name;

-- +goose Down
CREATE UNIQUE INDEX uq_teams_project_name
    ON zitadel_nextgen.teams (project_id, lower(name));
