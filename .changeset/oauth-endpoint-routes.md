---
"@zitadel/server": patch
---

A request to an OAuth endpoint is traced under that endpoint's route, such as `/oauth/{tenant}/token` or `/oauth/authorize`, and its request log line carries that route as `http.route`. Before, every authorize, token, revoke, JWKS, userinfo and end-session request had the server span route `/oauth/` and no route on its log line, so their latency and errors could not be told apart.
