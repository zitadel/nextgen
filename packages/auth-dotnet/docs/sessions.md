# Sessions

By default a session is a sealed cookie, `__Host-zitadel-session`, in at most 9 chunks of 4000 bytes. The sealed form is the same in every library, so applications in other languages that share the secret can read it. To rotate the secret, put the new one first in `ZITADEL_SECRET`.

A larger session fails with `session_too_large`: use `ZitadelStoredSession`, which keeps the record in your store and only an identifier in the cookie.

A session renews with its refresh token; one without a refresh token ends with its access token.

```csharp
var session = context.GetZitadelSession();
var token = session?.AccessToken();
```

`auth.Sessions.SwitchTeamAsync(session, team)` switches the team.
