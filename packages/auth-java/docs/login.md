# Login

Login is the OAuth 2.0 authorization code flow with PKCE. Put `ZitadelServletFilter` on every path: it answers `/auth/login` and `/auth/callback`.

```java
Filter sessions = new ZitadelServletFilter(auth);                // map to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map to the protected paths
```

Without servlets, give each request to `auth.routes()` when `routes().handles(path)` is true.

## Options of one login

```java
auth.login().start(request, ZitadelLoginStartOptions.builder()
        .returnTo("/orders").team(ZitadelTeamId.of("acme")).build());
```

`ZitadelLoginStartOptions` also takes `scopes`, `loginHint`, `idpHint`, `uiLocales`, `prompt`, `assurance`, `resources` and `projects`. The answer has the address and the cookies to set.

A `ZitadelLoginHook` in the `loginHooks` option may change the session after a login.

## Command-line tools

```java
ZitadelTokenSet tokens = new ZitadelLoopbackLogin(auth.login()).login(address -> openBrowser(address));
```
