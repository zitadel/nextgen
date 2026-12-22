-- +goose Up
-- contract: unused since b07c7d5750704cf4918dbf8d34f735b4ec9b4c39 the previous server cannot read flow definitions, schemas or branding while this release rolls out: their tables are renamed under it, and that short outage was accepted.
--
-- Flow definitions, schemas and branding take the two tables of an IdP
-- connection (000022_idp_connections.sql): one row per resource, one per
-- revision. The rows stored so far are the revisions and keep their ids; the
-- oldest one of each handle gives the resource its id. A schema without an
-- object type is a resource of its own.

ALTER TABLE zitadel_nextgen.flow_definitions RENAME TO flow_definition_revisions;
ALTER TABLE zitadel_nextgen.flow_definition_revisions
    RENAME CONSTRAINT flow_definitions_pkey TO flow_definition_revisions_pkey;
ALTER TABLE zitadel_nextgen.flow_definition_revisions
    RENAME CONSTRAINT flow_definitions_id_check TO flow_definition_revisions_id_check;
ALTER TABLE zitadel_nextgen.flow_definition_revisions
    RENAME CONSTRAINT flow_definitions_schema_version_check TO flow_definition_revisions_schema_version_check;
ALTER INDEX zitadel_nextgen.idx_flow_definitions_project_purposes
    RENAME TO idx_flow_definition_revisions_project_purposes;

ALTER TABLE zitadel_nextgen.json_schemas RENAME TO json_schema_revisions;
ALTER TABLE zitadel_nextgen.json_schema_revisions RENAME COLUMN url TO id;
ALTER TABLE zitadel_nextgen.json_schema_revisions
    RENAME CONSTRAINT json_schemas_pkey TO json_schema_revisions_pkey;

ALTER TABLE zitadel_nextgen.branding RENAME TO branding_revisions;
ALTER TABLE zitadel_nextgen.branding_revisions
    RENAME CONSTRAINT branding_pkey TO branding_revisions_pkey;
ALTER TABLE zitadel_nextgen.branding_revisions
    RENAME CONSTRAINT branding_id_check TO branding_revisions_id_check;

CREATE TABLE zitadel_nextgen.flow_definitions (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , name TEXT COLLATE "C" NOT NULL CHECK (name <> '')
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, id)
);

CREATE TABLE zitadel_nextgen.json_schemas (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , object_type TEXT COLLATE "C"
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, id)
);

CREATE TABLE zitadel_nextgen.branding (
    project_id TEXT COLLATE "C" NOT NULL
        REFERENCES zitadel_nextgen.projects (id) ON DELETE CASCADE
    , id TEXT COLLATE "C" NOT NULL CHECK (id <> '')
    , created_at TIMESTAMPTZ NOT NULL DEFAULT now()

    , PRIMARY KEY (project_id, id)
);

INSERT INTO zitadel_nextgen.flow_definitions (project_id, id, name, created_at)
SELECT DISTINCT ON (project_id, name) project_id, id, name, created_at
FROM zitadel_nextgen.flow_definition_revisions
ORDER BY project_id, name, created_at, id;

INSERT INTO zitadel_nextgen.json_schemas (project_id, id, object_type, created_at)
SELECT DISTINCT ON (project_id, object_type) project_id, id, object_type, created_at
FROM zitadel_nextgen.json_schema_revisions
WHERE object_type IS NOT NULL
ORDER BY project_id, object_type, created_at, id;

INSERT INTO zitadel_nextgen.json_schemas (project_id, id, object_type, created_at)
SELECT project_id, id, NULL, created_at
FROM zitadel_nextgen.json_schema_revisions
WHERE object_type IS NULL;

INSERT INTO zitadel_nextgen.branding (project_id, id, created_at)
SELECT DISTINCT ON (project_id) project_id, id, created_at
FROM zitadel_nextgen.branding_revisions
ORDER BY project_id, created_at, id;

-- The only constraint a first publish can meet: the later one of two takes
-- the resource the earlier one made.
CREATE UNIQUE INDEX uq_flow_definitions_project_name
    ON zitadel_nextgen.flow_definitions (project_id, name);
CREATE UNIQUE INDEX uq_json_schemas_project_object_type
    ON zitadel_nextgen.json_schemas (project_id, object_type)
    WHERE object_type IS NOT NULL;
CREATE UNIQUE INDEX uq_branding_project
    ON zitadel_nextgen.branding (project_id);

