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

`ZitadelServletFilter` mapped to `/*` serves `POST /auth/logout`, the paths under `/__nextgen/` and the OAuth metadata at `/.well-known/oauth-authorization-server/__nextgen/oauth/`. The components reach ZITADEL through those paths, from the address of your application. There are no login or callback routes.

The proxy adds the secret of the project to the one call that completes a login, and only when your own pages make it. It forwards only ZITADEL cookies. The project secret stays on the server. It needs a ZITADEL server of the next version.

## Login page

Your application serves the page at `loginPath`, which is `/login` by default.

```html
<!doctype html>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="YOUR_PROJECT"></zitadel-login>
```

Protect the page so that a signed-in user is sent away, unless the query has work to finish. The page must not sit behind the login guard, which answers 500.

## Session

`ZitadelHostedSession` asks ZITADEL who the user is, and `auth.me(session)` reads the data of the user from ZITADEL. Session tokens are opaque to the library.

## Behind a proxy

Set `trustForwardedHeaders` (default off) to read `X-Forwarded-Host`, `-Proto` and `-For`, or set `redirectUrl` to fix the public address. Each call to ZITADEL ends after `proxyTimeout` (5 seconds by default).

The hosted proxy takes a `clientAddress` function that gives the address of the browser. Use it when a platform hides that address.

See [example](../examples/hosted).
