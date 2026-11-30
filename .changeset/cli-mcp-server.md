---
"@zitadel/cli": minor
---

`zitadel mcp` serves the Zitadel API to an AI agent as MCP tools on stdio, one tool per operation, with the server and project secret every other command uses. It is experimental. The tools only read unless you start it with `--allow-writes`, which works in the `development` environment only; a tool that deletes, revokes or rolls back asks you to confirm in the MCP client first, and `--dry-run` answers a write with its request instead of sending it. An operation that returns a credential is never a tool, so no secret reaches the agent.
