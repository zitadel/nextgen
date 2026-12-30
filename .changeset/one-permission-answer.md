---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/sdk-core": minor
---

A project's log now says who did what and which way they came in, a refused try included: read it with `zitadel.audit.list(project)` in `@zitadel/sdk-core/zitadel`, `client.Audit.List` in the Go SDK, or in the console's events.

**Breaking:** every operation your role doesn't allow is refused with `403 auth.permission_denied`. It replaces the code each resource had, such as `proj.permission_denied`, `team.permission_denied` and `user.permission_denied`, and their classes in `@zitadel/api` (`AuthPermissionDeniedError` instead). `metadata.invoked_by` is on every event a request writes, not only on `request.api`, and says `console` or `cli` besides `mcp`. A refused try writes the new event type `authz.denied` in the project it was for, so a webhook that takes every event receives it too.
