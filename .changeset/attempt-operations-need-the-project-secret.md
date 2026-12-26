---
"@zitadel/server": minor
---

`createSession` and the authentication attempt operations (`/auth_attempts`, their challenges and their handoff) take only the project secret, as documented, and no longer find an attempt that a sign-in call opened.

**Breaking:** These operations answer the publishable key with `401 auth.unauthorized`. Call them from your server with the project secret. `POST /sessions/exchange` still takes either key, and `zitadel start` still signs you in to a local server.
