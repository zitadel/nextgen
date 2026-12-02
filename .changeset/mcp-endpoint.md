---
"@zitadel/server": minor
---

The server serves its API to an AI agent as Model Context Protocol tools at `/api/v1/mcp` (experimental). An MCP client sends a project secret as the bearer, and each tool is one operation of the API, called with that credential, so a call is authorized and recorded as the same request over HTTP is and the endpoint gives a caller nothing the API does not. A client is shown the tools its credential's scopes cover, by the scopes each operation names in the OpenAPI document, so a project secret is shown them all; a tool that deletes, revokes, rolls back, deploys or replaces a user's password asks the person at the client to confirm first; and a tool whose operation returns a credential, or a link that hands out a role or a project, says so in its description. Set `mcp.enabled` (`NEXTGEN_MCP_ENABLED`) to `false` to turn the endpoint off.
