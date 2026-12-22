-- +goose Up
-- Flow definitions, schemas and branding take a resource table and a
-- revision table; see the postgres peer (000083_resource_ids.sql). SQLite
-- cannot add a composite foreign key to a table, so the rows are copied.

ALTER TABLE flow_definitions RENAME TO flow_definitions_carried;
ALTER TABLE json_schemas RENAME TO json_schemas_carried;
ALTER TABLE branding RENAME TO branding_carried;

CREATE TABLE flow_definitions (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    name        TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_flow_definitions_id CHECK (id <> ''),
    CONSTRAINT chk_flow_definitions_name CHECK (name <> ''),
    CONSTRAINT fk_flow_definitions_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);

CREATE TABLE flow_definition_revisions (
    project_id          TEXT    NOT NULL,
    id                  TEXT    NOT NULL,
    flow_definition_id  TEXT    NOT NULL,
    schema_version      TEXT    NOT NULL,
    purposes            TEXT    NOT NULL,
    definition          TEXT    NOT NULL,
    created_at          INTEGER NOT NULL,
    updated_at          INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_flow_definition_revisions_id CHECK (id <> ''),
    CONSTRAINT fk_flow_definition_revisions_flow_definition
        FOREIGN KEY (project_id, flow_definition_id)
        REFERENCES flow_definitions (project_id, id) ON DELETE CASCADE
);

CREATE TABLE json_schemas (
    project_id   TEXT    NOT NULL,
    id           TEXT    NOT NULL,
    object_type  TEXT,
    created_at   INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_json_schemas_id CHECK (id <> ''),
    CONSTRAINT fk_json_schemas_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);

CREATE TABLE json_schema_revisions (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    schema_id   TEXT    NOT NULL,
    kind        TEXT    NOT NULL,
    payload     TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_json_schema_revisions_id CHECK (id <> ''),
    CONSTRAINT fk_json_schema_revisions_schema
        FOREIGN KEY (project_id, schema_id)
        REFERENCES json_schemas (project_id, id) ON DELETE CASCADE
);

CREATE TABLE branding (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_branding_id CHECK (id <> ''),
    CONSTRAINT fk_branding_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);

CREATE TABLE branding_revisions (
    project_id   TEXT    NOT NULL,
    id           TEXT    NOT NULL,
    branding_id  TEXT    NOT NULL,
    definition   TEXT,
    created_at   INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT chk_branding_revisions_id CHECK (id <> ''),
    CONSTRAINT fk_branding_revisions_branding
        FOREIGN KEY (project_id, branding_id)
        REFERENCES branding (project_id, id) ON DELETE CASCADE
);

-- The oldest revision of each handle gives the resource its id.
INSERT INTO flow_definitions (project_id, id, name, created_at)
SELECT project_id, id, name, created_at
FROM (
    SELECT project_id, id, name, created_at,
        row_number() OVER (PARTITION BY project_id, name ORDER BY created_at, id) AS place
    FROM flow_definitions_carried
)
WHERE place = 1;

INSERT INTO json_schemas (project_id, id, object_type, created_at)
SELECT project_id, url, object_type, created_at
FROM (
    SELECT project_id, url, object_type, created_at,
        row_number() OVER (PARTITION BY project_id, object_type ORDER BY created_at, url) AS place
    FROM json_schemas_carried
)
WHERE place = 1 OR object_type IS NULL;

INSERT INTO branding (project_id, id, created_at)
SELECT project_id, id, created_at
FROM (
    SELECT project_id, id, created_at,
        row_number() OVER (PARTITION BY project_id ORDER BY created_at, id) AS place
    FROM branding_carried
)
WHERE place = 1;

-- See the postgres migration.
CREATE UNIQUE INDEX uq_flow_definitions_project_name
    ON flow_definitions (project_id, name);
CREATE UNIQUE INDEX uq_json_schemas_project_object_type
    ON json_schemas (project_id, object_type)
    WHERE object_type IS NOT NULL;
CREATE UNIQUE INDEX uq_branding_project
    ON branding (project_id);

INSERT INTO flow_definition_revisions
    (project_id, id, flow_definition_id, schema_version, purposes, definition, created_at, updated_at)
SELECT c.project_id, c.id, f.id, c.schema_version, c.purposes, c.definition, c.created_at, c.updated_at
FROM flow_definitions_carried c
JOIN flow_definitions f ON f.project_id = c.project_id AND f.name = c.name;

