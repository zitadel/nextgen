# Logout

## Logout by the user

The routes serve `/auth/logout`. It ends the session in the application and then at ZITADEL. `auth.logout` does the same from your own code.

## Logout from ZITADEL

ZITADEL can send a logout message to `/auth/backchannel-logout`. The route exists when the sessions are stored. The library checks the signature, the audience, the time and that the message is new.
