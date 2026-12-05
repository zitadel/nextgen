---
"@zitadel/server": patch
---

Database query spans are named after the statement method or transaction they run for (`SELECT tokenStatements.GetTokenByID`, `COMMIT tx TokenService.Create`) and carry it as `db.query.summary`, with `server.address`, `db.namespace` and, on CockroachDB, the SQL gateway's region as `zitadel.db.gateway_region`. Each transaction has a span of its own, `tx <method>`, that counts its attempts in `zitadel.db.tx.attempts`. With region forwarding on, a request that names no project, such as `GET /users/me`, is forwarded once its credential names the project, under the same rules as a request that names it.
