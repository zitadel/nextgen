-- +goose Up
-- `id_jag` is no longer a protocol but a block any identity provider
-- connection may carry; see the postgres migration (000075_idjag_block.sql).

-- +goose StatementBegin
UPDATE idp_connection_revisions
SET document = json_remove(document, '$.protocol')
WHERE json_extract(document, '$.protocol') = 'id_jag';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE idp_connection_revisions
SET document = json_set(document, '$.protocol', 'id_jag')
WHERE json_type(document, '$.protocol') IS NULL AND json_type(document, '$.id_jag') IS NOT NULL;
-- +goose StatementEnd
