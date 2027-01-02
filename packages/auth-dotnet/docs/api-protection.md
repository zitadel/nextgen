# API protection

`auth.Resource` protects an API: it verifies the access token, checks audience, scopes, roles and callers, and describes itself (RFC 9728). Listed roles need all of them, in the active team of the caller.

```csharp
var api = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"),
    scopes: [ZitadelScope.From("orders:read")]);
app.MapGet("/orders", () => "ok").RequireZitadel(api.Guard());
app.MapGet(new Uri(api.Document.Url).AbsolutePath, () => Results.Content(api.Document.ToJson(), "application/json"));
```

The same resource is an authentication scheme for `[Authorize]`: `builder.Services.AddAuthentication().AddZitadel(api)`.

JWTs are verified locally and opaque tokens by introspection. `audiences` replaces the resource address as the accepted audience. ZITADEL v4 puts the project ID into `aud`, so set it to that. A resource that sets a token type refuses opaque tokens, because introspection does not name the type of a token.

On ZITADEL v4, give the API a client secret for introspection.

## Require signed requests

To accept only tokens that a stolen copy cannot use, add a checker with `proofs`. See [stolen token protection](stolen-token-protection.md).

## Check webhooks of ZITADEL Actions

```csharp
var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(Environment.GetEnvironmentVariable("ZITADEL_SIGNING_KEY")!));
var body = await verifier.VerifyAsync(request);
```

`VerifyAsync` checks the signature and the age. It refuses a second delivery of the same call with a guard in the memory of the process. With several servers, pass `replay: new ZitadelReplayGuard(auth.Cache)` with a shared cache. `replayProtection: false` turns the check off. With a `decrypter`, a body that is not encrypted is refused.

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. They are used for at most 24 hours after the last successful fetch, so an outage of more than 24 hours refuses all tokens with `server_unavailable`.
