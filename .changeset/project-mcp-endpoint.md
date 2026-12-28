---
"@zitadel/server": minor
"@zitadel/cli": minor
---

A project's own MCP endpoint, `/api/v1/projects/{project_id}/mcp` (with the same `/x/{set}` and `/readonly` suffixes), is served by the server that holds the project. Its tools act on that project alone: a call that leaves `project_id` out means it, and one that names another project is refused. It lists the operations of the project's own paths; the project's access (role assignments, members, invitations) and the platform's own tools stay on `/api/v1/mcp`. In a deployment with cells it is served by the project's cell, so a project's data never passes through the platform. A call on `/api/v1/mcp` that the server answers `421` because another cell holds the project names the project's own endpoint.

On a deployment with cells, `zitadel project create` writes the project's own endpoint to `.mcp.json`, so an agent connects to a project in any region with its project secret.

An MCP client signs in to it as to `/api/v1/mcp`: the endpoint's `401` names its own protected-resource metadata (RFC 9728), at `/.well-known/oauth-protected-resource/api/v1/projects/{project_id}/mcp`, which names the platform's issuer. The platform issues a token for the endpoint's URL (RFC 8707 `resource`), and that token is taken on that project's endpoint alone. The endpoint also takes a project secret, a personal access token, or a token issued for `/api/v1/mcp`. On a server upgraded from before cells, a project whose ID names no cell has no such sign-in: its own endpoint advertises none and takes the project secret, and a person signs in to `/api/v1/mcp`. A standalone server without the platform project (`platform.bootstrap_project` off) has no such sign-in either.