INSERT INTO json_schema_revisions (project_id, id, schema_id, kind, payload, created_at)
SELECT c.project_id, c.url, COALESCE(s.id, c.url), c.kind, c.payload, c.created_at
FROM json_schemas_carried c
LEFT JOIN json_schemas s ON s.project_id = c.project_id AND s.object_type = c.object_type;

-- In (created_at, id) order, each branding row lands at least a nanosecond
-- after the one before it.
INSERT INTO branding_revisions (project_id, id, branding_id, definition, created_at)
SELECT c.project_id, c.id, b.id, c.definition,
    MAX(c.created_at - c.place) OVER (
        PARTITION BY c.project_id ORDER BY c.created_at, c.id ROWS UNBOUNDED PRECEDING
    ) + c.place
FROM (
    SELECT project_id, id, definition, created_at,
        row_number() OVER (PARTITION BY project_id ORDER BY created_at, id) AS place
    FROM branding_carried
) AS c
JOIN branding b ON b.project_id = c.project_id;

CREATE UNIQUE INDEX uq_flow_definition_revisions_flow_definition_created_at
    ON flow_definition_revisions (project_id, flow_definition_id, created_at);
CREATE UNIQUE INDEX uq_json_schema_revisions_schema_created_at
    ON json_schema_revisions (project_id, schema_id, created_at);
CREATE UNIQUE INDEX uq_branding_revisions_branding_created_at
    ON branding_revisions (project_id, branding_id, created_at);

DROP TABLE branding_carried;
DROP TABLE json_schemas_carried;
DROP TABLE flow_definitions_carried;

-- Search answers with the resource, not with its newest revision.
UPDATE search_entries
SET resource_id = r.flow_definition_id
FROM flow_definition_revisions AS r
WHERE search_entries.resource_kind = 'flow_definition'
  AND r.project_id = search_entries.project_id AND r.id = search_entries.resource_id;

UPDATE search_entries
SET resource_id = r.schema_id
FROM json_schema_revisions AS r
WHERE search_entries.resource_kind = 'schema'
  AND r.project_id = search_entries.project_id AND r.id = search_entries.resource_id;

-- Authorization looks a resource up under its own id, and the oldest revision
-- may predate the index. The rows of the other revisions match nothing.
INSERT INTO resource_scope_index (resource_id, resource_kind, project_id, team_id, created_at, updated_at)
SELECT id, 'flow_definition', project_id, NULL,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000
FROM flow_definitions
WHERE true
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO resource_scope_index (resource_id, resource_kind, project_id, team_id, created_at, updated_at)
SELECT id, 'schema', project_id, NULL,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000
FROM json_schemas
WHERE true
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO resource_scope_index (resource_id, resource_kind, project_id, team_id, created_at, updated_at)
SELECT id, 'branding', project_id, NULL,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000
FROM branding
WHERE true
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

DELETE FROM resource_scope_index
WHERE resource_kind = 'flow_definition' AND EXISTS (
    SELECT 1 FROM flow_definition_revisions r
    WHERE r.project_id = resource_scope_index.project_id
      AND r.id = resource_scope_index.resource_id AND r.id <> r.flow_definition_id
);

DELETE FROM resource_scope_index
WHERE resource_kind = 'schema' AND EXISTS (
    SELECT 1 FROM json_schema_revisions r
    WHERE r.project_id = resource_scope_index.project_id
      AND r.id = resource_scope_index.resource_id AND r.id <> r.schema_id
);

DELETE FROM resource_scope_index
WHERE resource_kind = 'branding' AND EXISTS (
    SELECT 1 FROM branding_revisions r
    WHERE r.project_id = resource_scope_index.project_id
      AND r.id = resource_scope_index.resource_id AND r.id <> r.branding_id
);

-- +goose Down
-- The previous server finds each revision under its own id, and search
-- answers with the newest one. A schema without an object type also keys its
-- search entry by that id.
UPDATE search_entries
SET resource_id = r.id
FROM (
    SELECT project_id, id, flow_definition_id,
        row_number() OVER (PARTITION BY project_id, flow_definition_id ORDER BY created_at DESC) AS place
    FROM flow_definition_revisions
) AS r
WHERE search_entries.resource_kind = 'flow_definition' AND r.place = 1
  AND r.project_id = search_entries.project_id AND r.flow_definition_id = search_entries.resource_id;

UPDATE search_entries
SET resource_id = r.id,
    resource_key = CASE WHEN r.object_type IS NULL THEN r.id ELSE search_entries.resource_key END
