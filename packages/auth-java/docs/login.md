# Login

Login is the OAuth 2.0 authorization code flow with PKCE. Put `ZitadelServletFilter` on every path: it answers `/auth/login` and `/auth/callback`.

```java
Filter sessions = new ZitadelServletFilter(auth);                // map to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map to the protected paths
```

Without servlets, give each request to `auth.routes()` when `routes().handles(path)` is true.

The library also checks the issuer of the answer (RFC 9207). `/auth/login?return_to=/orders&team=acme` returns to `/orders` and asks for the team `acme`. The library refuses an answer for another team. `return_to` must be a path of the application. `?resource=https://api.example.com` asks for a token of that API (RFC 8707).

To set the options of one login, pass them to `auth.login().start`:

```java
auth.login().start(request, ZitadelLoginStartOptions.builder()
        .returnTo("/orders").team(ZitadelTeamId.of("acme")).build());
```

`ZitadelLoginStartOptions` also takes `scopes`, `loginHint`, `idpHint`, `uiLocales`, `prompt`, `assurance`, `resources` and `projects`. The answer has the address and the cookies to set.

## Run own rules after a login

A `ZitadelLoginHook` can refuse or change a session. It cannot change who signed in.

```java
ZitadelLoginHook block = session -> {
    if (session.userId().value().startsWith("blocked-")) {
        throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED);
    }
    return session;
};
ZitadelAuthOptions.builder().loginHooks(List.of(block)).build();
```

## Log in from a command-line tool

The tool opens the browser and waits for the answer on a local port (RFC 8252). It fails with `try_again` after five minutes.

```java
ZitadelTokenSet tokens = new ZitadelLoopbackLogin(auth.login()).login(address -> openBrowser(address));
```
