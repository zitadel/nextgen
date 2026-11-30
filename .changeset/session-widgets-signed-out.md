---
"@zitadel/components": patch
---

`<zitadel-logout>` renders only for a signed-in visitor. While the session loads, when `GET /sessions/me` answers that there is no session (or names no user), and when the session cannot be read at all, the avatar menu renders nothing instead of an empty avatar with a Sign out button for nobody. A sign-out the backend answers with "no session" (`401 auth.unauthorized` or `404 sess.not_found`) now succeeds, since the session is already gone; any other failed sign-out still shows its error.
