---
"@zitadel/server": patch
---

A request to the MCP endpoint now carries its JSON-RPC method on its server span as `mcp.method.name`, so a `subscriptions/listen` stream, which stays open for the server's 30-second write timeout, can be left out of latency measurements and tool calls on the same route can be measured on their own.
