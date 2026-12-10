---
"@zitadel/server": minor
"@zitadel/api": minor
---

**Breaking:** the scopes `release.read`, `release.write`, `deployment.read` and `deployment.write` are gone. `getLoginConfig` asks `login_config.read`; `applyLoginConfig` and `undoLoginConfig` ask `login_config.write`, besides the write scope of each kind they change.
