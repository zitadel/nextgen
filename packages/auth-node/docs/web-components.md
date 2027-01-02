# Web components

The Zitadel web components run the login on your own page and keep the session at ZITADEL. The library calls this the hosted login. It needs no OIDC client.

## Settings

Set three variables and leave `ZITADEL_CLIENT_ID` unset.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_URL` | Address of your ZITADEL instance. |
| `ZITADEL_PROJECT_ID` | Project of the application. |
| `ZITADEL_PROJECT_SECRET` | Secret of the project. |

## Routes

`auth.routes()` serves `POST /auth/logout`, the paths under `/__nextgen/` and the OAuth metadata at `/.well-known/oauth-authorization-server/__nextgen/oauth/`. The components reach ZITADEL through those paths, from the address of your application. There are no login or callback routes.

The proxy adds the secret of the project to the one call that completes a login, and only when your own pages make it.

## Login page

Your application serves the page at `loginPath`, which is `/login` by default.

```html
<!doctype html>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="your-project-id"></zitadel-login>
```

Protect the page with `auth.guards.signedOut("/")`. The guard sends a signed-in user away, unless the query has work to finish. Do not protect it with the login guard, which answers 500.

## Session

The session names the user with `identifier`, `identifierProperty` and `display`. `auth.me(session)` reads the data of the user from ZITADEL.

The cookie of the application is `__Host-zitadel_session_<project>`. A session of the same project in the cookie `zitadel_session` of the server is copied into it, and is retired at sign-in and sign-out.

Session tokens are opaque. The library does not read JWT session tokens, because the server does not serve their keys.

## Behind a proxy

Set `trustForwardedHeaders` to read `X-Forwarded-Host`, `-Proto` and `-For`, or set `redirectUrl` to fix the public address. Each call ends after `proxyTimeoutMs`.

`toNodeHandler` tells the proxy the address of the browser. On another platform, pass the `clientAddress` option.

The [example](https://github.com/zitadel/nextgen/blob/main/packages/auth-node/examples/hosted/README.md) is a complete application.