-- The ids take the collation of the other revision tables, which a join to
-- the resource table needs.
ALTER TABLE zitadel_nextgen.flow_definition_revisions
    ALTER COLUMN project_id TYPE TEXT COLLATE "C",
    ALTER COLUMN id TYPE TEXT COLLATE "C",
    ADD COLUMN flow_definition_id TEXT COLLATE "C";
ALTER TABLE zitadel_nextgen.json_schema_revisions
    ADD COLUMN schema_id TEXT COLLATE "C";
ALTER TABLE zitadel_nextgen.branding_revisions
    ALTER COLUMN project_id TYPE TEXT COLLATE "C",
    ALTER COLUMN id TYPE TEXT COLLATE "C",
    ADD COLUMN branding_id TEXT COLLATE "C";

UPDATE zitadel_nextgen.flow_definition_revisions r
SET flow_definition_id = f.id
FROM zitadel_nextgen.flow_definitions f
WHERE f.project_id = r.project_id AND f.name = r.name COLLATE "C";

UPDATE zitadel_nextgen.json_schema_revisions r
SET schema_id = COALESCE((
    SELECT s.id FROM zitadel_nextgen.json_schemas s
    WHERE s.project_id = r.project_id AND s.object_type = r.object_type
), r.id);

-- Branding had no unique timestamp per project, so two of its revisions may
-- share an instant. In (created_at, id) order, the order reads already used,
-- each row lands at least a microsecond after the one before it, so the
-- index below can hold.
UPDATE zitadel_nextgen.branding_revisions r
SET branding_id = b.id, created_at = t.spaced
FROM (
    SELECT project_id, id,
        MAX(created_at - place * INTERVAL '1 microsecond') OVER (
            PARTITION BY project_id ORDER BY created_at, id ROWS UNBOUNDED PRECEDING
        ) + place * INTERVAL '1 microsecond' AS spaced
    FROM (
        SELECT project_id, id, created_at,
            row_number() OVER (PARTITION BY project_id ORDER BY created_at, id) AS place
        FROM zitadel_nextgen.branding_revisions
    ) ranked
) t
JOIN zitadel_nextgen.branding b ON b.project_id = t.project_id
WHERE t.project_id = r.project_id AND t.id = r.id;

-- Search answers with the resource, not with its newest revision.
UPDATE zitadel_nextgen.search_entries e
SET resource_id = r.flow_definition_id
FROM zitadel_nextgen.flow_definition_revisions r
WHERE e.resource_kind = 'flow_definition' AND r.project_id = e.project_id AND r.id = e.resource_id;

UPDATE zitadel_nextgen.search_entries e
SET resource_id = r.schema_id
FROM zitadel_nextgen.json_schema_revisions r
WHERE e.resource_kind = 'schema' AND r.project_id = e.project_id AND r.id = e.resource_id;

-- Authorization looks a resource up under its own id, and the oldest revision
-- may predate the index. The rows of the other revisions match nothing.
INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
SELECT id, 'flow_definition', project_id, NULL
FROM zitadel_nextgen.flow_definitions
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
SELECT id, 'schema', project_id, NULL
FROM zitadel_nextgen.json_schemas
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
SELECT id, 'branding', project_id, NULL
FROM zitadel_nextgen.branding
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

DELETE FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = 'flow_definition' AND EXISTS (
    SELECT 1 FROM zitadel_nextgen.flow_definition_revisions r
    WHERE r.project_id = resource_scope_index.project_id
      AND r.id = resource_scope_index.resource_id AND r.id <> r.flow_definition_id
);

DELETE FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = 'schema' AND EXISTS (
    SELECT 1 FROM zitadel_nextgen.json_schema_revisions r
    WHERE r.project_id = resource_scope_index.project_id
      AND r.id = resource_scope_index.resource_id AND r.id <> r.schema_id
);

DELETE FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = 'branding' AND EXISTS (
    SELECT 1 FROM zitadel_nextgen.branding_revisions r
    WHERE r.project_id = resource_scope_index.project_id
      AND r.id = resource_scope_index.resource_id AND r.id <> r.branding_id
);

