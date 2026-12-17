---
"@zitadel/sdk-angular": minor
"@zitadel/server": minor
---

Adds `provideZitadel()`, which registers the project once in `app.config.ts`, so widgets and hooks read it without a `project` input. `configureZitadel` and the `project` input keep working.
