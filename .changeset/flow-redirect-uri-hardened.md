---
"@zitadel/server": patch
---

`POST /flows` now checks the `redirect_uri` a caller sends: it must be a page on the origin that sent the request, as an absolute URL or a path such as `/dashboard`. A target on another site, one a browser could read as another host, a request without an `Origin` header, or a `redirect_uri` sent together with `auth_request_id` is refused with `400 req.invalid`. Before, any address was stored and the sign-in ended by sending the browser there.
