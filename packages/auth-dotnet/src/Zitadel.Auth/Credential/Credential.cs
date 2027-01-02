using System.Text;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>One call of a token, introspection or revocation endpoint, before the client is authenticated.</summary>
public sealed record ZitadelTokenRequest(string Url, IReadOnlyDictionary<string, string> Headers,
    IReadOnlyDictionary<string, string> Body, string? Issuer = null, ZitadelClientId? ClientId = null)
{
    internal ZitadelTokenRequest With(params (string, string)[] values)
    {
        var body = new Dictionary<string, string>(Body, StringComparer.Ordinal);
        foreach (var (name, value) in values) body[name] = value;
        return this with { Body = body };
    }

    public override string ToString() => $"ZitadelTokenRequest {Url}";
}

public interface IZitadelCredential
{
    ValueTask<ZitadelTokenRequest> AuthenticateAsync(ZitadelTokenRequest request, CancellationToken cancellationToken = default);
}

/// <summary>The credential of an API without a client ID. Any call that must name the client is refused.</summary>
internal sealed class ZitadelNoClientCredential : IZitadelCredential
{
    public ValueTask<ZitadelTokenRequest> AuthenticateAsync(ZitadelTokenRequest request, CancellationToken cancellationToken = default) =>
        throw ZitadelAuthException.Config("clientId");
}

public sealed class ZitadelPublicCredential(ZitadelClientId clientId) : IZitadelCredential
{
    public ValueTask<ZitadelTokenRequest> AuthenticateAsync(ZitadelTokenRequest request, CancellationToken cancellationToken = default) =>
        new(request.With(("client_id", clientId.Value)));
}

public sealed class ZitadelSecretCredential(ZitadelClientId clientId, ZitadelSecret secret, bool inBody = false) : IZitadelCredential
{
    public ValueTask<ZitadelTokenRequest> AuthenticateAsync(ZitadelTokenRequest request, CancellationToken cancellationToken = default)
    {
        if (inBody) return new(request.With(("client_id", clientId.Value), ("client_secret", secret.Reveal())));
        static string Form(string text) => System.Net.WebUtility.UrlEncode(text);
        var basic = Convert.ToBase64String(Encoding.UTF8.GetBytes($"{Form(clientId.Value)}:{Form(secret.Reveal())}"));
        var headers = new Dictionary<string, string>(request.Headers, StringComparer.OrdinalIgnoreCase) { ["authorization"] = $"Basic {basic}" };
        return new(request with { Headers = headers });
    }
}

/// <summary>Authenticates the client with a signed assertion (private_key_jwt).</summary>
public sealed class ZitadelSignedCredential(IZitadelSigner signer, ZitadelClientId? clientId = null,
    IZitadelClock? clock = null, string? audience = null) : IZitadelCredential
{
    public async ValueTask<ZitadelTokenRequest> AuthenticateAsync(ZitadelTokenRequest request, CancellationToken cancellationToken = default)
    {
        var now = (clock ?? SystemClock.Instance).Now().ToUnixTimeSeconds();
        var id = clientId?.Value ?? request.ClientId?.Value;
        if (string.IsNullOrEmpty(id)) throw ZitadelAuthException.Config("clientId");
        var claims = new JsonObject
        {
            ["iss"] = id,
            ["sub"] = id,
            ["aud"] = audience ?? request.Issuer ?? new Uri(request.Url).GetLeftPart(UriPartial.Authority),
            ["iat"] = now,
            ["exp"] = now + 60,
            ["jti"] = Guid.NewGuid().ToString(),
        };
        var assertion = await new ZitadelJwt().SignAsync(claims, signer,
            new JsonObject { ["typ"] = "client-authentication+jwt" }, cancellationToken).ConfigureAwait(false);
        return request.With(("client_id", id),
            ("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"),
            ("client_assertion", assertion));
    }
}
