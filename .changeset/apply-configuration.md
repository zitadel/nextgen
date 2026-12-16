---
"@zitadel/server": minor
"@zitadel/cli": minor
---

`PUT /projects/{project_id}/configuration` applies a whole `.zitadel/` bundle to a project in one request. The server builds it and makes it live on the primary origins in one transaction, so the project serves all of it or nothing changed. `dry_run` answers what would change and writes nothing. `expected_revision` refuses the apply with `409 cfg.conflict` when the project serves something else than the change was checked against. `GET` on the same path reads what the project serves. `zitadel deploy` now deploys with this request, so a deploy that fails leaves no unused release behind.

**Breaking:** when another deploy lands first, `zitadel deploy --json` fails with `details.current_revision`, the content digest the project serves now, in place of `details.current_deployment`. A deploy of content whose release is revoked no longer names that release in its message or `details`.
