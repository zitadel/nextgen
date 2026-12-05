---
"@zitadel/server": patch
---

On a multi-region CockroachDB, a request asks whether its user is active once, before its first access check, when the user is homed in another region. The access checks that follow read only the authorization tables, so a console page for a project in another residency no longer waits for the user's home region once or twice per check.
