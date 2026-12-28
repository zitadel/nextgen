using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

public sealed record ZitadelFakeRequest(Uri Url, IReadOnlyDictionary<string, string> Headers, string Body)
{
    public string? Form(string name) => Query.Parse(Body).Get(name);
}

/// <summary>An issuer in memory: give it to the options as the HTTP handler.</summary>
public class ZitadelFakeIssuer : HttpMessageHandler
{
    private readonly IZitadelSigner _signer = ZitadelFakes.Signer();
    private readonly Dictionary<string, string> _codes = [];
    private int _count;

    public string Issuer { get; } = "https://issuer.example.com";
    public string ClientId { get; } = "client-1";
    public ZitadelFixedClock Clock { get; } = new();
    public List<ZitadelFakeRequest> Requests { get; } = [];
    public JsonObject Claims { get; set; } = new() { ["sub"] = "user-1", ["auth_time"] = 1_767_225_600, ["sid"] = "server-session-1" };
    public string? Nonce { get; set; }
    public Dictionary<string, Func<HttpResponseMessage>> Answers { get; } = [];
    public List<string> Revoked { get; } = [];

    public ZitadelAuthConfig Config() => new()
    {
        Issuer = Issuer,
        ClientId = ClientId,
        RedirectUrl = "https://app.example.com/auth/callback",
        Secrets = [ZitadelSecret.From(ZitadelFakeUser.TestSecret)],
        Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1)),
    };

    public ZitadelAuthOptions Options() => new() { Http = this, Clock = Clock };

    public ZitadelPublicKey PublicKey() => _signer.PublicKey();

    public void LogIn(ZitadelFakeUser user) => Claims = user.Claims();

    /// <summary>A signed token: the standard claims, those of <see cref="Claims"/>, then the given ones.</summary>
    public Task<string> TokenAsync(JsonObject? claims = null, string type = "at+jwt")
    {
        var now = Clock.Now().ToUnixTimeSeconds();
        var all = new JsonObject { ["iss"] = Issuer, ["aud"] = new JsonArray(ClientId), ["iat"] = now, ["exp"] = now + 300 };
        foreach (var source in new[] { Claims, claims ?? [] })
            foreach (var (name, value) in source)
            {
                if (value is null) all.Remove(name);
                else all[name] = value.DeepClone();
            }
        return new ZitadelJwt(clock: Clock).SignAsync(all, _signer, new JsonObject { ["typ"] = type });
    }

    public Task<string> ServiceTokenAsync(string clientId, string audience) => TokenAsync(new JsonObject
    {
        ["sub"] = clientId,
        ["client_id"] = clientId,
        ["aud"] = new JsonArray(audience),
        ["jti"] = Guid.NewGuid().ToString(),
        ["auth_time"] = null,
        ["sid"] = null,
    });

    public Task<string> LogoutTokenAsync(string? userId = null, string? sessionId = null) => TokenAsync(new JsonObject
    {
        ["sub"] = userId,
        ["sid"] = sessionId,
        ["jti"] = Guid.NewGuid().ToString(),
        ["auth_time"] = null,
        ["events"] = new JsonObject { ["http://schemas.openid.net/event/backchannel-logout"] = new JsonObject() },
    }, "logout+jwt");

    private static HttpResponseMessage Json(JsonNode body, HttpStatusCode status = HttpStatusCode.OK) =>
        new(status) { Content = new StringContent(body.ToJsonString(), Encoding.UTF8, "application/json") };

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        var body = request.Content is null ? "" : await request.Content.ReadAsStringAsync(cancellationToken).ConfigureAwait(false);
        var headers = request.Headers.NonValidated.ToDictionary(h => h.Key, h => string.Join(", ", h.Value), StringComparer.OrdinalIgnoreCase);
        Requests.Add(new(url, headers, body));
        if (Answers.TryGetValue(url.AbsolutePath, out var answer)) return answer();
        var form = Query.Parse(body);
        switch (url.AbsolutePath)
        {
            case "/.well-known/openid-configuration":
                return Json(new JsonObject
                {
                    ["issuer"] = Issuer,
                    ["authorization_endpoint"] = $"{Issuer}/authorize",
                    ["token_endpoint"] = $"{Issuer}/token",
                    ["jwks_uri"] = $"{Issuer}/keys",
                    ["introspection_endpoint"] = $"{Issuer}/introspect",
                    ["revocation_endpoint"] = $"{Issuer}/revoke",
                    ["end_session_endpoint"] = $"{Issuer}/logout",
                    ["code_challenge_methods_supported"] = new JsonArray("S256"),
                });
            case "/authorize":
                {
                    var query = Query.Parse(url.Query);
                    var target = query.Get("redirect_uri") ?? "";
                    if (!ZitadelServerMetadata.IsSecureUrl(target) || new Uri(target).UserInfo.Length > 0 || target.Contains('#'))
                        return Json(new JsonObject { ["error"] = "invalid_request" }, HttpStatusCode.BadRequest);
                    var code = Guid.NewGuid().ToString();
                    _codes[code] = query.Get("nonce") ?? "";
                    var found = new HttpResponseMessage(HttpStatusCode.Found);
                    found.Headers.TryAddWithoutValidation("location",
                        Query.Append(target, [new("code", code), new("state", query.Get("state") ?? "")]));
                    return found;
                }
            case "/keys":
                {
                    var key = PublicKey();
                    var jwk = key.Jwk.DeepClone().AsObject();
                    jwk["kid"] = key.KeyId?.Value;
                    jwk["alg"] = key.Algorithm;
                    return Json(new JsonObject { ["keys"] = new JsonArray(jwk) });
                }
            case "/token":
                {
                    var grant = form.Get("grant_type") ?? "";
                    var service = grant == "client_credentials" || grant.EndsWith(":jwt-bearer", StringComparison.Ordinal);
                    var code = form.Get("code") ?? "";
                    var nonce = _codes.GetValueOrDefault(code) ?? Nonce;
                    _codes.Remove(code);
                    _count++;
                    var resources = form.Where(p => p.Key == "resource").Select(p => (JsonNode)p.Value).ToArray();
                    var access = new JsonObject { ["jti"] = $"{_count}" };
                    if (resources.Length > 0) access["aud"] = new JsonArray(resources);
                    return Json(new JsonObject
                    {
                        ["access_token"] = service
                            ? await ServiceTokenAsync(ClientId, form.Get("resource") ?? ClientId).ConfigureAwait(false)
                            : await TokenAsync(access).ConfigureAwait(false),
                        ["id_token"] = await TokenAsync(new JsonObject { ["aud"] = ClientId, ["nonce"] = nonce }, "JWT").ConfigureAwait(false),
                        ["refresh_token"] = $"refresh-{_count}",
                        ["token_type"] = "Bearer",
                        ["expires_in"] = 300,
                    });
                }
            case "/introspect":
                try
                {
                    var claims = await new ZitadelJwt(clock: Clock).VerifyAsync(form.Get("token") ?? "",
                        _ => new([PublicKey()]), new ZitadelJwtExpectation()).ConfigureAwait(false);
                    var found = JsonObject.Create(claims.Json)!;
                    found["active"] = true;
                    return Json(found);
                }
                catch (ZitadelAuthException)
                {
                    return Json(new JsonObject { ["active"] = false });
                }
            case "/revoke":
                Revoked.Add(form.Get("token") ?? "");
                return new HttpResponseMessage(HttpStatusCode.OK);
            default:
                return new HttpResponseMessage(HttpStatusCode.NotFound);
        }
    }
}