-- The handle lives on the resource, and a project's delete reaches the
-- revisions through it. Dropping the handle drops its index.
ALTER TABLE zitadel_nextgen.flow_definition_revisions
    ALTER COLUMN flow_definition_id SET NOT NULL,
    DROP COLUMN name,
    DROP CONSTRAINT fk_flow_definitions_project,
    ADD CONSTRAINT fk_flow_definition_revisions_flow_definition
        FOREIGN KEY (project_id, flow_definition_id)
        REFERENCES zitadel_nextgen.flow_definitions (project_id, id)
        ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.json_schema_revisions
    ALTER COLUMN schema_id SET NOT NULL,
    DROP COLUMN object_type,
    DROP CONSTRAINT json_schemas_project_id_fkey,
    ADD CONSTRAINT fk_json_schema_revisions_schema
        FOREIGN KEY (project_id, schema_id)
        REFERENCES zitadel_nextgen.json_schemas (project_id, id)
        ON DELETE CASCADE;
ALTER TABLE zitadel_nextgen.branding_revisions
    ALTER COLUMN branding_id SET NOT NULL,
    DROP CONSTRAINT branding_project_id_fkey,
    ADD CONSTRAINT fk_branding_revisions_branding
        FOREIGN KEY (project_id, branding_id)
        REFERENCES zitadel_nextgen.branding (project_id, id)
        ON DELETE CASCADE;

-- Rules out two newest revisions and serves the newest-revision lookup; see
-- 000022_idp_connections.sql.
CREATE UNIQUE INDEX uq_flow_definition_revisions_flow_definition_created_at
    ON zitadel_nextgen.flow_definition_revisions (project_id, flow_definition_id, created_at);
CREATE UNIQUE INDEX uq_json_schema_revisions_schema_created_at
    ON zitadel_nextgen.json_schema_revisions (project_id, schema_id, created_at);
CREATE UNIQUE INDEX uq_branding_revisions_branding_created_at
    ON zitadel_nextgen.branding_revisions (project_id, branding_id, created_at);
DROP INDEX zitadel_nextgen.idx_branding_project_created_at;

-- +goose Down
-- The previous server finds each revision under its own id, and search
-- answers with the newest one. A schema without an object type also keys its
-- search entry by that id.
UPDATE zitadel_nextgen.search_entries
SET resource_id = r.id
FROM (
    SELECT project_id, id, flow_definition_id,
        row_number() OVER (PARTITION BY project_id, flow_definition_id ORDER BY created_at DESC) AS place
    FROM zitadel_nextgen.flow_definition_revisions
) AS r
WHERE search_entries.resource_kind = 'flow_definition' AND r.place = 1
  AND r.project_id = search_entries.project_id AND r.flow_definition_id = search_entries.resource_id;

UPDATE zitadel_nextgen.search_entries
SET resource_id = r.id,
    resource_key = CASE WHEN r.object_type IS NULL THEN r.id ELSE search_entries.resource_key END
FROM (
    SELECT r.project_id, r.id, r.schema_id, s.object_type,
        row_number() OVER (PARTITION BY r.project_id, r.schema_id ORDER BY r.created_at DESC) AS place
    FROM zitadel_nextgen.json_schema_revisions r
    JOIN zitadel_nextgen.json_schemas s ON s.project_id = r.project_id AND s.id = r.schema_id
) AS r
WHERE search_entries.resource_kind = 'schema' AND r.place = 1
  AND r.project_id = search_entries.project_id AND r.schema_id = search_entries.resource_id;

INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
SELECT id, 'flow_definition', project_id, NULL
FROM zitadel_nextgen.flow_definition_revisions
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
SELECT id, 'schema', project_id, NULL
FROM zitadel_nextgen.json_schema_revisions
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO zitadel_nextgen.resource_scope_index (resource_id, resource_kind, project_id, team_id)
SELECT id, 'branding', project_id, NULL
FROM zitadel_nextgen.branding_revisions
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

DELETE FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = 'flow_definition' AND NOT EXISTS (
    SELECT 1 FROM zitadel_nextgen.flow_definition_revisions r
    WHERE r.project_id = resource_scope_index.project_id AND r.id = resource_scope_index.resource_id
);

DELETE FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = 'schema' AND NOT EXISTS (
    SELECT 1 FROM zitadel_nextgen.json_schema_revisions r
    WHERE r.project_id = resource_scope_index.project_id AND r.id = resource_scope_index.resource_id
);

DELETE FROM zitadel_nextgen.resource_scope_index
WHERE resource_kind = 'branding' AND NOT EXISTS (
    SELECT 1 FROM zitadel_nextgen.branding_revisions r
    WHERE r.project_id = resource_scope_index.project_id AND r.id = resource_scope_index.resource_id
);

