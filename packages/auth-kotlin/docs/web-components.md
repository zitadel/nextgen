# Web components

The Zitadel web components run the login on your own page and keep the session at ZITADEL. The library calls this the hosted login. It needs no OIDC client.

## Settings

Set three variables and leave `ZITADEL_CLIENT_ID` unset.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_URL` | Address of your ZITADEL instance. |
| `ZITADEL_PROJECT_ID` | Project of the application. |
| `ZITADEL_PROJECT_SECRET` | Secret of the project. |

With these variables, `ZitadelAuthConfig.fromEnv(System.getenv())` builds the hosted configuration. In code, `ZitadelAuthConfig.builder().issuer(url).projectId(id).projectSecret(secret).build()` does the same.

## Routes

`auth.routes()` answers the paths of the hosted login: `POST /auth/logout`, the paths under `/__nextgen/`, and the OAuth metadata at `/.well-known/oauth-authorization-server/__nextgen/oauth/`. The components reach ZITADEL through those paths, from the address of your application. There are no login or callback routes in the hosted mode. The Ktor adapter does not mount these routes, so an application maps its own Ktor routes to `auth.routes()`, which takes a `ZitadelHttpRequest` and answers a `ZitadelHttpResponse`.

The proxy adds the secret of the project to the one call that completes a login, and only when your own pages make it. It forwards only ZITADEL cookies. The project secret stays on the server. It needs a ZITADEL server of the next version.

## Login page

Your application serves the page at `loginPath`, which is `/login` by default.

```html
<!doctype html>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="YOUR_PROJECT"></zitadel-login>
```

Protect the page with `auth.guards().signedOut()`, which lets a caller without a session through and sends a signed-in user to `/`. Use `signedOut(redirectTo)` to send the user somewhere else. The page must not sit behind the login guard, which answers 500 for it.

## Session

`auth.me(session)` reads the data of the user from ZITADEL, for the session that a guard found. Session tokens are opaque to the library.

```kotlin
get("/me") {
    val me = auth.me(ZitadelKtor.session(call))
    call.respondText(me?.toString() ?: "anonymous")
}
```

## Behind a proxy

Set `trustForwardedHeaders(true)` on the configuration builder (default off) to read `X-Forwarded-Host`, `X-Forwarded-Proto` and `X-Forwarded-For`, or set `redirectUrl` to fix the public address. Each call to ZITADEL ends after `proxyTimeout`, which is 5 seconds by default. Set it with `proxyTimeout(Duration)` on the configuration builder.

The hosted proxy takes a `clientAddress` function in the options, which gives the address of the browser. Use it when a platform hides that address.
