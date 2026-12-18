-- +goose Up
-- See the postgres peer (000076_role_assignments.sql). Scopes and payloads
-- are JSON text here.

-- +goose StatementBegin
UPDATE events
SET event_type = CASE event_type
    WHEN 'authz.granted' THEN 'role_assignment.created'
    WHEN 'authz.revoked' THEN 'role_assignment.deleted'
END
WHERE event_type IN ('authz.granted', 'authz.revoked');
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE events
SET payload = json_set(json_remove(payload, '$.relation'), '$.role', json_extract(payload, '$.relation'))
WHERE event_type IN ('role_assignment.created', 'role_assignment.deleted')
    AND json_type(payload, '$.relation') IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE events
SET payload = json_set(json_remove(payload, '$.project_member.relation'), '$.project_member.role',
    json_extract(payload, '$.project_member.relation'))
WHERE event_type LIKE 'invitation.%'
    AND json_type(payload, '$.project_member.relation') IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE tokens
SET scope = (
        SELECT json_group_array(CASE value
            WHEN 'grant.create' THEN 'role_assignment.create'
            WHEN 'grant.read' THEN 'role_assignment.read'
            WHEN 'grant.delete' THEN 'role_assignment.delete'
            ELSE value
        END)
        FROM json_each(tokens.scope)
    )
WHERE EXISTS (SELECT 1 FROM json_each(tokens.scope) WHERE value IN ('grant.create', 'grant.read', 'grant.delete'));
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE consents
SET scopes = (
        SELECT json_group_array(CASE value
            WHEN 'grant.create' THEN 'role_assignment.create'
            WHEN 'grant.read' THEN 'role_assignment.read'
            WHEN 'grant.delete' THEN 'role_assignment.delete'
            ELSE value
        END)
        FROM json_each(consents.scopes)
    )
    , declined_scopes = (
        SELECT json_group_array(CASE value
            WHEN 'grant.create' THEN 'role_assignment.create'
            WHEN 'grant.read' THEN 'role_assignment.read'
            WHEN 'grant.delete' THEN 'role_assignment.delete'
            ELSE value
        END)
        FROM json_each(consents.declined_scopes)
    )
WHERE EXISTS (SELECT 1 FROM json_each(consents.scopes) WHERE value IN ('grant.create', 'grant.read', 'grant.delete'))
    OR EXISTS (SELECT 1 FROM json_each(consents.declined_scopes) WHERE value IN ('grant.create', 'grant.read', 'grant.delete'));
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE auth_requests
SET scopes = (
        SELECT json_group_array(CASE value
            WHEN 'grant.create' THEN 'role_assignment.create'
            WHEN 'grant.read' THEN 'role_assignment.read'
            WHEN 'grant.delete' THEN 'role_assignment.delete'
            ELSE value
        END)
        FROM json_each(auth_requests.scopes)
    )
WHERE EXISTS (SELECT 1 FROM json_each(auth_requests.scopes) WHERE value IN ('grant.create', 'grant.read', 'grant.delete'));
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE delegations
SET scopes = (
        SELECT json_group_array(CASE value
            WHEN 'grant.create' THEN 'role_assignment.create'
            WHEN 'grant.read' THEN 'role_assignment.read'
            WHEN 'grant.delete' THEN 'role_assignment.delete'
            ELSE value
        END)
        FROM json_each(delegations.scopes)
    )
WHERE EXISTS (SELECT 1 FROM json_each(delegations.scopes) WHERE value IN ('grant.create', 'grant.read', 'grant.delete'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE events
SET payload = json_set(json_remove(payload, '$.project_member.role'), '$.project_member.relation',
    json_extract(payload, '$.project_member.role'))
WHERE event_type LIKE 'invitation.%'
    AND json_type(payload, '$.project_member.role') IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE events
SET payload = json_set(json_remove(payload, '$.role'), '$.relation', json_extract(payload, '$.role'))
WHERE event_type IN ('role_assignment.created', 'role_assignment.deleted')
    AND json_type(payload, '$.role') IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE events
SET event_type = CASE event_type
    WHEN 'role_assignment.created' THEN 'authz.granted'
    WHEN 'role_assignment.deleted' THEN 'authz.revoked'
END
WHERE event_type IN ('role_assignment.created', 'role_assignment.deleted');
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE tokens
SET scope = (
        SELECT json_group_array(CASE value
            WHEN 'role_assignment.create' THEN 'grant.create'
            WHEN 'role_assignment.read' THEN 'grant.read'
            WHEN 'role_assignment.delete' THEN 'grant.delete'
            ELSE value
        END)
        FROM json_each(tokens.scope)
    )
WHERE EXISTS (SELECT 1 FROM json_each(tokens.scope) WHERE value IN ('role_assignment.create', 'role_assignment.read', 'role_assignment.delete'));
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE consents
SET scopes = (
        SELECT json_group_array(CASE value
            WHEN 'role_assignment.create' THEN 'grant.create'
            WHEN 'role_assignment.read' THEN 'grant.read'
            WHEN 'role_assignment.delete' THEN 'grant.delete'
            ELSE value
        END)
        FROM json_each(consents.scopes)
    )
    , declined_scopes = (
        SELECT json_group_array(CASE value
            WHEN 'role_assignment.create' THEN 'grant.create'
            WHEN 'role_assignment.read' THEN 'grant.read'
            WHEN 'role_assignment.delete' THEN 'grant.delete'
            ELSE value
        END)
        FROM json_each(consents.declined_scopes)
    )
WHERE EXISTS (SELECT 1 FROM json_each(consents.scopes) WHERE value IN ('role_assignment.create', 'role_assignment.read', 'role_assignment.delete'))
    OR EXISTS (SELECT 1 FROM json_each(consents.declined_scopes) WHERE value IN ('role_assignment.create', 'role_assignment.read', 'role_assignment.delete'));
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE auth_requests
SET scopes = (
        SELECT json_group_array(CASE value
            WHEN 'role_assignment.create' THEN 'grant.create'
            WHEN 'role_assignment.read' THEN 'grant.read'
            WHEN 'role_assignment.delete' THEN 'grant.delete'
            ELSE value
        END)
        FROM json_each(auth_requests.scopes)
    )
WHERE EXISTS (SELECT 1 FROM json_each(auth_requests.scopes) WHERE value IN ('role_assignment.create', 'role_assignment.read', 'role_assignment.delete'));
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE delegations
SET scopes = (
        SELECT json_group_array(CASE value
            WHEN 'role_assignment.create' THEN 'grant.create'
            WHEN 'role_assignment.read' THEN 'grant.read'
            WHEN 'role_assignment.delete' THEN 'grant.delete'
            ELSE value
        END)
        FROM json_each(delegations.scopes)
    )
WHERE EXISTS (SELECT 1 FROM json_each(delegations.scopes) WHERE value IN ('role_assignment.create', 'role_assignment.read', 'role_assignment.delete'));
-- +goose StatementEnd
