# Logout

Logout is `POST /auth/logout`. It ends the session here and sends the browser to ZITADEL, which returns to `/auth/logout/callback`. A request from another site is refused. The cookies are cleared even when the metadata cannot be read.

```csharp
var redirect = await auth.Logout.StartAsync(request, new ZitadelLogoutStartOptions(ReturnTo: "/", RevokeTokens: true));
```

Back-channel logout needs a session source that can find a session by its server session or user: `ZitadelStoredSession` with an index. Then `/auth/backchannel-logout` is served. `auth.Logout.BackChannel()` is the receiver.

`ZitadelFakeIssuer` builds a logout message with `LogoutTokenAsync`.

## Hosted login

With the [hosted login](web-components.md), `POST /auth/logout` ends the session at ZITADEL and clears the cookies. It clears them also when ZITADEL does not answer.
