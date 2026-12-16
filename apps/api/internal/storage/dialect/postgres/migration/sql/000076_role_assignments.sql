-- +goose Up
-- Grants are called role assignments on the wire (ADR 099): their events are
-- role_assignment.created and role_assignment.deleted, and their scopes
-- role_assignment.create, .read and .delete. Stored events and the scopes
-- that personal access tokens, project secrets, consents, delegations and
-- pending sign-ins hold follow, so each keeps the access it was given. An
-- issued access token is held by its client, out of reach here, and is
-- refused on role assignments until it expires; a refresh token is renamed
-- when it is used (service.currentScopeNames). An event written after this
-- ran, by a deployment still on the old code, reads under the new names
-- (events.MarshalWire). Other events keep what happened as it was recorded
-- (scopes in auth.token.issued, operation ids in request.api).
UPDATE zitadel_nextgen.events
SET event_type = CASE event_type
    WHEN 'authz.granted' THEN 'role_assignment.created'
    WHEN 'authz.revoked' THEN 'role_assignment.deleted'
END
WHERE event_type IN ('authz.granted', 'authz.revoked');

-- The payloads name the role as role, like the API.
UPDATE zitadel_nextgen.events
SET payload = (payload - 'relation') || jsonb_build_object('role', payload -> 'relation')
WHERE event_type IN ('role_assignment.created', 'role_assignment.deleted')
    AND payload ? 'relation';

UPDATE zitadel_nextgen.events
SET payload = jsonb_set(payload, '{project_member}',
    ((payload -> 'project_member') - 'relation')
        || jsonb_build_object('role', payload -> 'project_member' -> 'relation'))
WHERE event_type LIKE 'invitation.%'
    AND payload -> 'project_member' ? 'relation';

UPDATE zitadel_nextgen.tokens
SET scope = array_replace(array_replace(array_replace(scope,
    'grant.create', 'role_assignment.create'),
    'grant.read', 'role_assignment.read'),
    'grant.delete', 'role_assignment.delete')
WHERE scope && ARRAY['grant.create', 'grant.read', 'grant.delete'];

UPDATE zitadel_nextgen.consents
SET scopes = array_replace(array_replace(array_replace(scopes,
        'grant.create', 'role_assignment.create'),
        'grant.read', 'role_assignment.read'),
        'grant.delete', 'role_assignment.delete')
    , declined_scopes = array_replace(array_replace(array_replace(declined_scopes,
        'grant.create', 'role_assignment.create'),
        'grant.read', 'role_assignment.read'),
        'grant.delete', 'role_assignment.delete')
WHERE scopes && ARRAY['grant.create', 'grant.read', 'grant.delete']
    OR declined_scopes && ARRAY['grant.create', 'grant.read', 'grant.delete'];

UPDATE zitadel_nextgen.auth_requests
SET scopes = array_replace(array_replace(array_replace(scopes,
    'grant.create', 'role_assignment.create'),
    'grant.read', 'role_assignment.read'),
    'grant.delete', 'role_assignment.delete')
WHERE scopes && ARRAY['grant.create', 'grant.read', 'grant.delete'];

UPDATE zitadel_nextgen.delegations
SET scopes = array_replace(array_replace(array_replace(scopes,
    'grant.create', 'role_assignment.create'),
    'grant.read', 'role_assignment.read'),
    'grant.delete', 'role_assignment.delete')
WHERE scopes && ARRAY['grant.create', 'grant.read', 'grant.delete'];

-- +goose Down
UPDATE zitadel_nextgen.events
SET payload = jsonb_set(payload, '{project_member}',
    ((payload -> 'project_member') - 'role')
        || jsonb_build_object('relation', payload -> 'project_member' -> 'role'))
WHERE event_type LIKE 'invitation.%'
    AND payload -> 'project_member' ? 'role';

UPDATE zitadel_nextgen.events
SET payload = (payload - 'role') || jsonb_build_object('relation', payload -> 'role')
WHERE event_type IN ('role_assignment.created', 'role_assignment.deleted')
    AND payload ? 'role';

UPDATE zitadel_nextgen.events
SET event_type = CASE event_type
    WHEN 'role_assignment.created' THEN 'authz.granted'
    WHEN 'role_assignment.deleted' THEN 'authz.revoked'
END
WHERE event_type IN ('role_assignment.created', 'role_assignment.deleted');

UPDATE zitadel_nextgen.tokens
SET scope = array_replace(array_replace(array_replace(scope,
    'role_assignment.create', 'grant.create'),
    'role_assignment.read', 'grant.read'),
    'role_assignment.delete', 'grant.delete')
WHERE scope && ARRAY['role_assignment.create', 'role_assignment.read', 'role_assignment.delete'];

UPDATE zitadel_nextgen.consents
SET scopes = array_replace(array_replace(array_replace(scopes,
        'role_assignment.create', 'grant.create'),
        'role_assignment.read', 'grant.read'),
        'role_assignment.delete', 'grant.delete')
    , declined_scopes = array_replace(array_replace(array_replace(declined_scopes,
        'role_assignment.create', 'grant.create'),
        'role_assignment.read', 'grant.read'),
        'role_assignment.delete', 'grant.delete')
WHERE scopes && ARRAY['role_assignment.create', 'role_assignment.read', 'role_assignment.delete']
    OR declined_scopes && ARRAY['role_assignment.create', 'role_assignment.read', 'role_assignment.delete'];

UPDATE zitadel_nextgen.auth_requests
SET scopes = array_replace(array_replace(array_replace(scopes,
    'role_assignment.create', 'grant.create'),
    'role_assignment.read', 'grant.read'),
    'role_assignment.delete', 'grant.delete')
WHERE scopes && ARRAY['role_assignment.create', 'role_assignment.read', 'role_assignment.delete'];

UPDATE zitadel_nextgen.delegations
SET scopes = array_replace(array_replace(array_replace(scopes,
    'role_assignment.create', 'grant.create'),
    'role_assignment.read', 'grant.read'),
    'role_assignment.delete', 'grant.delete')
WHERE scopes && ARRAY['role_assignment.create', 'role_assignment.read', 'role_assignment.delete'];
