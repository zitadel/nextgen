using System.Text.Json;

namespace Zitadel.Auth;

public enum ZitadelPrincipalKind
{
    User,
    Service,
}

/// <summary>Who a verified token or session stands for.</summary>
public sealed class ZitadelPrincipal
{
    private readonly IReadOnlyDictionary<string, IReadOnlyList<ZitadelTeamId>> _roles;

    public ZitadelPrincipal(ZitadelPrincipalKind kind, ZitadelUserId id, ZitadelTeamId? team = null, ZitadelClientId? clientId = null,
        IReadOnlyDictionary<string, IReadOnlyList<ZitadelTeamId>>? roles = null, IReadOnlyList<ZitadelScope>? scopes = null,
        string? acr = null, IReadOnlyList<string>? amr = null, DateTimeOffset? authTime = null, ZitadelUserId? actor = null,
        ZitadelClaims? claims = null, ZitadelAccessToken? token = null)
    {
        Kind = kind;
        Id = id;
        Team = team;
        ClientId = clientId;
        _roles = roles ?? new Dictionary<string, IReadOnlyList<ZitadelTeamId>>();
        Scopes = scopes ?? [];
        Acr = acr;
        Amr = amr ?? [];
        AuthTime = authTime;
        Actor = actor;
        Claims = claims ?? new ZitadelClaims(default);
        Token = token;
    }

    public ZitadelPrincipalKind Kind { get; }
    public ZitadelUserId Id { get; }
    public ZitadelTeamId? Team { get; }
    public ZitadelClientId? ClientId { get; }
    public IReadOnlyList<ZitadelScope> Scopes { get; }
    public string? Acr { get; }
    public IReadOnlyList<string> Amr { get; }
    public DateTimeOffset? AuthTime { get; }
    public ZitadelUserId? Actor { get; }
    public ZitadelClaims Claims { get; }
    public ZitadelAccessToken? Token { get; }

    /// <summary>All roles, or the roles of one team.</summary>
    public IReadOnlyList<ZitadelRole> Roles(ZitadelTeamId? team = null) =>
        [.. _roles.Where(one => team is null || one.Value.Contains(team.Value)).Select(one => one.Key)
            .Order(StringComparer.Ordinal).Select(ZitadelRole.From)];

    public bool HasRole(ZitadelRole role, ZitadelTeamId? team = null) => Roles(team).Contains(role);

    /// <summary>Whether the role is held in the given team, or in the active team.</summary>
    public bool Holds(ZitadelRole role, ZitadelTeamId? team = null) =>
        (team ?? Team) is { } active && _roles.TryGetValue(role.Value, out var teams) && teams.Contains(active);

    public ZitadelPrincipal WithTeam(ZitadelTeamId team) =>
        new(Kind, Id, team, ClientId, _roles, Scopes, Acr, Amr, AuthTime, Actor, Claims, Token);

    public bool HasScope(ZitadelScope scope) => Scopes.Contains(scope);

    public override string ToString() => $"ZitadelPrincipal {Kind} {Id}";
}

/// <summary>What a token must say: its issuer, one of the audiences and the type.</summary>
public sealed record ZitadelExpectation(ZitadelIssuer Issuer, IReadOnlyList<ZitadelAudience> Audiences, string? TokenType = null)
{
    public void Check()
    {
        if (Issuer.Value.Length == 0 || Audiences is not { Count: > 0 } || Audiences.Any(a => a.Value.Length == 0))
            throw ZitadelAuthException.Config("expectation");
    }
}

public interface IZitadelTokenVerifier
{
    Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default);
}

/// <summary>The differences between the claims and scopes of ZITADEL versions.</summary>
public interface IZitadelDialect
{
    IReadOnlyList<ZitadelScope> Scopes(ZitadelTeamId? team, ZitadelIdpId? idpHint, IReadOnlyList<ZitadelProjectId> projects);
    ZitadelPrincipal Principal(ZitadelClaims claims, ZitadelAccessToken? token = null);
}

internal static class Principals
{
    public static string? Text(ZitadelClaims claims, string name) => claims.String(name) is { Length: > 0 } value ? value : null;

    public static IReadOnlyList<string> Texts(ZitadelClaims claims, string name) => [.. claims.Strings(name).Where(v => v.Length > 0)];

