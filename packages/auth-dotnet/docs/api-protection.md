# API protection

`auth.Resource` protects an API: it verifies the access token, checks audience, scopes, roles and callers, and describes itself (RFC 9728).

```csharp
var api = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"),
    scopes: [ZitadelScope.From("orders:read")]);
app.MapGet("/orders", () => "ok").RequireZitadel(api.Guard());
app.MapGet(new Uri(api.Document.Url).AbsolutePath, () => Results.Content(api.Document.ToJson(), "application/json"));
```

The same resource is an authentication scheme for `[Authorize]`: `builder.Services.AddAuthentication().AddZitadel(api)`.

JWTs are verified locally and opaque tokens by introspection. `audiences` adds to the resource address. ZITADEL v4 puts the project ID into `aud`, so add it there.
