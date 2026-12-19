---
"@zitadel/server": minor
---

A project's own MCP endpoint, `/api/v1/projects/{project_id}/mcp` (with the same `/x/{set}` and `/readonly` suffixes), is served by the server that holds the project. Its tools act on that project alone: a call that leaves `project_id` out means it, and one that names another project is refused. It lists the operations of the project's own paths; the project's access (role assignments, members, invitations) and the platform's own tools stay on `/api/v1/mcp`. In a deployment with cells it is served by the project's cell, so a project's data never passes through the platform. A call on `/api/v1/mcp` that the server answers `421` because another cell holds the project names the project's own endpoint.

The endpoint publishes no OAuth metadata of its own yet: it takes a project secret, a personal access token, or a token issued for `/api/v1/mcp`.
