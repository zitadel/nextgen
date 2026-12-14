---
"@zitadel/api": minor
---

A failed API call now throws a class that says what happened. `ApiError` is still the base, so code that catches it keeps working. Each HTTP status code has its own class, such as `HttpNotFoundError`, under `HttpClientError` or `HttpServerError`. Each error code the API documents has a class under its status, such as `ProjNotFoundError` from `@zitadel/api/generated/errors`. The `name` of a thrown error is now the name of its class.
