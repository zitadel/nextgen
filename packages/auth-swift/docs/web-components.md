# Web components and the hosted mode

Without a client ID, `ZITADEL_PROJECT_ID` turns on the hosted mode: the login runs in the Zitadel web components on your page. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. Send `/auth/logout`, `/__nextgen/` and `/.well-known/oauth-authorization-server/__nextgen/` to `auth.routes()`. Guard the login page with `auth.guards.signedOut()` and other pages with `auth.guards.login()`. `auth.me(session)` reads the own data of the user. The proxy forwards only cookies of ZITADEL.
