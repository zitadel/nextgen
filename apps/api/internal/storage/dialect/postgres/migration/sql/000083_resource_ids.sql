-- +goose Up
-- Every flow definition, schema and branding row is one revision; the new
-- column names the resource it is a revision of. A row stored before it takes
-- the id of the oldest row with the same handle (a flow's name, a schema's
-- object type, the project for branding); a schema without an object type is
-- a resource of its own.
--
-- The DEFAULT '' keeps the inserts of the server still running beside this
-- migration working, and the triggers give those rows their resource id the
-- same way the backfill does.

ALTER TABLE zitadel_nextgen.flow_definitions
    ADD COLUMN flow_definition_id TEXT NOT NULL DEFAULT '';
ALTER TABLE zitadel_nextgen.json_schemas
    ADD COLUMN schema_id TEXT COLLATE "C" NOT NULL DEFAULT '';
ALTER TABLE zitadel_nextgen.branding
    ADD COLUMN branding_id TEXT NOT NULL DEFAULT '';

UPDATE zitadel_nextgen.flow_definitions f
SET flow_definition_id = (
    SELECT o.id FROM zitadel_nextgen.flow_definitions o
    WHERE o.project_id = f.project_id AND o.name = f.name
    ORDER BY o.created_at, o.id
    LIMIT 1
);

UPDATE zitadel_nextgen.json_schemas s
SET schema_id = COALESCE((
    SELECT o.url FROM zitadel_nextgen.json_schemas o
    WHERE o.project_id = s.project_id AND o.object_type = s.object_type
    ORDER BY o.created_at, o.url
    LIMIT 1
), s.url);

-- Branding had no unique timestamp per project, so two of its revisions may
-- share an instant. In (created_at, id) order, the order reads already used,
-- each row lands at least a microsecond after the one before it, so the
-- index below can hold.
UPDATE zitadel_nextgen.branding b
SET created_at = t.spaced
FROM (
    SELECT project_id, id,
        MAX(created_at - place * INTERVAL '1 microsecond') OVER (
            PARTITION BY project_id ORDER BY created_at, id ROWS UNBOUNDED PRECEDING
        ) + place * INTERVAL '1 microsecond' AS spaced
    FROM (
        SELECT project_id, id, created_at,
            row_number() OVER (PARTITION BY project_id ORDER BY created_at, id) AS place
        FROM zitadel_nextgen.branding
    ) ranked
) t
WHERE t.project_id = b.project_id AND t.id = b.id AND t.spaced <> b.created_at;

UPDATE zitadel_nextgen.branding b
SET branding_id = (
    SELECT o.id FROM zitadel_nextgen.branding o
    WHERE o.project_id = b.project_id
    ORDER BY o.created_at, o.id
    LIMIT 1
);

-- Search answers with the resource, not with its newest revision.
UPDATE zitadel_nextgen.search_entries e
SET resource_id = f.flow_definition_id
FROM zitadel_nextgen.flow_definitions f
WHERE e.resource_kind = 'flow_definition' AND f.project_id = e.project_id AND f.id = e.resource_id;

UPDATE zitadel_nextgen.search_entries e
SET resource_id = s.schema_id
FROM zitadel_nextgen.json_schemas s
WHERE e.resource_kind = 'schema' AND s.project_id = e.project_id AND s.url = e.resource_id;

-- Revisions of one resource are ordered by created_at, so at most one may
-- carry a given timestamp. The index is also the seek of the newest-revision
-- anti-join.
CREATE UNIQUE INDEX idx_flow_definitions_resource_revision
    ON zitadel_nextgen.flow_definitions (project_id, flow_definition_id, created_at);
CREATE UNIQUE INDEX idx_json_schemas_resource_revision
    ON zitadel_nextgen.json_schemas (project_id, schema_id, created_at);
CREATE UNIQUE INDEX idx_branding_resource_revision
    ON zitadel_nextgen.branding (project_id, branding_id, created_at);

-- +goose StatementBegin
CREATE FUNCTION zitadel_nextgen.set_flow_definition_resource_id()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.flow_definition_id = '' THEN
        NEW.flow_definition_id := COALESCE((
            SELECT o.flow_definition_id FROM zitadel_nextgen.flow_definitions o
            WHERE o.project_id = NEW.project_id AND o.name = NEW.name
            ORDER BY o.created_at
            LIMIT 1
        ), NEW.id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_flow_definitions_resource_id
    BEFORE INSERT ON zitadel_nextgen.flow_definitions
    FOR EACH ROW
    EXECUTE FUNCTION zitadel_nextgen.set_flow_definition_resource_id();
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION zitadel_nextgen.set_json_schema_resource_id()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.schema_id = '' THEN
        NEW.schema_id := COALESCE((
            SELECT o.schema_id FROM zitadel_nextgen.json_schemas o
            WHERE o.project_id = NEW.project_id AND o.object_type = NEW.object_type
            ORDER BY o.created_at
            LIMIT 1
        ), NEW.url);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_json_schemas_resource_id
    BEFORE INSERT ON zitadel_nextgen.json_schemas
    FOR EACH ROW
    EXECUTE FUNCTION zitadel_nextgen.set_json_schema_resource_id();
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION zitadel_nextgen.set_branding_resource_id()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.branding_id = '' THEN
        NEW.branding_id := COALESCE((
            SELECT o.branding_id FROM zitadel_nextgen.branding o
            WHERE o.project_id = NEW.project_id
            ORDER BY o.created_at
            LIMIT 1
        ), NEW.id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_branding_resource_id
    BEFORE INSERT ON zitadel_nextgen.branding
    FOR EACH ROW
    EXECUTE FUNCTION zitadel_nextgen.set_branding_resource_id();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS trg_branding_resource_id ON zitadel_nextgen.branding;
DROP FUNCTION IF EXISTS zitadel_nextgen.set_branding_resource_id();
DROP TRIGGER IF EXISTS trg_json_schemas_resource_id ON zitadel_nextgen.json_schemas;
DROP FUNCTION IF EXISTS zitadel_nextgen.set_json_schema_resource_id();
DROP TRIGGER IF EXISTS trg_flow_definitions_resource_id ON zitadel_nextgen.flow_definitions;
DROP FUNCTION IF EXISTS zitadel_nextgen.set_flow_definition_resource_id();
-- +goose StatementEnd
DROP INDEX IF EXISTS zitadel_nextgen.idx_branding_resource_revision;
DROP INDEX IF EXISTS zitadel_nextgen.idx_json_schemas_resource_revision;
DROP INDEX IF EXISTS zitadel_nextgen.idx_flow_definitions_resource_revision;
ALTER TABLE zitadel_nextgen.branding DROP COLUMN branding_id;
ALTER TABLE zitadel_nextgen.json_schemas DROP COLUMN schema_id;
ALTER TABLE zitadel_nextgen.flow_definitions DROP COLUMN flow_definition_id;
