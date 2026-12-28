using System.Text.Json.Nodes;

namespace Zitadel.Auth.Mcp;

/// <summary>The proof of possession that a policy demands.</summary>
public enum ZitadelProof
{
    DPoP,
}

public sealed record ZitadelLoginRule(bool Mfa = false, int? MaxAgeSeconds = null, IReadOnlyList<string>? Acr = null);

public sealed record ZitadelTeamRule(bool Required = false, string? Argument = null);

/// <summary>Who may see and call one tool, prompt or resource.</summary>
public sealed record ZitadelPolicy
{
    public const string AccessKey = "com.zitadel/access";
    public const string CoazKey = "net.openid.authzen/coaz-mcp";

    public bool Public { get; init; }
    public IReadOnlyList<string>? Scopes { get; init; }
    public IReadOnlyList<string>? Roles { get; init; }
    public IReadOnlyList<ZitadelPrincipalKind>? Callers { get; init; }
    public ZitadelTeamRule? Team { get; init; }
    public ZitadelLoginRule? Login { get; init; }
    public ZitadelProof? Proof { get; init; }
    public bool? VisibleToEveryone { get; init; }
    public IReadOnlyList<ZitadelCoazEvaluation>? Coaz { get; init; }

    private static ZitadelAuthException Invalid() => ZitadelAuthException.Config("access");

    /// <summary>Reads the access rule of a meta entry. An unknown or misspelled field is refused.</summary>
    public static ZitadelPolicy Parse(JsonNode? value)
    {
        static bool Bool(JsonNode? node) => node is JsonValue v && v.TryGetValue(out bool b) ? b : throw Invalid();
        static string Name(JsonNode? node) => node is JsonValue v && v.TryGetValue(out string? s) && s.Length > 0 ? s : throw Invalid();
        static IReadOnlyList<string> Names(JsonNode? node) => node is JsonArray a ? [.. a.Select(Name)] : throw Invalid();
        static JsonObject Object(JsonNode? node) => node as JsonObject ?? throw Invalid();

        var policy = new ZitadelPolicy();
        var members = Object(value);
        foreach (var (key, item) in members)
        {
            switch (key)
            {
                case "public": policy = policy with { Public = Bool(item) }; break;
                case "scopes": policy = policy with { Scopes = Names(item) }; break;
                case "roles": policy = policy with { Roles = Names(item) }; break;
                case "callers":
                    var kinds = Names(item).Select(k => k switch
                    {
                        "user" => ZitadelPrincipalKind.User,
                        "service" => ZitadelPrincipalKind.Service,
                        _ => throw Invalid(),
                    }).ToList();
                    policy = policy with { Callers = kinds.Count > 0 ? kinds : throw Invalid() };
                    break;
                case "team":
                    var team = new ZitadelTeamRule();
                    foreach (var (name, field) in Object(item))
                        team = name switch
                        {
                            "required" => team with { Required = Bool(field) },
                            "argument" => team with { Argument = Name(field) },
                            _ => throw Invalid(),
                        };
                    policy = policy with { Team = team };
                    break;
                case "login":
                    var login = new ZitadelLoginRule();
                    foreach (var (name, field) in Object(item))
                        login = name switch
                        {
                            "mfa" => login with { Mfa = Bool(field) },
                            "maxAgeSeconds" => login with
                            {
                                MaxAgeSeconds = field is JsonValue n && n.TryGetValue(out double d) && d > 0 && d == Math.Floor(d) && d <= int.MaxValue
                                    ? (int)d : throw Invalid(),
                            },
                            "acr" => login with { Acr = Names(field) },
                            _ => throw Invalid(),
                        };
                    policy = policy with { Login = login };
                    break;
                case "visibleToEveryone": policy = policy with { VisibleToEveryone = Bool(item) }; break;
                case "proof": policy = policy with { Proof = Name(item) == "dpop" ? ZitadelProof.DPoP : throw Invalid() }; break;
                default: throw Invalid();
            }
        }
        if (policy.Public && members.Count != 1) throw Invalid();
        return policy;
    }

    private JsonObject AccessJson()
    {
        static JsonArray Array(IEnumerable<string> values) => new([.. values.Select(v => (JsonNode)v)]);
        var access = new JsonObject();
        if (Public) access["public"] = true;
        if (Scopes is not null) access["scopes"] = Array(Scopes);
        if (Roles is not null) access["roles"] = Array(Roles);
        if (Callers is not null) access["callers"] = Array(Callers.Select(c => c.ToString().ToLowerInvariant()));
        if (Team is { } t)
        {
            var team = new JsonObject();
            if (t.Required) team["required"] = true;
            if (t.Argument is not null) team["argument"] = t.Argument;
            access["team"] = team;
        }
        if (Login is { } l)
        {
            var login = new JsonObject();
            if (l.Mfa) login["mfa"] = true;
            if (l.MaxAgeSeconds is { } age) login["maxAgeSeconds"] = age;
            if (l.Acr is not null) login["acr"] = Array(l.Acr);
            access["login"] = login;
        }
        if (Proof == ZitadelProof.DPoP) access["proof"] = "dpop";
        if (VisibleToEveryone is { } visible) access["visibleToEveryone"] = visible;
        return access;
    }

    /// <summary>The _meta entries of a tool, prompt or resource.</summary>
    public static JsonObject Create(ZitadelPolicy policy)
    {
        var meta = new JsonObject();
        var access = policy.AccessJson();
        if (access.Count > 0)
        {
            Parse(access);
            meta[AccessKey] = access;
        }
        var questions = policy.Coaz ?? [];
        foreach (var question in questions)
        {
            if (question.Action is null || question.Resource is null) throw ZitadelAuthException.Config("coaz");
            ZitadelCoaz.Check(question.ToJson());
        }
        JsonObject Caller() => new() { ["type"] = "identity", ["id"] = "$token.sub" };
        if (questions.Count == 1)
        {
            var one = questions[0].ToJson();
            one["subject"] = Caller();
            meta[CoazKey] = new JsonObject { ["evaluation"] = one };
        }
        else if (questions.Count > 1)
        {
            meta[CoazKey] = new JsonObject
            {
                ["subject"] = Caller(),
                ["evaluations"] = new JsonArray([.. questions.Select(q =>
                {
                    var one = q.ToJson();
                    one.Remove("subject");
                    return (JsonNode)one;
                })]),
            };
        }
        return meta;
    }

    public static JsonObject RequireRoles(params IReadOnlyList<string> names) => Create(new() { Roles = names });
    public static JsonObject RequireScopes(params IReadOnlyList<string> names) => Create(new() { Scopes = names });
    public static string Arg(string name) => $"$params.arguments.{name}";
    public static JsonObject Authorize(string action, string resourceType, string id) =>
        Create(new() { Coaz = [new(action, new(resourceType, id))] });
}