DROP INDEX zitadel_nextgen.uq_branding_revisions_branding_created_at;
DROP INDEX zitadel_nextgen.uq_json_schema_revisions_schema_created_at;
DROP INDEX zitadel_nextgen.uq_flow_definition_revisions_flow_definition_created_at;

ALTER TABLE zitadel_nextgen.flow_definition_revisions ADD COLUMN name TEXT;
UPDATE zitadel_nextgen.flow_definition_revisions r
SET name = f.name
FROM zitadel_nextgen.flow_definitions f
WHERE f.project_id = r.project_id AND f.id = r.flow_definition_id;
ALTER TABLE zitadel_nextgen.json_schema_revisions ADD COLUMN object_type TEXT COLLATE "C";
UPDATE zitadel_nextgen.json_schema_revisions r
SET object_type = s.object_type
FROM zitadel_nextgen.json_schemas s
WHERE s.project_id = r.project_id AND s.id = r.schema_id;

ALTER TABLE zitadel_nextgen.flow_definition_revisions DROP COLUMN flow_definition_id;
ALTER TABLE zitadel_nextgen.json_schema_revisions DROP COLUMN schema_id;
ALTER TABLE zitadel_nextgen.branding_revisions DROP COLUMN branding_id;
DROP TABLE zitadel_nextgen.branding;
DROP TABLE zitadel_nextgen.json_schemas;
DROP TABLE zitadel_nextgen.flow_definitions;

ALTER TABLE zitadel_nextgen.branding_revisions RENAME TO branding;
ALTER TABLE zitadel_nextgen.branding
    RENAME CONSTRAINT branding_revisions_pkey TO branding_pkey;
ALTER TABLE zitadel_nextgen.branding
    RENAME CONSTRAINT branding_revisions_id_check TO branding_id_check;
ALTER TABLE zitadel_nextgen.branding
    ALTER COLUMN project_id TYPE TEXT COLLATE "default",
    ALTER COLUMN id TYPE TEXT COLLATE "default",
    ADD CONSTRAINT branding_project_id_fkey
        FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects (id)
        ON DELETE CASCADE;
CREATE INDEX idx_branding_project_created_at
    ON zitadel_nextgen.branding (project_id, created_at DESC, id DESC);

ALTER TABLE zitadel_nextgen.json_schema_revisions RENAME TO json_schemas;
ALTER TABLE zitadel_nextgen.json_schemas RENAME COLUMN id TO url;
ALTER TABLE zitadel_nextgen.json_schemas
    RENAME CONSTRAINT json_schema_revisions_pkey TO json_schemas_pkey;
ALTER TABLE zitadel_nextgen.json_schemas
    ADD CONSTRAINT json_schemas_project_id_fkey
        FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects (id)
        ON DELETE CASCADE;
CREATE UNIQUE INDEX idx_json_schemas_object_type_revision
    ON zitadel_nextgen.json_schemas (project_id, object_type, created_at);

ALTER TABLE zitadel_nextgen.flow_definition_revisions RENAME TO flow_definitions;
ALTER TABLE zitadel_nextgen.flow_definitions
    RENAME CONSTRAINT flow_definition_revisions_pkey TO flow_definitions_pkey;
ALTER TABLE zitadel_nextgen.flow_definitions
    RENAME CONSTRAINT flow_definition_revisions_id_check TO flow_definitions_id_check;
ALTER TABLE zitadel_nextgen.flow_definitions
    RENAME CONSTRAINT flow_definition_revisions_schema_version_check TO flow_definitions_schema_version_check;
ALTER INDEX zitadel_nextgen.idx_flow_definition_revisions_project_purposes
    RENAME TO idx_flow_definitions_project_purposes;
ALTER TABLE zitadel_nextgen.flow_definitions
    ALTER COLUMN project_id TYPE TEXT COLLATE "default",
    ALTER COLUMN id TYPE TEXT COLLATE "default",
    ALTER COLUMN name SET NOT NULL,
    ADD CONSTRAINT flow_definitions_name_check CHECK (name <> ''),
    ADD CONSTRAINT fk_flow_definitions_project
        FOREIGN KEY (project_id) REFERENCES zitadel_nextgen.projects (id)
        ON DELETE CASCADE;
CREATE UNIQUE INDEX idx_flow_definitions_name_revision
    ON zitadel_nextgen.flow_definitions (project_id, name, created_at);
