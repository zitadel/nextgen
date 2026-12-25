---
"@zitadel/server": minor
---

The MCP endpoint asks you before an agent gives somebody access: a role assignment, a role on a team, a team membership, an invitation, a project claim or a published sign-in connection. A client that can't ask its user sends the call as before. A question is at most 2,000 bytes, or 8,000 for a deployment, a connection and a personal access token, and a call with longer arguments is refused, so you can read all of it. A client that says it can't ask its user now gets a refusal that says so when it deletes or deploys. Tools that read no longer carry `openWorldHint: false`, because their answers can hold text that your users wrote.

**Breaking:** an MCP client that declares `elicitation` but runs with nobody to answer no longer gets these calls sent unless it answers the question with a yes. Leave `elicitation` out of the capabilities such a client declares, or call the API directly.
