# Logout

`POST /auth/logout` ends the session, expires the cookies and sends the browser to the end-session endpoint of ZITADEL. The route is answered by `auth.routes()`, and the Ktor adapter does not mount it, so an application maps its own `POST` route to that handler. A `GET` and a request of another site are refused. `/auth/logout/callback` checks `state` and returns to the application.

To start a logout yourself, call `auth.logout().start(request, options)`. The options are a `ZitadelLogoutStartOptions` with the `returnTo` page and whether the tokens are revoked. The result has the `location` to redirect to and the `cookies` to set:

```kotlin
val ended =
    auth.logout().start(
        request,
        ZitadelLogoutStartOptions(returnTo = "/bye", revokeTokens = true),
    )
```

`ZitadelLogoutStartOptions.none()` has no `returnTo` and does not revoke the tokens. `auth.logout().finish(request)` completes the callback in the same way.

ZITADEL posts a logout token to `/auth/backchannel-logout`. The token is checked and accepted once. It ends sessions only with [stored sessions](sessions.md), because a cookie session has no index to find a user's sessions. The route is added when the session source keeps an index. Give your own `ZitadelLogoutReceiver` per path in the `logoutReceivers` option, and `auth.logout().backChannel()` is the receiver of the library.

```kotlin
val auth =
    ZitadelAuth(
        ZitadelAuthConfig.fromEnv(System.getenv()),
        ZitadelAuthOptions.builder().logoutReceivers(mapOf("backchannel-logout" to receiver)).build(),
    )
```

`ZitadelFakeIssuer.logoutToken(userId, sessionId)` builds a back-channel logout token for a test. See [testing](testing.md).

## Hosted login

With the [hosted login](web-components.md), `POST /auth/logout` ends the session at ZITADEL and clears the cookies. It clears them also when ZITADEL does not answer.
