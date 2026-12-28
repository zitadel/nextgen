-- +goose Up
-- A session's user agent holds the person's IP address and browser, but
-- nothing deleted it with the session. A trigger does, because sessions end in
-- several ways: sign-out, expiry, and the cascade from a deleted user.
-- +goose StatementBegin
CREATE FUNCTION zitadel_nextgen.delete_session_user_agent()
RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM zitadel_nextgen.user_agents
        WHERE project_id = OLD.project_id AND id = OLD.user_agent_id
        AND NOT EXISTS (
            SELECT 1 FROM zitadel_nextgen.sessions
            WHERE project_id = OLD.project_id AND user_agent_id = OLD.user_agent_id
        );
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_sessions_delete_user_agent
AFTER DELETE ON zitadel_nextgen.sessions
FOR EACH ROW WHEN (OLD.user_agent_id IS NOT NULL)
EXECUTE FUNCTION zitadel_nextgen.delete_session_user_agent();

-- The ones earlier sessions left behind.
DELETE FROM zitadel_nextgen.user_agents ua
    WHERE NOT EXISTS (
        SELECT 1 FROM zitadel_nextgen.sessions s
        WHERE s.project_id = ua.project_id AND s.user_agent_id = ua.id
    );

-- +goose Down
DROP TRIGGER IF EXISTS trg_sessions_delete_user_agent ON zitadel_nextgen.sessions;
DROP FUNCTION IF EXISTS zitadel_nextgen.delete_session_user_agent();
