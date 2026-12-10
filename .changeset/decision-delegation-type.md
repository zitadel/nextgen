---
"@zitadel/server": patch
---

Decision events (`authz.decision.*`, `authz.approval.answered`, `authz.outcome.*`) now carry the `delegation_type` of the caller's token: `exchanged` for a token exchange, `delegated` for a consent or an identity assertion, instead of always `direct`.
