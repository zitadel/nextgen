---
"@zitadel/server": minor
---

A cell on Cloud Run can call its platform with a Google ID token of its service account (`NEXTGEN_CELL_PLATFORM_AUTH=google`), in `X-Serverless-Authorization`, so the request's own `Authorization` and the cell's signed assertion pass through unchanged.
