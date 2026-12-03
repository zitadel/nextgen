---
"@zitadel/server": patch
---

The authorization endpoint answers a `POST` from another site, or from a browser that does not say where it came from, with a `303` to the same request as a `GET`. A browser sends no `SameSite=Lax` cookie with another site's `POST`, so the endpoint could not see the binding cookies it held and expired none of them; the `GET` sends them, and a browser keeps at most 10. A `POST` from the issuer's own site is answered as before. `auth_request_id` on `POST /flows` now says that a request stays open 15 minutes from the authorization endpoint's redirect, however long its flow takes.
