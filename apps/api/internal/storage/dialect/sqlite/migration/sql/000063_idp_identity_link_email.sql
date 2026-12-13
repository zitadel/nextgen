-- +goose Up
-- The email the provider reported for the linked account, copied from the
-- claims when the link is created. Nullable: links created before this column
-- keep NULL, and a provider that sent no email writes NULL. Nothing filters or
-- sorts on it, so it gets no index and no lookup.
-- +goose StatementBegin
ALTER TABLE idp_identity_links ADD COLUMN email TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE idp_identity_links DROP COLUMN email;
-- +goose StatementEnd
