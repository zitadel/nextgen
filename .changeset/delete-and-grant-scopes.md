---
"@zitadel/server": minor
"@zitadel/api": minor
---

The OpenAPI document names a scope of their own on the grant operations, and a `.delete` scope on four operations that take a resource away and named a `.write` one: `createGrant` is `grant.create`, `getGrant` and `queryGrants` are `grant.read`, `deleteGrant` is `grant.delete`, `deleteVariable` is `variable.delete`, `removeProjectPreview` is `deployment.delete` and `cancelInvitation` is `invitation.delete`. The server does not check an operation's scopes yet, and a project secret carries every one of them, so no request is answered differently.
