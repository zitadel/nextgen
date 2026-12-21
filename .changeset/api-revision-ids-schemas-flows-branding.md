---
"@zitadel/server": minor
"@zitadel/api": minor
---

Schemas, flow definitions and branding answer a `revision_id` beside their `id`; for now it holds the same value. The API declares the revision reads of each kind, `listSchemaRevisions` (`GET /schemas/{schema_id}/revisions`), `getSchemaRevision` (`GET /schemas/revisions/{revision_id}`), `listFlowDefinitionRevisions`, `getFlowDefinitionRevision`, `listBrandingRevisions` and `getBrandingRevision`, with their `Platform` twins; the server answers them `501` for now. `listSchemaRevisions` takes `expand=in_use`, the `schema.created`, `flowdef.created` and `branding.created` payloads declare `revision_id`, and `publishBranding` declares a `409` `brnd.revision_conflict`. `revisions` on `listSchemas` and `listFlowDefinitions` is deprecated, and a release pointer may carry the resource's `id`.
