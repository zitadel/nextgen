---
"@zitadel/server": minor
---

Claude can manage Zitadel for a team member: the platform issuer takes an identity assertion (ID-JAG) from a trusted issuer on a team of the platform project and issues a token for Zitadel's MCP endpoint, capped by the person's grants, while operations that let someone in or lock someone out answer `403 auth.approval_required`. See [Let agents act for your users](https://preview.zitadel.com/docs/guides/agents-acting-for-users).
