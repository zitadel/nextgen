---
"@zitadel/server": patch
"@zitadel/api": patch
---

The grant operations name the scopes the permission catalog gives them in the OpenAPI document, `grant.create` on `createGrant`, `grant.read` on `getGrant` and `queryGrants`, and `grant.delete` on `deleteGrant`, where they named the project's scopes; a full project secret still covers every operation.
