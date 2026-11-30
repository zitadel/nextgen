---
"@zitadel/components": patch
---

`<zitadel-logout>` renders only for a signed-in visitor. While the session loads, and when `GET /sessions/me` answers `401 auth.unauthorized` or `404 sess.not_found` (or names no user), the avatar menu renders nothing instead of an empty avatar with a Sign out button for nobody. Only the backend's own answers count: a network error, a 5xx, a gateway's 401 or 404 without the backend's code, or a 200 that is not a session keeps the avatar and shows the error. A sign-out the backend answers with "no session" now succeeds, since the session is already gone.
