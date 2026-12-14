---
"@zitadel/server": minor
"@zitadel/api": minor
---

The API description and clients no longer list errors that creating an auth attempt, running a flow, completing a project claim or reading the session CSRF token can never return.

**Breaking:** the clientdoc.invalid, clientdoc.not_admitted, clientdoc.unavailable and authreq.code_not_issued types and error classes are gone, as is GetMySessionCsrfTokenNotFound in the Go client. Remove any code that names them.