FROM (
    SELECT r.project_id, r.id, r.schema_id, s.object_type,
        row_number() OVER (PARTITION BY r.project_id, r.schema_id ORDER BY r.created_at DESC) AS place
    FROM json_schema_revisions r
    JOIN json_schemas s ON s.project_id = r.project_id AND s.id = r.schema_id
) AS r
WHERE search_entries.resource_kind = 'schema' AND r.place = 1
  AND r.project_id = search_entries.project_id AND r.schema_id = search_entries.resource_id;

INSERT INTO resource_scope_index (resource_id, resource_kind, project_id, team_id, created_at, updated_at)
SELECT id, 'flow_definition', project_id, NULL,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000
FROM flow_definition_revisions
WHERE true
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO resource_scope_index (resource_id, resource_kind, project_id, team_id, created_at, updated_at)
SELECT id, 'schema', project_id, NULL,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000
FROM json_schema_revisions
WHERE true
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

INSERT INTO resource_scope_index (resource_id, resource_kind, project_id, team_id, created_at, updated_at)
SELECT id, 'branding', project_id, NULL,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000,
    CAST(strftime('%s','now') AS INTEGER) * 1000000000
FROM branding_revisions
WHERE true
ON CONFLICT (resource_kind, project_id, resource_id) DO NOTHING;

DELETE FROM resource_scope_index
WHERE resource_kind = 'flow_definition' AND NOT EXISTS (
    SELECT 1 FROM flow_definition_revisions r
    WHERE r.project_id = resource_scope_index.project_id AND r.id = resource_scope_index.resource_id
);

DELETE FROM resource_scope_index
WHERE resource_kind = 'schema' AND NOT EXISTS (
    SELECT 1 FROM json_schema_revisions r
    WHERE r.project_id = resource_scope_index.project_id AND r.id = resource_scope_index.resource_id
);

DELETE FROM resource_scope_index
WHERE resource_kind = 'branding' AND NOT EXISTS (
    SELECT 1 FROM branding_revisions r
    WHERE r.project_id = resource_scope_index.project_id AND r.id = resource_scope_index.resource_id
);

ALTER TABLE flow_definitions RENAME TO flow_definition_resources;
ALTER TABLE json_schemas RENAME TO json_schema_resources;
ALTER TABLE branding RENAME TO branding_resources;

CREATE TABLE flow_definitions (
    project_id      TEXT    NOT NULL,
    id              TEXT    NOT NULL,
    name            TEXT    NOT NULL,
    schema_version  TEXT    NOT NULL,
    purposes        TEXT    NOT NULL,
    definition      TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT fk_flow_definitions_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
INSERT INTO flow_definitions
    (project_id, id, name, schema_version, purposes, definition, created_at, updated_at)
SELECT r.project_id, r.id, f.name, r.schema_version, r.purposes, r.definition, r.created_at, r.updated_at
FROM flow_definition_revisions r
JOIN flow_definition_resources f ON f.project_id = r.project_id AND f.id = r.flow_definition_id;

CREATE TABLE json_schemas (
    project_id  TEXT    NOT NULL,
    url         TEXT    NOT NULL,
    object_type TEXT,
    kind        TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    payload     TEXT    NOT NULL,
    PRIMARY KEY (project_id, url),
    CONSTRAINT fk_json_schemas_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
INSERT INTO json_schemas (project_id, url, object_type, kind, created_at, payload)
SELECT r.project_id, r.id, s.object_type, r.kind, r.created_at, r.payload
FROM json_schema_revisions r
JOIN json_schema_resources s ON s.project_id = r.project_id AND s.id = r.schema_id;

CREATE TABLE branding (
    project_id  TEXT    NOT NULL,
    id          TEXT    NOT NULL,
    definition  TEXT,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (project_id, id),
    CONSTRAINT fk_branding_project
        FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE
);
INSERT INTO branding (project_id, id, definition, created_at)
SELECT project_id, id, definition, created_at FROM branding_revisions;

DROP TABLE branding_revisions;
DROP TABLE json_schema_revisions;
DROP TABLE flow_definition_revisions;
DROP TABLE branding_resources;
DROP TABLE json_schema_resources;
DROP TABLE flow_definition_resources;

CREATE UNIQUE INDEX idx_flow_definitions_name_revision
    ON flow_definitions (project_id, name, created_at);
CREATE UNIQUE INDEX idx_json_schemas_object_type_revision
    ON json_schemas (project_id, object_type, created_at);
CREATE INDEX idx_branding_project_created_at
    ON branding (project_id, created_at DESC, id DESC);
