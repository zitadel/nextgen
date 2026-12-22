---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
"@zitadel/testing": minor
---

Schemas, flow definitions and branding keep one `id` across their revisions, and each revision has its own `revision_id`. The server serves the revision reads of each kind, `listSchemaRevisions` (`GET /schemas/{schema_id}/revisions`), `getSchemaRevision` (`GET /schemas/revisions/{revision_id}`), `listFlowDefinitionRevisions`, `getFlowDefinitionRevision`, `listBrandingRevisions` and `getBrandingRevision`, with their `Platform` twins. `GET /schemas/{schema_id}`, `GET /flow_definitions/{flow_definition_id}` and `GET /branding/{branding_id}` answer the newest revision, and the lists answer each resource once, at its newest revision. A release pointer carries the resource's `id`. The `schema.created`, `flowdef.created` and `branding.created` events name the resource in `entity_id`, and their payloads carry the `revision_id` the write appended. Existing rows keep their ids as revision ids, and the oldest revision of each schema, flow and branding gives the resource its id.

The CLI's `schema`, `flow-definition` and `branding` commands show `revision_id` beside `id`, `schema get` also takes a revision id, `pull` reads pinned revisions through the revision routes, and the console shows both ids: a search hit or a list row opens the schema at its newest revision, and a user or the revision picker opens the revision it names, at `/schemas/revisions/<revision_id>`. `bootstrapProject` in `@zitadel/testing` pins the revisions it publishes, and an instance handle carries `schemaRevisionId`, the revision seeded users are created on, beside `schemaId`.

**Breaking:** `listSchemas` and `listFlowDefinitions` no longer take `revisions`; read a resource's history through its revisions route. `zitadel schema list` and `zitadel flow-definition list` no longer take `--filter revisions=…`. A release pins revision ids, so pin `revision_id`, not `id`, from a publish or list answer. A user's `schema` takes a revision id too. The `id` of a schema stored before this release is also its oldest revision, so a call that still sends `id` moves the user to that revision, and for a newer schema it is refused. An `InstanceHandle` written by hand for `connectZitadel` needs `schemaRevisionId`.
