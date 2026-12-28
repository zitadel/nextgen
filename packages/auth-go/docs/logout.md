# Logout

## Logout by the user

`a.Routes()` serves `/auth/logout`. It ends the session in the application and then at Zitadel.

```go
redirect, err := a.Logout().Start(r, logout.ZitadelLogoutStartOptions{ReturnTo: "/", RevokeTokens: true})
```

## Logout from Zitadel

Zitadel can send a logout message to `/auth/backchannel-logout`, or to `backchannel-logout` next to your own callback path. The route exists when the sessions are stored. The library checks the signature, the audience, the time and that the message is new.
