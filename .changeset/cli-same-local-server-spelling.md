---
"@zitadel/cli": patch
---

The CLI no longer refuses a project when `zitadel.json` and `.env.development.local` name the same local server in different ways, such as `localhost` and `127.0.0.1`.
