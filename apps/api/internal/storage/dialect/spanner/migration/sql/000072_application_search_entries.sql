-- +goose NO TRANSACTION
-- +goose Up
-- What search finds an application by: its slug and the name of its newest
-- revision, as domain.ApplicationSearchEntry writes them from now on. See
-- 000050_search_entries.sql for the folding SQL stands in for.

-- +goose StatementBegin
INSERT OR IGNORE INTO search_entries
    (project_id, resource_kind, search_text, resource_key, resource_id, name_start, title, subtitle)
SELECT f.project_id, 'application', SUBSTR(f.folded, i), f.key, f.key, LOGICAL_OR(i = 1), f.title, f.subtitle
FROM (
    SELECT n.project_id, n.key, n.title, n.subtitle,
        SUBSTR(LOWER(n.name), 1, 256) AS folded
    FROM (
        SELECT a.project_id, a.id AS key,
            COALESCE(NULLIF(JSON_VALUE(r.document, '$.name'), ''), a.slug) AS title,
            CASE WHEN COALESCE(JSON_VALUE(r.document, '$.name'), '') NOT IN ('', a.slug)
                 THEN a.slug ELSE '' END AS subtitle,
            name
        FROM applications a
        JOIN application_revisions r
            ON r.project_id = a.project_id AND r.application_id = a.id
        CROSS JOIN UNNEST([a.slug, JSON_VALUE(r.document, '$.name')]) AS name
        WHERE NOT EXISTS (
            SELECT 1 FROM application_revisions newer
            WHERE newer.project_id = r.project_id
              AND newer.application_id = r.application_id
              AND newer.created_at > r.created_at
        )
    ) n
    WHERE COALESCE(n.name, '') <> ''
) f
CROSS JOIN UNNEST(GENERATE_ARRAY(1, CHAR_LENGTH(f.folded))) AS i
WHERE i = 1
   OR (REGEXP_CONTAINS(SUBSTR(f.folded, i, 1), r'[\pL\pN]')
       AND NOT REGEXP_CONTAINS(SUBSTR(f.folded, i - 1, 1), r'[\pL\pN]'))
GROUP BY f.project_id, SUBSTR(f.folded, i), f.key, f.title, f.subtitle
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM search_entries WHERE resource_kind = 'application'
-- +goose StatementEnd
