# Sessions

`ZitadelServletFilter.session(request)` is the session of a request. By default it lives in encrypted cookies, shared in format by all Zitadel auth libraries.

## Keep sessions on the server

The tokens stay on your server and the cookie holds only an ID. Use a stored session when the cookie must stay small, or when logout must end the session at once. Back-channel logout needs this.

```java
var source = new ZitadelStoredSession(store, new ZitadelSealer(secrets), lifetime, ZitadelClock.SYSTEM, true);
ZitadelAuthOptions.builder().sessionSource(source).build();
```

`store` implements `ZitadelUserSessionStore` (and `ZitadelSessionIndex` for logout by user). `ZitadelMemoryStore` is for one process. Check yours with `ZitadelUserSessionStoreContract`. The memory store keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped.

## Use the session of the web components

In the hosted mode, `ZitadelHostedSession` asks ZITADEL who the user is, and `auth.me(session)` reads the data of the user. See [web components](web-components.md).

## Renewal

`session.accessToken()` is the token of the user. A token that is due is renewed, once for concurrent requests. A refused renewal ends a stored session, and a cookie session when its token expired. A server outage keeps the session, and the stored record is not written back: the tokens of the store stay as they are until a renewal succeeds.

`auth.tokens().accessTokenFor(session, resource)` gets a token for another API that the login asked for.
