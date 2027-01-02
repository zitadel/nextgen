# Logout

`POST /auth/logout` ends the session, revokes the refresh token, and sends the browser to the logout page of ZITADEL. The form field or query parameter `return_to` names the page to return to. A request of another site is refused.

`POST /auth/backchannel-logout` receives the logout messages of ZITADEL. It needs a session source that stores sessions, because a cookie session lives in the browser only.

`ZitadelFakeIssuer` of `@zitadel/auth/testkit` builds such a message with `logoutToken`.

## Hosted login

With the [hosted login](web-components.md), `POST /auth/logout` ends the session at ZITADEL and clears the cookies. It clears them also when ZITADEL does not answer.
