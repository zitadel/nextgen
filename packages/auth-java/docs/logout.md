# Logout

`POST /auth/logout` ends the session, expires the cookies and sends the browser to the end-session endpoint of ZITADEL. A `GET` is refused. `/auth/logout/callback` checks `state` and returns to the application.

## Back-channel logout

ZITADEL posts a logout token to `/auth/backchannel-logout`. It is checked and accepted once. It ends sessions only with [stored sessions](sessions.md). Give your own `ZitadelLogoutReceiver` per path in the `logoutReceivers` option.
