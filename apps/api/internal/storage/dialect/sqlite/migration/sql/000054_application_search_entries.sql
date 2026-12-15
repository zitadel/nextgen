-- +goose Up
-- What search finds an application by: its slug and the name of its newest
-- revision, as domain.ApplicationSearchEntry writes them from now on. See
-- 000033_search_entries.sql for the folding SQL stands in for.

-- +goose StatementBegin
WITH RECURSIVE positions(i) AS (
    SELECT 1
    UNION ALL
    SELECT i + 1 FROM positions WHERE i < 256
),
heads AS (
    SELECT a.project_id, a.id,
        coalesce(nullif(json_extract(r.document, '$.name'), ''), a.slug) AS title,
        CASE WHEN coalesce(json_extract(r.document, '$.name'), '') NOT IN ('', a.slug)
             THEN a.slug ELSE '' END AS subtitle,
        a.slug,
        json_extract(r.document, '$.name') AS app_name
    FROM applications a
    JOIN application_revisions r
        ON r.project_id = a.project_id AND r.application_id = a.id
    WHERE NOT EXISTS (
        SELECT 1 FROM application_revisions newer
        WHERE newer.project_id = r.project_id
          AND newer.application_id = r.application_id
          AND newer.created_at > r.created_at
    )
),
names(project_id, key, title, subtitle, name) AS (
    SELECT project_id, id, title, subtitle, slug FROM heads
    UNION ALL
    SELECT project_id, id, title, subtitle, app_name FROM heads
),
folded AS (
    SELECT names.*, substr(lower(names.name), 1, 256) AS text
    FROM names
    WHERE coalesce(names.name, '') <> ''
)
INSERT OR IGNORE INTO search_entries
    (project_id, resource_kind, search_text, resource_key, resource_id, name_start, title, subtitle)
SELECT f.project_id, 'application', substr(f.text, p.i), f.key, f.key, max(p.i = 1), f.title, f.subtitle
FROM folded f
JOIN positions p ON p.i <= length(f.text)
WHERE p.i = 1
   OR ((substr(f.text, p.i, 1) GLOB '[0-9a-z]' OR unicode(substr(f.text, p.i, 1)) > 127)
       AND NOT (substr(f.text, p.i - 1, 1) GLOB '[0-9a-z]' OR unicode(substr(f.text, p.i - 1, 1)) > 127))
GROUP BY f.project_id, substr(f.text, p.i), f.key, f.title, f.subtitle;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM search_entries WHERE resource_kind = 'application';
-- +goose StatementEnd
