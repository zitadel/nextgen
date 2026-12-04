---
"@zitadel/server": minor
---

A tool call through the MCP endpoint now records its client: the call's `request.api` event carries `metadata.mcp` with the `clientInfo` name and version the client sent (answered to project admins only, as a user agent is), the MCP revision it speaks, and `confirmed: true` when the client sent the call again with a yes to the endpoint's question, which the client reports and the server cannot verify. Two new metrics, `zitadel.mcp.tool.calls` and `zitadel.mcp.confirmations`, count what became of each call and each question, by whether the client's revision can ask its user.
