# Login

Login is the OAuth 2.0 authorization code flow with PKCE. `auth.login()` starts it and finishes it. The Ktor adapter does not mount the login routes, so the application serves `/auth/login` and `/auth/callback` itself, with the two calls below.

`auth.login().start(request, options)` builds the address of the login and the cookie that keeps the attempt. Pass `null` as the request when the login starts in a route of your own. The result has the `location` to redirect to and the `cookies` to set:

```kotlin
get("/auth/login") {
    val started =
        auth.login().start(
            null,
            ZitadelLoginStartOptions.builder()
                .returnTo("/orders")
                .team(ZitadelTeamId.of("acme"))
                .build(),
        )
    started.cookies.forEach { call.response.headers.append(HttpHeaders.SetCookie, it) }
    call.respondRedirect(started.location)
}
```

`auth.login().finish(request)` completes the callback. Its request is a `ZitadelHttpRequest` made from the callback address and the `Cookie` header of the browser, such as `ZitadelHttpRequest.of("GET", url).withHeader("cookie", cookieHeader)`. The result is a `ZitadelLoginResult` with the session that was opened, the cookies to set on the response, and the `returnTo` path, which is always on this site. The library checks the issuer of the answer (RFC 9207). An answer from another issuer fails with `issuer_mismatch`, and an answer that does not match the attempt fails with `callback_invalid`.

`ZitadelLoginStartOptions` takes `returnTo`, `scopes`, `team`, `loginHint`, `idpHint`, `uiLocales`, `prompt`, `assurance`, `resources` and `projects`, and each has a builder method of the same name. `returnTo` must be a path of the application. `resources` asks for a token of an API (RFC 8707), and `team` asks for the team, which the login refuses for an answer of another team.

## Run own rules after a login

A `ZitadelLoginHook` can refuse or change a session. It cannot change who signed in. A hook is a `fun interface` that returns the session after the login, and the hooks run in the order given:

```kotlin
val block =
    ZitadelLoginHook { session ->
        if (session.userId().value.startsWith("blocked-")) {
            throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED)
        }
        session
    }
val auth =
    ZitadelAuth(
        ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().loginHooks(listOf(block)).build(),
    )
```

A hook that fails with any error other than `login_refused` makes the login refused with `login_refused`. A session that differs in user, server session or tokens is refused with a configuration error for `loginHooks`.

## Log in from a command-line tool

The tool opens the browser and waits for the answer on a local port (RFC 8252). `ZitadelLoopbackLogin` takes the login of the application, and its `login` function takes the function that opens the address. It waits for five minutes and then fails with `try_again`.

```kotlin
val tokens = ZitadelLoopbackLogin(auth.login()).login { address -> openBrowser(address) }
```

The `ZitadelLoopbackLogin` result is a `ZitadelTokenSet`. Keep it as you keep any token.
