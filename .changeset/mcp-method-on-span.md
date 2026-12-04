---
"@zitadel/server": patch
---

The MCP endpoint no longer offers list-changed notifications for its tools and resources, which it never sent: a client that followed the offer held a `subscriptions/listen` stream open until the server's 30-second write timeout cut it, and opened the next one a second later. A request to the endpoint also carries its JSON-RPC method on its server span as `mcp.method.name` (`_OTHER` for a method the specification does not name), so a tool call can be measured apart from the lists on the same route.
