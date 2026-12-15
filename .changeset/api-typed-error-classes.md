---
"@zitadel/api": minor
---

A failed API call now throws a class that says what happened. `ApiError` is still the base, so code that catches it keeps working. Each HTTP status code has its own class, such as `HttpNotFoundError`, under `HttpClientError` or `HttpServerError`. Each error code the API documents has a class under its status, such as `ProjNotFoundError` from `@zitadel/api/generated/errors`. A code answered with two statuses has one class under the class the two share.

**Breaking:** the `name` of a thrown error is the name of its status class, such as `HttpNotFoundError`, and no longer `ApiError`. Match with `instanceof ApiError` instead.
