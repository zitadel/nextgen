# Sessions

By default a session is a sealed cookie, `__Host-zitadel-session`, in at most 9 chunks of 4000 bytes. The sealed form is the same in every library, so applications in other languages that share the secret can read it. To rotate the secret, put the new one first in `ZITADEL_SECRET`.

A larger session fails with `session_too_large`: use `ZitadelStoredSession`, which keeps the record in your store and only an identifier in the cookie.

A session renews with its refresh token; one without a refresh token ends with its access token.

```csharp
var session = context.GetZitadelSession();
var token = session?.AccessToken();
```

`auth.Sessions.SwitchTeamAsync(session, team)` switches the team.

## Keep sessions on the server

Use a stored session when the cookie must stay small, or when logout must end the session at once.

```csharp
var config = ZitadelAuthConfig.FromEnv();
var auth = new ZitadelAuth(config, new()
{
    SessionSource = new ZitadelStoredSession(new ZitadelSealer(config.Secrets!), config.Lifetime!, new ZitadelMemoryStore()),
});
```

`ZitadelMemoryStore` holds the sessions of one process; it keeps at most 100 records per user and 100000 in total, removes expired records on create, and refuses creates over the total limit. For more processes, write an `IZitadelUserSessionStore` and test it with `ZitadelContracts.SessionStore`.

## Use the session of the web components

`ZitadelHostedSession` asks ZITADEL who the user is. See [web components](web-components.md).

## Renewal

The library renews the access token before it expires. It renews once for parallel requests of one session. `auth.Middleware()` loads and renews a session around your own handler.
