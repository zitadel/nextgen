---
"@zitadel/server": patch
---

Approvals have a page: a decision's `approval.url` opens `/console/approvals/{id}`, which signs the approver in afresh on the approval's own project with a built-in client and shows what the agent asks, who asked and which rule asked, with Approve and Decline. `GET /approvals/{id}/sign_in` names where to sign in, and answers `404` once nothing waits. The page's client only answers approvals: every issuer refuses it a sign-in that is not fresh (`max_age=0` or `prompt=login`), a token for an API, and a token exchange.
