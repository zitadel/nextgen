---
"@zitadel/server": patch
---

Sign-in/sign-up steps and OAuth issuer requests now reuse the already-loaded project on the request context instead of reading the project from the database a second time.
