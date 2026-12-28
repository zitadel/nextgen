# Tokens

```csharp
// The application's own token, cached until it expires.
var service = auth.ServiceTokenSource();
var token = await service.TokenAsync();

// A token of the user for another API, which the login asked for.
var next = await auth.Tokens.AccessTokenForAsync(session, ZitadelResourceUrl.From("https://payroll.example.com"));
```

`auth.Tokens.Assertion` uses the JWT bearer grant, `auth.Tokens.RevokeAsync` revokes, and `ZitadelTokenClient` sends any `IZitadelGrant` and introspects. Secrets and tokens never appear in messages, logs or dumps; `Reveal()` reads one.
