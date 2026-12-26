# Logout

`POST /auth/logout` ends the session, revokes the refresh token, and sends the browser to the logout page of ZITADEL.

`POST /auth/backchannel-logout` receives the logout messages of ZITADEL. It needs a session source that stores sessions, because a cookie session lives in the browser only.

`ZitadelFakeIssuer` of `@zitadel/auth/testkit` builds such a message with `logoutToken`.
