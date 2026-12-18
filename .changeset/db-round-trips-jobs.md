---
"@zitadel/server": patch
---

Background jobs take, complete, and fail leases in one database round trip each, deleting expired sessions removes their tokens and resource scopes in the same statement, and nested storage transactions no longer open a savepoint per call.
