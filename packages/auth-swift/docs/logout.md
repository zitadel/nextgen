# Logout

Logout is `POST /auth/logout`, so use a form. It ends the session, can revoke the tokens and goes to the server to end its session. `returnTo` must stay on your site. Cookies are cleared even when the metadata of the server cannot be read. Back-channel logout needs a stored session with a `ZitadelSessionIndex`; `auth.logout.backChannel()` receives it, and `routes()` serves it too.
