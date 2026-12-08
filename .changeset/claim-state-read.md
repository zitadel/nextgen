---
"@zitadel/cli": patch
---

`zitadel status` and `zitadel doctor` ask the server for a cloud project's owning team when `.zitadel/secret` names none, so a project claimed from another machine no longer reads as temporary, and `zitadel claim` and `zitadel doctor --fix` record the team in `.zitadel/secret`. On a project that is already claimed, `zitadel claim` links the project's page in the console the platform named, instead of guessing `/ui/console/` from the server's host.
