using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

public sealed class ZitadelFixedClock(DateTimeOffset? start = null) : IZitadelClock
{
    private DateTimeOffset _time = start ?? new DateTimeOffset(2026, 1, 1, 0, 0, 0, TimeSpan.Zero);
    public DateTimeOffset Now() => _time;
    public void Advance(TimeSpan by) => _time += by;
}

/// <summary>Gives the same bytes again and again.</summary>
public sealed class ZitadelFixedRandom(byte[] bytes) : IZitadelRandom
{
    public void Fill(Span<byte> target)
    {
        for (var index = 0; index < target.Length; index++) target[index] = bytes[index % bytes.Length];
    }
}

/// <summary>Records every request and fails when told to.</summary>
public sealed class ZitadelScriptedTransport(HttpMessageHandler inner) : DelegatingHandler(inner)
{
    private int _failures;
    public List<HttpRequestMessage> Calls { get; } = [];
    public void FailNext(int count) => _failures = count;

    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        lock (Calls) Calls.Add(request);
        return Interlocked.Decrement(ref _failures) >= 0
            ? throw new HttpRequestException("scripted network failure")
            : base.SendAsync(request, cancellationToken);
    }
}

/// <summary>A caller for tests, described by what it has.</summary>
public sealed record ZitadelFakeUser
{
    /// <summary>The cookie secret of the fakes. Never use it outside tests.</summary>
    internal const string TestSecret = "0123456789abcdef0123456789abcdef";

    private ZitadelFakeUser(string name) => Name = name;

    public string Name { get; }
    private IReadOnlyList<ZitadelRole> Roles { get; init; } = [];
    private IReadOnlyList<ZitadelScope> Scopes { get; init; } = [];
    private ZitadelTeamId? Team { get; init; }
    private bool Service { get; init; }
    private bool Mfa { get; init; }

    public static ZitadelFakeUser Named(string name) => new(name);
    public ZitadelFakeUser WithRole(ZitadelRole role) => this with { Roles = [.. Roles, role] };
    public ZitadelFakeUser InTeam(ZitadelTeamId team) => this with { Team = team };
    public ZitadelFakeUser WithScope(ZitadelScope scope) => this with { Scopes = [.. Scopes, scope] };
    public ZitadelFakeUser WithMfa() => this with { Mfa = true };
    public ZitadelFakeUser AsService() => this with { Service = true };

    public JsonObject Claims()
    {
        var team = Team?.Value ?? "team-1";
        var claims = new JsonObject { ["sub"] = Name };
        if (Service)
        {
            claims["client_id"] = Name;
            claims["auth_time"] = null;
            claims["sid"] = null;
        }
        else
        {
            claims["auth_time"] = 1_767_225_600;
            claims["sid"] = $"session-of-{Name}";
        }
        if (Mfa) claims["amr"] = new JsonArray("mfa");
        if (Scopes.Count > 0) claims["scope"] = string.Join(' ', Scopes.Select(s => s.Value));
        claims["urn:zitadel:iam:user:resourceowner:id"] = team;
        claims["urn:zitadel:iam:org:project:roles"] =
            new JsonObject(Roles.Select(r => KeyValuePair.Create(r.Value, (JsonNode?)new JsonObject { [team] = "example.com" })));
        return claims;
    }

    /// <summary>A request with the session cookie of this user.</summary>
    public async Task<HttpRequestMessage> RequestAsync(HttpMethod method, string path, IZitadelClock? clock = null)
    {
        clock ??= new ZitadelFixedClock();
        var source = new ZitadelCookieSession(new ZitadelSealer([ZitadelSecret.From(TestSecret)]),
            new(TimeSpan.FromHours(1), TimeSpan.FromDays(1)), clock);
        using var document = JsonDocument.Parse(Claims().ToJsonString());
        var session = ZitadelFakes.User(clock) with
        {
            UserId = ZitadelUserId.From(Name),
            Team = Team ?? ZitadelTeamId.From("team-1"),
            Claims = new ZitadelClaims(document.RootElement),
        };
        var cookies = await source.SaveAsync(session).ConfigureAwait(false);
        var request = new HttpRequestMessage(method, new Uri(new Uri("https://app.example.com"), path));
        request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", cookies.Select(c => c.Split(';')[0])));
        return request;
    }
}

public static class ZitadelFakes
{
    public static ZitadelUserSession User(IZitadelClock? clock = null)
    {
        var now = clock?.Now() ?? DateTimeOffset.UtcNow;
        return new ZitadelUserSession
        {
            Id = ZitadelSessionId.From("session-1"),
            UserId = ZitadelUserId.From("user-1"),
            Tokens = new ZitadelTokenSet(ZitadelAccessToken.From("fake-access-token")) { ExpiresAt = now.AddHours(1) },
            CreatedAt = now,
            LastUsed = now,
            Clock = clock ?? SystemClock.Instance,
        };
    }

    /// <summary>A signer with a new ES256 key.</summary>
    public static IZitadelSigner Signer(string keyId = "key-1")
    {
        using var key = ECDsa.Create(ECCurve.NamedCurves.nistP256);
        return new ZitadelPemSigner(key.ExportPkcs8PrivateKeyPem(), "ES256", ZitadelKeyId.From(keyId));
    }

    public static ZitadelAccessToken OpaqueToken() => ZitadelAccessToken.From(Base64Url.Encode(RandomNumberGenerator.GetBytes(24)));
}
