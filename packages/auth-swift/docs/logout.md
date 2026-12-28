# Logout

`POST /auth/logout` ends the session, revokes the refresh token and sends the browser to the logout page of ZITADEL, so use a form. The form field or query parameter `return_to` names the page to return to, which must stay on your site. A request of another site is refused. Cookies are cleared even when the metadata of the server cannot be read.

`POST /auth/backchannel-logout` receives the logout messages of ZITADEL. It needs a [session source that stores sessions](sessions.md), because a cookie session lives in the browser only. `routes()` serves it when the session source is a `ZitadelStoredSession` with an index.

`ZitadelFakeIssuer` of `ZitadelAuthTestKit` builds such a message with `logoutToken`.

## Hosted login

With the [hosted login](web-components.md), `POST /auth/logout` ends the session at ZITADEL and clears the cookies. It clears them also when ZITADEL does not answer.
