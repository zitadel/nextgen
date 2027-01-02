# Log users out

`POST /auth/logout` ends the session of the application. It then sends the browser to the logout page of the server.

The library keeps a sealed cookie with a random `state`. `/auth/logout/callback` accepts the return only when the `state` matches that cookie.

`ZitadelLogoutStartOptions::new().revoke_tokens()` also cancels the tokens of the session.

## Messages from the server

The server can send a logout message to `/auth/backchannel-logout`. This needs sessions in your own store, because a cookie session cannot be ended from the server side. See [sessions](sessions.md). If the store is not reachable, the receiver answers 503, and the server can send the message again.
