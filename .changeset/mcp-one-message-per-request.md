---
"@zitadel/server": patch
---

The MCP endpoint takes one JSON-RPC message per request and answers a batch with 400, whatever protocol revision the client speaks; MCP removed batches in revision 2025-06-18. The question before a call that deletes, revokes, rolls back or deploys shows every id and target and shortens only a long text, such as a deployment's message, and a call too long to show is refused. A fault while a tool call is handled is answered with an error on that call.
