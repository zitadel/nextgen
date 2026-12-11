---
"@zitadel/sdk-react": patch
"@zitadel/sdk-vue": patch
"@zitadel/sdk-svelte": patch
"@zitadel/sdk-solid": patch
"@zitadel/sdk-qwik": patch
"@zitadel/server": patch
---

The skills' `vite.config` snippet no longer fails with `Invalid URL` when `ZITADEL_URL` is unset, as in CI, a fresh clone or a hosted build: the dev proxy falls back to the local server's address. The `zitadel-project` skill served on the MCP endpoint points at `zitadel-add-login` instead of `zitadel setup`.
