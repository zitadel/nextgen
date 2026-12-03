---
"@zitadel/cli": minor
---

`zitadel setup` writes `.mcp.json` at the app's root, so Claude Code and the Copilot agent in VS Code started in the app are connected to the server's MCP endpoint (`/api/v1/mcp`) without a further step. The committed file holds no secret: Claude Code reads the project secret from the git-ignored `.zitadel/secret` through the file's `headersHelper`, and VS Code fills `${ZITADEL_PROJECT_SECRET}` from its environment. Setup adds its server beside the servers a `.mcp.json` already names, and leaves alone one that already names `zitadel`.
