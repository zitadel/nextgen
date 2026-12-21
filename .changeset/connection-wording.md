---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/config": minor
---

The console, the API reference, the server's error messages and the CLI call identity providers connections throughout. The console's Connections tab lives at `/authentication?tab=connections` and a connection's page at `/authentication/connections/<id>`. The CLI's `--json` refusal reasons are `connection-*` instead of `idp-*`, and `@zitadel/config` exports `connectionConfigSchema`, `CONNECTION_DEFAULTS` and `normalizeConnectionBody` instead of their `idp` names.
