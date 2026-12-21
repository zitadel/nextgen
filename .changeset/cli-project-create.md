---
"@zitadel/cli": minor
---

Add `zitadel project create --origin <url>`: it creates a project and links the folder to it without touching the app. The project's secret goes into `.zitadel/secret`, `.env.development.local` and `.env.local`, which `.gitignore` keeps out of version control, and the output names the project by its id alone, so an agent that runs it never sees the secret. It also writes `zitadel.json`, the default configuration under `.zitadel/` and `.mcp.json`; `deploy` publishes the configuration next.
