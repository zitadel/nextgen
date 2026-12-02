---
"@zitadel/server": minor
---

A user already signed in on the issuer's origin is no longer asked to sign in again. `POST /flows` for an `auth_request_id` reads the browser's session cookie: an active session of the project, signed in to an active user within the request's `max_age`, answers a request whose client needs no consent at once. The response's step is terminal (`complete: redirect`) with the code in `redirect_uri`, no `handoff_token` and no flow cookie. `prompt=login` and `prompt=select_account` still ask for a sign-in, and so does a client that needs consent. The authorization endpoint now accepts `prompt=none` instead of refusing it with `interaction_required`. When no session can answer, the flow ends at once at the client's redirect URI with `error=login_required`, or `error=consent_required` when the client needs consent.
