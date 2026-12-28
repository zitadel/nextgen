# Sessions

`ZitadelServletFilter.session(request)` is the session of a request. By default it lives in encrypted cookies, shared in format by all Zitadel auth libraries.

`session.accessToken()` is the token of the user. A token that is due is renewed, once for concurrent requests. A refused renewal ends a stored session, and a cookie session when its token expired. A server outage keeps the session.

## Stored sessions

The tokens stay on your server and the cookie holds only an ID. Back-channel logout needs this.

```java
var source = new ZitadelStoredSession(store, new ZitadelSealer(secrets), lifetime, ZitadelClock.SYSTEM, true);
ZitadelAuthOptions.builder().sessionSource(source).build();
```

`store` implements `ZitadelUserSessionStore` (and `ZitadelSessionIndex` for logout by user). `ZitadelMemoryStore` is for one process. Check yours with `ZitadelUserSessionStoreContract`.

## Use the session of the web components

In the hosted mode, `ZitadelHostedSession` asks ZITADEL who the user is, and `auth.me(session)` reads the data of the user. See [web components](web-components.md).

## Teams and other APIs

`auth.sessions().switchTeam(session, team)` asks for a new login when the session has no access to the team. `auth.tokens().accessTokenFor(session, resource)` gets a token for another API that the login asked for.
