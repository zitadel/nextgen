---
"@zitadel/server": minor
---

The MCP endpoint takes one JSON-RPC message per request, whatever protocol revision the client speaks. The question before a call that deletes, revokes, rolls back or deploys shows every argument in full, except that a deployment's long message is shortened, and a call too long to show is refused. A fault while a tool call is handled is answered with an error on that call.

**Breaking:** a client on MCP revision 2025-03-26 or earlier that sends several messages in one request (a batch) is answered with 400. Send each message in a request of its own; MCP removed batches in revision 2025-06-18.
