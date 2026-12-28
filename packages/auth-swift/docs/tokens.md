# Tokens

`auth.tokens.service()` gets and caches a client credentials token; `assertion` exchanges a signed assertion; `accessTokenFor(session, resource:)` gets a token for another API; `revoke` ends one. `session.accessToken()` is the token of the user. A `ZitadelSecret` never prints; only `reveal()` gives the text.
