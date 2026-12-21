-- +goose Up
-- The resource each flow definition, schema and branding row is a revision
-- of. See the postgres peer (000083_resource_ids.sql). SQLite runs no server
-- beside its migration, so it needs no triggers.

ALTER TABLE flow_definitions ADD COLUMN flow_definition_id TEXT NOT NULL DEFAULT '';
ALTER TABLE json_schemas ADD COLUMN schema_id TEXT NOT NULL DEFAULT '';
ALTER TABLE branding ADD COLUMN branding_id TEXT NOT NULL DEFAULT '';

UPDATE flow_definitions
SET flow_definition_id = (
    SELECT o.id FROM flow_definitions o
    WHERE o.project_id = flow_definitions.project_id AND o.name = flow_definitions.name
    ORDER BY o.created_at, o.id
    LIMIT 1
);

UPDATE json_schemas
SET schema_id = COALESCE((
    SELECT o.url FROM json_schemas o
    WHERE o.project_id = json_schemas.project_id AND o.object_type = json_schemas.object_type
    ORDER BY o.created_at, o.url
    LIMIT 1
), url);

-- In (created_at, id) order, each branding row lands at least a nanosecond
-- after the one before it.
UPDATE branding
SET created_at = t.spaced
FROM (
    SELECT project_id, id,
        MAX(created_at - place) OVER (
            PARTITION BY project_id ORDER BY created_at, id ROWS UNBOUNDED PRECEDING
        ) + place AS spaced
    FROM (
        SELECT project_id, id, created_at,
            row_number() OVER (PARTITION BY project_id ORDER BY created_at, id) AS place
        FROM branding
    ) AS ranked
) AS t
WHERE t.project_id = branding.project_id AND t.id = branding.id AND t.spaced <> branding.created_at;

UPDATE branding
SET branding_id = (
    SELECT o.id FROM branding o
    WHERE o.project_id = branding.project_id
    ORDER BY o.created_at, o.id
    LIMIT 1
);

UPDATE search_entries
SET resource_id = (
    SELECT f.flow_definition_id FROM flow_definitions f
    WHERE f.project_id = search_entries.project_id AND f.id = search_entries.resource_id
)
WHERE resource_kind = 'flow_definition' AND EXISTS (
    SELECT 1 FROM flow_definitions f
    WHERE f.project_id = search_entries.project_id AND f.id = search_entries.resource_id
);

UPDATE search_entries
SET resource_id = (
    SELECT s.schema_id FROM json_schemas s
    WHERE s.project_id = search_entries.project_id AND s.url = search_entries.resource_id
)
WHERE resource_kind = 'schema' AND EXISTS (
    SELECT 1 FROM json_schemas s
    WHERE s.project_id = search_entries.project_id AND s.url = search_entries.resource_id
);

CREATE UNIQUE INDEX idx_flow_definitions_resource_revision
    ON flow_definitions (project_id, flow_definition_id, created_at);
CREATE UNIQUE INDEX idx_json_schemas_resource_revision
    ON json_schemas (project_id, schema_id, created_at);
CREATE UNIQUE INDEX idx_branding_resource_revision
    ON branding (project_id, branding_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS idx_branding_resource_revision;
DROP INDEX IF EXISTS idx_json_schemas_resource_revision;
DROP INDEX IF EXISTS idx_flow_definitions_resource_revision;
ALTER TABLE branding DROP COLUMN branding_id;
ALTER TABLE json_schemas DROP COLUMN schema_id;
ALTER TABLE flow_definitions DROP COLUMN flow_definition_id;
