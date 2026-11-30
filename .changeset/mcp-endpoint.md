---
"@zitadel/server": minor
---

The server can serve its API to an AI agent as Model Context Protocol tools at `/mcp` (experimental, off by default: set `mcp.enabled` or `NEXTGEN_MCP_ENABLED`). An MCP client sends a project secret as the bearer, and each tool is one operation of the API, called with that credential, so a call is authorized and recorded as the same request over HTTP is. The tools only read unless `mcp.allow_writes` is set; a tool that deletes, revokes or rolls back asks the person at the client to confirm first; and an operation that returns a credential is never a tool.
