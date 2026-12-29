using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>The signed in user of one browser.</summary>
public sealed record ZitadelUserSession
{
    internal sealed class Storage
    {
        public bool Stored;
        public int Chunks;
        public string? Origin;
    }

    private static readonly IReadOnlyDictionary<ZitadelResourceUrl, ZitadelTokenSet> NoTokens = new Dictionary<ZitadelResourceUrl, ZitadelTokenSet>();
    private static readonly IReadOnlyDictionary<ZitadelResourceUrl, ZitadelProjectId?> NoResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?>();

    public required ZitadelSessionId Id { get; init; }
    public required ZitadelUserId UserId { get; init; }
    public required ZitadelTokenSet Tokens { get; init; }
    public required DateTimeOffset CreatedAt { get; init; }
    public required DateTimeOffset LastUsed { get; init; }
    public ZitadelServerSessionId? ServerSessionId { get; init; }
    public ZitadelTeamId? Team { get; init; }
    public DateTimeOffset? AuthTime { get; init; }
    public string? Acr { get; init; }
    public IReadOnlyList<string> Amr { get; init; } = [];
    public ZitadelUserId? Actor { get; init; }
    public ZitadelClaims Claims { get; init; } = new(JsonDocument.Parse("{}").RootElement);
    public string? Identifier { get; init; }
    public string? IdentifierProperty { get; init; }
    public string? Display { get; init; }
    public IReadOnlyDictionary<ZitadelResourceUrl, ZitadelTokenSet> ResourceTokens { get; init; } = NoTokens;
    public IReadOnlyDictionary<ZitadelResourceUrl, ZitadelProjectId?> RequestedResources { get; init; } = NoResources;

    internal IZitadelClock Clock { get; init; } = SystemClock.Instance;
    internal ZitadelAuthException? Unavailable { get; init; }
    // Copies share it, so that a changed session is saved where it was read.
    internal Storage State { get; init; } = new();

    public ZitadelAccessToken AccessToken() => Usable(Tokens);

    public ZitadelAccessToken AccessTokenFor(ZitadelResourceUrl resource) => Usable(ResourceTokens.GetValueOrDefault(resource));

