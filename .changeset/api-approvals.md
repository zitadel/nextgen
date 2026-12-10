---
"@zitadel/server": minor
---

Approvals for decisions that ask: `getApproval`, `approve` and `decline`
answer one approval, each approver once, after a passkey or single sign-on in
the last 5 minutes. Neither the user an agent acts for nor the agent may
approve. `createGrant` takes the relation `approver` with an `api` identifier
to name who may approve for an API; approvers are the project's own users
and teams.
