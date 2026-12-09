---
"@zitadel/server": minor
"@zitadel/testing": minor
"@zitadel/api": minor
---

A project's sign-in is now its login config: `getLoginConfig`, `applyLoginConfig` and `undoLoginConfig` read it, change it and undo a change, live on every origin of the project when the call returns, with no release or deployment to make. A new project's default login config is live from the start, and adding a primary origin serves it there at once.

The MCP endpoint is how a project is configured: it serves skills as resources (`skill://zitadel-project/SKILL.md`, `skill://zitadel-login-config/SKILL.md`, `skill://zitadel-nextjs/SKILL.md`), counts events with `aggregateEvents`, offers the login config tools to a person signed in to it, and no longer offers releases, deployments or the per-kind publish operations as tools.

**Breaking:** the `zitadel` CLI is gone. `@zitadel/testing` starts the `@zitadel/server` binary itself: `bootLocalServer` and `startLocalZitadel` take `serverBinary` (or `ZITADEL_SERVER_BINARY`) instead of `cliBin`. The console keeps sign-in, consent, the account page and the MCP connection; the management screens are gone.
