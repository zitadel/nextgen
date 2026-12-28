# Logout

`POST /auth/logout` ends the session, expires the cookies and sends the browser to the end-session endpoint of ZITADEL. The form field or query parameter `return_to` names the page to return to. A `GET` and a request of another site are refused. `/auth/logout/callback` checks `state` and returns to the application.

## Back-channel logout

ZITADEL posts a logout token to `/auth/backchannel-logout`. It is checked and accepted once. It ends sessions only with [stored sessions](sessions.md). Give your own `ZitadelLogoutReceiver` per path in the `logoutReceivers` option.

To start a logout yourself, call `auth.logout().start(request, new ZitadelLogoutStartOptions("/bye", true))`.

`ZitadelFakeIssuer.logoutToken` builds a back-channel logout token for a test.

## Hosted login

With the [hosted login](web-components.md), `POST /auth/logout` ends the session at ZITADEL and clears the cookies. It clears them also when ZITADEL does not answer.
