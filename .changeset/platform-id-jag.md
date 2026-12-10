---
"@zitadel/server": minor
---

The platform issuer takes an identity assertion (ID-JAG) of a trusted issuer set on a team of the platform project, such as a Claude organization's, and issues a token for Zitadel's own MCP endpoint to the team member with the assertion's email. The API takes such a token without a session while its `id_jag` delegation stands and the person is active, with its scopes as a ceiling over the person's grants. An operation that lets someone in or locks someone out, and a change to the platform project's own login config or origins, answers such a token with `403 auth.approval_required`.
