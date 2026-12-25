-- +goose Up
-- See the postgres peer (000088_delete_session_user_agents.sql).
-- +goose StatementBegin
CREATE TRIGGER trg_sessions_delete_user_agent
AFTER DELETE ON sessions
FOR EACH ROW WHEN OLD.user_agent_id IS NOT NULL
BEGIN
    DELETE FROM user_agents
        WHERE project_id = OLD.project_id AND id = OLD.user_agent_id
        AND NOT EXISTS (
            SELECT 1 FROM sessions
            WHERE project_id = OLD.project_id AND user_agent_id = OLD.user_agent_id
        );
END;
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM user_agents
    WHERE NOT EXISTS (
        SELECT 1 FROM sessions s
        WHERE s.project_id = user_agents.project_id AND s.user_agent_id = user_agents.id
    );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER trg_sessions_delete_user_agent;
-- +goose StatementEnd