    private ZitadelAccessToken Usable(ZitadelTokenSet? set)
    {
        if (set is null) throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired);
        if (set.ExpiresAt is { } end && end <= Clock.Now()) throw Unavailable ?? new ZitadelAuthException(ZitadelErrorCode.TryAgain);
        return set.AccessToken;
    }

    internal ZitadelUserSession WithTokens(ZitadelTokenSet tokens) => this with { Tokens = tokens, Unavailable = null };

    public ZitadelPrincipal Principal(IZitadelDialect dialect)
    {
        var claims = JsonObject.Create(Claims.Json) ?? [];
        claims["sub"] = UserId.Value;
        claims["sid"] = ServerSessionId?.Value ?? Id.Value;
        if (!claims.ContainsKey("scope") && Tokens.Scopes.Count > 0) claims["scope"] = string.Join(' ', Tokens.Scopes);
        if (Acr is not null) claims["acr"] = Acr;
        if (Amr.Count > 0) claims["amr"] = new JsonArray([.. Amr.Select(a => (JsonNode)a)]);
        if (AuthTime is { } at) claims["auth_time"] = at.ToUnixTimeSeconds();
        if (Actor is { } actor) claims["act"] = new JsonObject { ["sub"] = actor.Value };
        using var document = JsonDocument.Parse(claims.ToJsonString());
        var principal = dialect.Principal(new ZitadelClaims(document.RootElement), Tokens.AccessToken);
        return Team is { } team ? principal.WithTeam(team) : principal;
    }

    public override string ToString() => $"ZitadelUserSession {Id} {UserId}";

    /// <summary>The form that is sealed into cookies and stores; every Zitadel library reads it.</summary>
    internal string Encode()
    {
        var wire = new JsonObject { ["id"] = Id.Value, ["user_id"] = UserId.Value };
        if (ServerSessionId is { } server) wire["server_session_id"] = server.Value;
        if (Team is { } team) wire["team"] = team.Value;
        if (AuthTime is { } at) wire["auth_time"] = at.ToUnixTimeSeconds();
        if (Acr is not null) wire["acr"] = Acr;
        if (Amr.Count > 0) wire["amr"] = new JsonArray([.. Amr.Select(a => (JsonNode)a)]);
        if (Actor is { } actor) wire["actor"] = actor.Value;
        if (Claims.Json.ValueKind == JsonValueKind.Object) wire["claims"] = JsonObject.Create(Claims.Json);
        wire["tokens"] = Tokens.ToWire();
        var resources = new JsonObject();
        foreach (var name in RequestedResources.Keys.Union(ResourceTokens.Keys))
        {
            var entry = ResourceTokens.GetValueOrDefault(name)?.ToWire() ?? [];
            if (RequestedResources.GetValueOrDefault(name) is { } project) entry["project"] = project.Value;
            resources[name.Value] = entry;
        }
        if (resources.Count > 0) wire["resources"] = resources;
        wire["created_at"] = CreatedAt.ToUnixTimeSeconds();
        wire["last_used"] = LastUsed.ToUnixTimeSeconds();
        return wire.ToJsonString();
    }

    internal static ZitadelUserSession? Decode(string text, IZitadelClock clock)
    {
        try
        {
            using var document = JsonDocument.Parse(text);
            var wire = new ZitadelClaims(document.RootElement);
            var tokens = new Dictionary<ZitadelResourceUrl, ZitadelTokenSet>();
            var requested = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?>();
            if (wire.Get("resources") is { ValueKind: JsonValueKind.Object } resources)
            {
                foreach (var entry in resources.EnumerateObject())
                {
                    var name = ZitadelResourceUrl.From(entry.Name);
                    var set = new ZitadelClaims(entry.Value);
                    if (set.Get("access_token") is not null) tokens[name] = ZitadelTokenSet.FromWire(entry.Value);
                    requested[name] = set.String("project") is { Length: > 0 } project ? ZitadelProjectId.From(project) : null;
                }
            }
            return new ZitadelUserSession
            {
                Id = ZitadelSessionId.From(wire.String("id")!),
                UserId = ZitadelUserId.From(wire.String("user_id")!),
                ServerSessionId = wire.String("server_session_id") is { Length: > 0 } s ? ZitadelServerSessionId.From(s) : null,
                Team = wire.String("team") is { Length: > 0 } t ? ZitadelTeamId.From(t) : null,
                AuthTime = wire.Time("auth_time") is { } at and not 0 ? DateTimeOffset.FromUnixTimeSeconds(at) : null,
                Acr = wire.String("acr"),
                Amr = wire.Strings("amr"),
                Actor = wire.String("actor") is { Length: > 0 } a ? ZitadelUserId.From(a) : null,
                Claims = new ZitadelClaims(wire.Get("claims") ?? JsonDocument.Parse("{}").RootElement),
                Tokens = ZitadelTokenSet.FromWire(wire.Get("tokens")!.Value),
                ResourceTokens = tokens,
                RequestedResources = requested,
                CreatedAt = DateTimeOffset.FromUnixTimeSeconds(wire.Time("created_at")!.Value),
                LastUsed = DateTimeOffset.FromUnixTimeSeconds(wire.Time("last_used")!.Value),
                Clock = clock,
            };
        }
        catch (Exception error) when (error is JsonException or ZitadelAuthException or InvalidOperationException
            or ArgumentException or NullReferenceException)
        {
            return null;
        }
    }
}

/// <summary>Where sessions are kept. Requests and Set-Cookie values are the only contact with HTTP.</summary>
public interface IZitadelUserSessionSource
{
    Task<ZitadelUserSession?> LoadAsync(HttpRequestMessage request, CancellationToken cancellationToken = default);
    Task<IReadOnlyList<string>> SaveAsync(ZitadelUserSession session, CancellationToken cancellationToken = default);
    Task<IReadOnlyList<string>> EndAsync(ZitadelUserSession session, CancellationToken cancellationToken = default);
}

public sealed record ZitadelOpenedSession(ZitadelUserSession? Session, IReadOnlyList<string> Cookies)
{
    internal static readonly ZitadelOpenedSession None = new(null, []);
}

/// <summary>Opens sessions, renews their tokens and saves them.</summary>
public sealed class ZitadelSessions
{
    private readonly IZitadelUserSessionSource _source;
    private readonly ZitadelTokenRenewer? _renewer;
    private readonly IZitadelClock _clock;
    private readonly Func<ZitadelTeamId?, string?, Uri?> _loginUrl;
    private readonly IZitadelLocker _locker;
    private readonly TimeSpan _lease;

    public ZitadelSessions(IZitadelUserSessionSource source, ZitadelTokenRenewer? renewer = null, IZitadelClock? clock = null,
        Func<ZitadelTeamId?, string?, Uri?>? loginUrl = null, IZitadelLocker? locker = null, TimeSpan? timeout = null)
    {
        _source = source;
        _renewer = renewer;
        _clock = clock ?? SystemClock.Instance;
        _loginUrl = loginUrl ?? ((_, _) => null);
        _locker = locker ?? new ZitadelMemoryLocker();
        _lease = TimeSpan.FromSeconds(Math.Ceiling((timeout ?? TimeSpan.FromSeconds(10)).TotalSeconds) * 3);
    }

