---
"@zitadel/server": minor
"@zitadel/api": minor
---

An agent's call that lets someone in or locks someone out now waits for a person instead of being refused. Called with an OAuth access token, creating a grant, invitation, team membership, personal access token, destination or client secret, deleting a grant or destination, setting a password or passkey, revoking a delegation, setting a team's connection or trusted issuer, and adding or removing an origin of the platform project answer `403 auth.approval_required` with `decision_id`, `approval_id` and `approval_url`. The person the agent acts for, or an admin of the project, approves on the approval page, and the same request sent again goes through once. The MCP endpoint turns the answer into a URL question for clients that open links. The decision and its outcome are `authz` events of the project the call acts on. See [Decisions and approvals](https://preview.zitadel.com/docs/guides/decisions-and-approvals#when-an-agent-manages-zitadel).