    public static ZitadelPrincipal Create(ZitadelClaims claims, ZitadelAccessToken? token, string? team,
        IReadOnlyDictionary<string, IReadOnlyList<ZitadelTeamId>> roles, bool audienceShowsLogin, bool delegationShowsLogin = false)
    {
        var id = Text(claims, "sub") ?? throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        var clientId = Text(claims, "client_id");
        long? authTime = claims.Get("auth_time") is { ValueKind: JsonValueKind.Number } time && Math.Abs(time.GetDouble()) < 2e11 ? (long)time.GetDouble() : null;
        var machine = clientId is not null && (clientId == id
            || (clientId == claims.String("username") && Text(claims, "sid") is null));
        var delegated = delegationShowsLogin && Text(claims, "delegation_id") is not null;
        var person = !machine && (authTime is not null || Text(claims, "acr") is not null || Texts(claims, "amr").Count > 0
            || Text(claims, "sid") is not null || delegated || (audienceShowsLogin && clientId is not null && Texts(claims, "aud").Contains(clientId)));
        var scopes = claims.String("scope") is { } list ? list.Split(' ') : [.. Texts(claims, "scope")];
        string? actor = claims.Get("act") is { ValueKind: JsonValueKind.Object } act ? Text(new ZitadelClaims(act), "sub") : null;
        return new ZitadelPrincipal(
            person ? ZitadelPrincipalKind.User : ZitadelPrincipalKind.Service,
            ZitadelUserId.From(id),
            team is null ? null : ZitadelTeamId.From(team),
            clientId is null ? null : ZitadelClientId.From(clientId),
            roles,
            [.. scopes.Where(s => s.Length > 0 && !s.Any(char.IsWhiteSpace)).Select(ZitadelScope.From)],
            Text(claims, "acr"),
            Texts(claims, "amr"),
            authTime is { } seconds ? DateTimeOffset.FromUnixTimeSeconds(seconds) : null,
            actor is null ? null : ZitadelUserId.From(actor),
            claims,
            token);
    }
}

public sealed class ZitadelV4Dialect : IZitadelDialect
{
    public IReadOnlyList<ZitadelScope> Scopes(ZitadelTeamId? team, ZitadelIdpId? idpHint, IReadOnlyList<ZitadelProjectId> projects)
    {
        List<string> scopes = ["urn:zitadel:iam:user:resourceowner", "urn:zitadel:iam:org:projects:roles"];
        if (team is { } t) scopes.Add($"urn:zitadel:iam:org:id:{t}");
        if (idpHint is { } idp) scopes.Add($"urn:zitadel:iam:org:idp:id:{idp}");
        scopes.AddRange(projects.Select(p => $"urn:zitadel:iam:org:project:id:{p}:aud"));
        return [.. scopes.Select(ZitadelScope.From)];
    }

    public ZitadelPrincipal Principal(ZitadelClaims claims, ZitadelAccessToken? token = null)
    {
        var roles = new Dictionary<string, IReadOnlyList<ZitadelTeamId>>(StringComparer.Ordinal);
        if (claims.Get("urn:zitadel:iam:org:project:roles") is { ValueKind: JsonValueKind.Object } found)
        {
            foreach (var role in found.EnumerateObject().Where(r => r.Name.Length > 0))
            {
                roles[role.Name] = role.Value.ValueKind == JsonValueKind.Object
                    ? [.. role.Value.EnumerateObject().Where(t => t.Name.Length > 0).Select(t => ZitadelTeamId.From(t.Name))]
                    : [];
            }
        }
        return Principals.Create(claims, token, Principals.Text(claims, "urn:zitadel:iam:user:resourceowner:id"), roles, true);
    }
}

public sealed class ZitadelV5Dialect : IZitadelDialect
{
    public IReadOnlyList<ZitadelScope> Scopes(ZitadelTeamId? team, ZitadelIdpId? idpHint, IReadOnlyList<ZitadelProjectId> projects)
    {
        List<ZitadelScope> scopes = [];
        if (team is { } t) scopes.Add(ZitadelScope.From($"team:{t}"));
        if (idpHint is { } idp) scopes.Add(ZitadelScope.From($"idp:{idp}"));
        return scopes;
    }

    public ZitadelPrincipal Principal(ZitadelClaims claims, ZitadelAccessToken? token = null)
    {
        var team = Principals.Text(claims, "team_id");
        IReadOnlyList<ZitadelTeamId> teams = team is null ? [] : [ZitadelTeamId.From(team)];
        var roles = Principals.Texts(claims, "roles").Distinct().ToDictionary(role => role, _ => teams, StringComparer.Ordinal);
        return Principals.Create(claims, token, team, roles, audienceShowsLogin: true, delegationShowsLogin: true);
    }
}
