# Tokens

```csharp
// The application's own token, cached until it expires.
var service = auth.ServiceTokenSource();
var token = await service.TokenAsync();

// A token of the user for another API, which the login asked for.
var next = await auth.Tokens.AccessTokenForAsync(session, ZitadelResourceUrl.From("https://payroll.example.com"));
```

`auth.Tokens.Assertion` uses the JWT bearer grant, and `ZitadelTokenClient` sends any `IZitadelGrant` and introspects. Secrets and tokens never appear in messages, logs or dumps; `Reveal()` reads one.

## A token for a job

`ZitadelAuthorizedClient` is an `HttpClient` handler that adds the token of a source. The token goes only to the listed origins.

```csharp
var source = auth.Tokens.Service(resource: ZitadelResourceUrl.From("https://orders.example.com"));
var api = new HttpClient(new ZitadelAuthorizedClient(source, ["https://orders.example.com"]));
await api.GetAsync("https://orders.example.com/orders");
```

## A service account with a key file

```csharp
var signer = new ZitadelKeyFileSigner(File.ReadAllText("key.json"));
var source = auth.Tokens.Assertion(signer.Subject, signer, scopes: [ZitadelScope.From("openid")]);
var token = await source.TokenAsync();
```

## A token for one more API

A login asks for `openid` and `offline_access`, which gives a refresh token. If you set `Scopes` in the configuration, your list replaces `offline_access`, so name it there to keep the refresh token.

`auth.Tokens.AccessTokenForAsync(session, resource)` returns a session that also holds a token for the resource (RFC 8707). Save that session. ZITADEL v4 ignores the resource. The resource must be one of `Resources` of the login, or the call fails with `config_invalid`. On v4, name its project in `Projects`. A `ZitadelResourceTokenException` means that the token was refused but the server rotated the refresh token: save its `Session`.

## Revoke a token

`auth.Tokens.RevokeAsync` revokes the token and removes it from its sources and the cache.
