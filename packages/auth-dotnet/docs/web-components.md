# Web components (hosted mode)

Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` and no client ID. Your `/login` page holds `<zitadel-login proxy-path="/__nextgen" project-id="...">`. `UseZitadel` proxies `/__nextgen`, forwarding only ZITADEL cookies, and handles logout. Guard the login page with `auth.Guards.SignedOut()` and other pages with `auth.Guards.Login()`. `auth.Me(session)` reads the profile. See the [hosted example](../examples/hosted/README.md).

## Routes

`auth.Routes()` serves `POST /auth/logout`, the paths under `/__nextgen/` and the OAuth metadata at `/.well-known/oauth-authorization-server/__nextgen/oauth/`. The components reach ZITADEL through those paths, from the address of your application. There are no login or callback routes. The proxy adds the secret of the project to the one call that completes a login, and only when your own pages make it.

## Login page

Your application serves the page at `LoginPath`, which is `/login` by default.

```html
<!doctype html>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="your-project-id"></zitadel-login>
```

Protect the page with `auth.Guards.SignedOut("/")`. Do not protect it with the login guard, which answers 500.

## Session

The cookie of the application is `__Host-zitadel_session_<project>`. A session of the same project in the cookie `zitadel_session` of the server is copied into it, and is retired at sign-in and sign-out. Session tokens are opaque.

## Behind a proxy

Set `TrustForwardedHeaders` to read `X-Forwarded-Host`, `-Proto` and `-For`, or set `RedirectUrl` to fix the public address. Each call ends after `ProxyTimeout`.
