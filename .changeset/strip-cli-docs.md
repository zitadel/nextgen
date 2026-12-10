---
"@zitadel/server": minor
"@zitadel/config": minor
"@zitadel/api": minor
---

The docs, skills, READMEs and API descriptions now describe Zitadel through the MCP server and the login config (`getLoginConfig`, `applyLoginConfig`, `undoLoginConfig`) and no longer mention the CLI, releases, deployments or a `.zitadel/` folder. **Breaking:** `@zitadel/config` drops the `.zitadel/` scaffold READMEs (`schemasReadmeContent`, `flowsReadmeContent`, `policiesReadmeContent`, `brandingReadmeContent`), and `@zitadel/api`'s operation list drops the `cli` field, with the `x-zitadel-cli` extension it read.
