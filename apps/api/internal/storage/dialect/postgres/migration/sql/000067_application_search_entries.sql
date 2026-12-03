-- +goose Up
-- What search finds an application by: its slug and the name of its newest
-- revision, as domain.ApplicationSearchEntry writes them from now on. See
-- 000046_search_entries.sql for the table and the folding SQL stands in for.
-- One statement, like that backfill: acceptable while the server runs only in
-- preview with few rows.
INSERT INTO zitadel_nextgen.search_entries
    (project_id, resource_kind, search_text, resource_key, resource_id, name_start, title, subtitle)
SELECT n.project_id, 'application', substr(n.folded, p.i), n.key, n.key, bool_or(p.i = 1), n.title, n.subtitle
FROM (
    SELECT names.*, left(lower(names.name), 256) AS folded
    FROM (
        SELECT a.project_id, a.id AS key,
            coalesce(nullif(r.document ->> 'name', ''), a.slug) AS title,
            CASE WHEN coalesce(r.document ->> 'name', '') NOT IN ('', a.slug)
                 THEN a.slug ELSE '' END AS subtitle,
            n.name
        FROM zitadel_nextgen.applications a
        JOIN zitadel_nextgen.application_revisions r
            ON r.project_id = a.project_id AND r.application_id = a.id
        CROSS JOIN LATERAL (VALUES (a.slug), (r.document ->> 'name')) AS n(name)
        WHERE NOT EXISTS (
            SELECT 1 FROM zitadel_nextgen.application_revisions newer
            WHERE newer.project_id = r.project_id
              AND newer.application_id = r.application_id
              AND newer.created_at > r.created_at
        )
    ) names
    WHERE coalesce(names.name, '') <> ''
) n
CROSS JOIN LATERAL generate_series(1, length(n.folded)) AS p(i)
WHERE p.i = 1
   OR (substr(n.folded, p.i, 1) ~ '[[:alnum:]]' AND substr(n.folded, p.i - 1, 1) !~ '[[:alnum:]]')
GROUP BY n.project_id, substr(n.folded, p.i), n.key, n.title, n.subtitle
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM zitadel_nextgen.search_entries WHERE resource_kind = 'application';
