# Web components (hosted mode)

Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` and no client ID. Your `/login` page holds `<zitadel-login proxy-path="/__nextgen" project-id="...">`. `UseZitadel` proxies `/__nextgen`, forwarding only ZITADEL cookies, and handles logout. Guard the login page with `auth.Guards.SignedOut()` and other pages with `auth.Guards.Login()`. `auth.Me(session)` reads the profile. See the [hosted example](../examples/hosted/README.md).
