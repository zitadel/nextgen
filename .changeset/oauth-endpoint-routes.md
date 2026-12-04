---
"@zitadel/server": patch
---

A request to an OAuth endpoint is traced and logged under that endpoint's route, such as `/oauth/{tenant}/token` or `/oauth/authorize`, where every authorize, token, revoke, JWKS, userinfo and end-session request shared the route `/oauth/`, so their latency and errors can be told apart.
