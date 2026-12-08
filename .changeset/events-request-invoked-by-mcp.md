---
"@zitadel/server": minor
---

A `request.api` event of a call an AI agent made through the MCP endpoint now carries `metadata.invoked_by: "mcp"`, so an agent's calls can be told from the same credential's direct calls to the API ([Investigate with events](https://preview.zitadel.com/docs/guides/investigate-with-events#list-the-requests-that-failed)).