    public ZitadelHostedSession? Hosted => _source as ZitadelHostedSession;

    public async Task<ZitadelOpenedSession> OpenAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        if (_source is ZitadelHostedSession hosted) return await hosted.ProbeAsync(request, cancellationToken).ConfigureAwait(false);
        var session = await _source.LoadAsync(request, cancellationToken).ConfigureAwait(false);
        if (session is null)
            return new(null, _source is IZitadelEndedSessionSource ended ? await ended.EndedAsync(request, cancellationToken).ConfigureAwait(false) : []);
        if (session.Tokens.RefreshToken is null && session.Tokens.ExpiresAt <= _clock.Now())
            return ZitadelOpenedSession.None;
        if (_source is ZitadelStoredSession stored && Renewable(session))
        {
            cancellationToken.ThrowIfCancellationRequested();
            return await _locker.WithLockAsync($"zitadel:session:{session.Id}", async lease =>
            {
                var current = await stored.ReadAsync(session.Id, lease).ConfigureAwait(false);
                if (current is null) return ZitadelOpenedSession.None;
                var (renewed, refused) = await RenewAsync(current, lease).ConfigureAwait(false);
                lease.ThrowIfCancellationRequested();
                // Another server can have renewed the session, so an old one is not written.
                return refused ? new(renewed, []) : await TouchAsync(current, renewed, lease).ConfigureAwait(false);
            }, _lease, _lease, cancellationToken).ConfigureAwait(false);
        }
        var (next, late) = await RenewAsync(session, cancellationToken).ConfigureAwait(false);
        if (late) return new(next, []);
        return await TouchAsync(session, next, cancellationToken).ConfigureAwait(false);
    }

    public Task<ZitadelUserSession?> LoadAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) =>
        _source.LoadAsync(request, cancellationToken);

    public Task<IReadOnlyList<string>> SaveAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
        _source.SaveAsync(session, cancellationToken);

    public Task<IReadOnlyList<string>> EndAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
        _source.EndAsync(session, cancellationToken);

    /// <summary>Another team needs a new login: this throws login_required with the address for it.</summary>
    public Task<ZitadelUserSession> SwitchTeamAsync(ZitadelUserSession session, ZitadelTeamId team, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        return session.Team == team ? Task.FromResult(session)
            : throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired, loginUrl: _loginUrl(team, session.State.Origin));
    }

    private async Task<ZitadelOpenedSession> TouchAsync(ZitadelUserSession session, ZitadelUserSession next, CancellationToken cancellationToken)
    {
        var stale = _clock.Now() - next.LastUsed >= TimeSpan.FromSeconds(60);
        if (ReferenceEquals(next, session) && !stale) return new(session, []);
        var used = next with { LastUsed = _clock.Now() };
        return new(used, await _source.SaveAsync(used, cancellationToken).ConfigureAwait(false));
    }

    private bool Renewable(ZitadelUserSession session) =>
        session.Tokens.RefreshToken is not null && session.Tokens.ExpiresAt is { } end && end - _clock.Now() <= TimeSpan.FromSeconds(30);

    private async Task<(ZitadelUserSession Next, bool Refused)> RenewAsync(ZitadelUserSession session, CancellationToken cancellationToken)
    {
        var now = _clock.Now();
        if (_renewer is null || session.Tokens.ExpiresAt is not { } expiresAt || expiresAt - now > TimeSpan.FromSeconds(30)) return (session, false);
        if (session.Tokens.RefreshToken is null)
            return (expiresAt > now ? session
                : session with { Unavailable = new(ZitadelErrorCode.LoginRequired, loginUrl: _loginUrl(session.Team, null)) }, false);
        try
        {
            return (session.WithTokens(await _renewer.RenewAsync(session.Tokens, cancellationToken: cancellationToken).ConfigureAwait(false)), false);
        }
        catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.ServerUnavailable)
        {
            return (session with { Unavailable = error }, false);
        }
        catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.RenewalRefused)
        {
            if (_source is ZitadelStoredSession stored)
            {
                var other = await stored.ReadAsync(session.Id, cancellationToken).ConfigureAwait(false);
                if (other is not null && !Equals(other.Tokens.RefreshToken, session.Tokens.RefreshToken)) return (other, false);
                await _source.EndAsync(session, cancellationToken).ConfigureAwait(false);
                throw;
            }
            var late = _clock.Now() - expiresAt >= TimeSpan.FromSeconds(60);
            return (session with
            {
                Unavailable = late
                    ? new(ZitadelErrorCode.LoginRequired, loginUrl: _loginUrl(session.Team, null))
                    : new(ZitadelErrorCode.TryAgain),
            }, true);
        }
    }
}
