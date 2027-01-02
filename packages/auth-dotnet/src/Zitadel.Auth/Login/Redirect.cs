using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

public static class ZitadelPrompt
{
    public const string None = "none";
    public const string Login = "login";
    public const string Consent = "consent";
    public const string SelectAccount = "select_account";
    public const string Create = "create";
}

public sealed record ZitadelLoginStartOptions
{
    public string? ReturnTo { get; init; }
    public IReadOnlyList<ZitadelScope>? Scopes { get; init; }
    public ZitadelTeamId? Team { get; init; }
    public string? LoginHint { get; init; }
    public ZitadelIdpId? IdpHint { get; init; }
    public IReadOnlyList<string>? UiLocales { get; init; }
    public string? Prompt { get; init; }
    public ZitadelAssurance? Assurance { get; init; }
    public IReadOnlyList<ZitadelResourceUrl>? Resources { get; init; }
    public IReadOnlyDictionary<ZitadelResourceUrl, ZitadelProjectId>? Projects { get; init; }
}

public sealed record ZitadelRedirect(Uri Location, IReadOnlyList<string> Cookies);

public sealed record ZitadelLoginResult(ZitadelUserSession Session, IReadOnlyList<string> Cookies, string ReturnTo);

/// <summary>The return address of a login: always a path of this application.</summary>
public static partial class ZitadelReturnTo
{
    [GeneratedRegex(@"[\x00-\x1f\x7f\\]")]
    private static partial Regex Control();

    public static string Resolve(string? value, string redirectUrl, string fallback)
    {
        if (string.IsNullOrEmpty(value) || value != value.Trim() || Control().IsMatch(value)) return fallback;
        var origin = new Uri(redirectUrl);
        var absolute = value.StartsWith("http://", StringComparison.OrdinalIgnoreCase) || value.StartsWith("https://", StringComparison.OrdinalIgnoreCase);
        if (!value.StartsWith('/') && !absolute) return fallback;
        if (!Uri.TryCreate(origin, value, out var url) || url.Scheme != origin.Scheme || url.Authority != origin.Authority || url.UserInfo.Length > 0)
            return fallback;
        var path = Uri.UnescapeDataString(url.AbsolutePath);
        return path.StartsWith("//", StringComparison.Ordinal) || path.StartsWith("/\\", StringComparison.Ordinal)
            ? fallback : $"{url.AbsolutePath}{url.Query}{url.Fragment}";
    }
}

internal sealed record LoginAttempt
{
    public required string State { get; init; }
    public required string Nonce { get; init; }
    public required string Verifier { get; init; }
    public required string ReturnTo { get; init; }
    public required long CreatedAt { get; init; }
    public string? Team { get; init; }
    public ZitadelAssurance? Assurance { get; init; }
    public IReadOnlyList<string>? Resources { get; init; }
    public IReadOnlyList<string> Scopes { get; init; } = [];
    public IReadOnlyDictionary<string, string>? Projects { get; init; }

    public override string ToString() => "LoginAttempt";

    public JsonObject ToWire()
    {
        static JsonArray Array(IEnumerable<string> values) => new([.. values.Select(v => (JsonNode)v)]);
        var wire = new JsonObject
        {
            ["state"] = State,
            ["nonce"] = Nonce,
            ["verifier"] = Verifier,
            ["return_to"] = ReturnTo,
            ["created_at"] = CreatedAt,
            ["scopes"] = Array(Scopes),
        };
        if (Team is not null) wire["team"] = Team;
        if (Assurance is { } a)
        {
            var assurance = new JsonObject();
            if (a.Mfa) assurance["mfa"] = true;
            if (a.MaxAgeSeconds is { } age) assurance["maxAgeSeconds"] = age;
            if (a.Acr is { Count: > 0 } acr) assurance["acrValues"] = Array(acr);
            wire["assurance"] = assurance;
        }
        if (Resources is not null) wire["resources"] = Array(Resources);
        if (Projects is not null) wire["projects"] = new JsonObject(Projects.Select(p => KeyValuePair.Create(p.Key, (JsonNode?)p.Value)));
        return wire;
    }

    public static LoginAttempt FromWire(JsonElement value)
    {
        var wire = new ZitadelClaims(value);
        ZitadelAssurance? assurance = null;
        if (wire.Get("assurance") is { ValueKind: JsonValueKind.Object } element)
        {
            var a = new ZitadelClaims(element);
            var mfa = a.Get("mfa")?.ValueKind == JsonValueKind.True;
            var age = a.Time("maxAgeSeconds") is { } m and not 0 ? (int?)m : null;
            var acr = a.Strings("acrValues");
            if (mfa || age is not null || acr.Count > 0) assurance = new(mfa, age, acr.Count > 0 ? acr : null);
        }
        return new()
        {
            State = wire.String("state")!,
            Nonce = wire.String("nonce")!,
            Verifier = wire.String("verifier")!,
            ReturnTo = wire.String("return_to") ?? "/",
            CreatedAt = wire.Time("created_at") ?? 0,
            Team = wire.String("team"),
            Assurance = assurance,
            Resources = wire.Get("resources") is { ValueKind: JsonValueKind.Array } ? wire.Strings("resources") : null,
            Scopes = wire.Strings("scopes"),
            Projects = wire.Get("projects") is { ValueKind: JsonValueKind.Object } p
                ? p.EnumerateObject().ToDictionary(e => e.Name, e => e.Value.GetString()!) : null,
        };
    }
}

/// <summary>The sealed cookie that holds the pending logins of one browser.</summary>
internal sealed class AttemptCookie(ZitadelSealer sealer, IZitadelClock clock, bool secure = true)
{
    public const int LifeSeconds = 600;
    private const int MaxAttempts = 5;
    private string Name => Cookies.Name("zitadel-attempt", secure);

    public IReadOnlyList<LoginAttempt> Read(HttpRequestMessage request)
    {
        var value = Cookies.Read(request).GetValueOrDefault(Name);
        var plain = value is null ? null : sealer.Open("attempt", value);
        if (plain is null) return [];
        var now = clock.Now().ToUnixTimeMilliseconds() / 1000.0;
        using var document = JsonDocument.Parse(plain);
        return [.. document.RootElement.EnumerateArray().Select(LoginAttempt.FromWire).Where(a => now < a.CreatedAt + LifeSeconds)];
    }

    public string Write(IReadOnlyList<LoginAttempt> attempts)
    {
        for (var skip = Math.Max(0, attempts.Count - MaxAttempts); skip < attempts.Count; skip++)
        {
            var value = sealer.Seal("attempt", new JsonArray([.. attempts.Skip(skip).Select(a => (JsonNode)a.ToWire())]).ToJsonString());
            if (value.Length <= Cookies.ChunkSize) return Cookies.Set(Name, value, LifeSeconds, secure);
        }
        return Cookies.Set(Name, "", 0, secure);
    }
}

internal static class LoginPages
{
    public static string Url(string loginPath, Uri request, ZitadelSignInOptions? options = null)
    {
        var origin = new Uri("http://app.invalid");
        var page = Uri.TryCreate(origin, loginPath, out var found) ? found : new Uri(origin, ZitadelAuthConfig.DefaultLoginPath);
        static string Key(string pair) => Uri.UnescapeDataString(pair.Split('=')[0].Replace('+', ' '));
        var kept = request.Query.TrimStart('?').Split('&').Where(p => p.Length > 0 && Key(p) != "next").ToList();
        var path = "/" + request.AbsolutePath.TrimStart('/');
        var query = page.Query.TrimStart('?').Split('&', StringSplitOptions.RemoveEmptyEntries)
            .Select(p => (Key: Key(p), Value: p.Contains('=') ? Uri.UnescapeDataString(p[(p.IndexOf('=') + 1)..].Replace('+', ' ')) : ""))
            .ToList();
        void Set(string name, string? value)
        {
            if (string.IsNullOrEmpty(value)) return;
            query.RemoveAll(q => q.Key == name);
            query.Add((name, value));
        }
        query.RemoveAll(q => q.Key == "next");
        Set("next", kept.Count > 0 ? $"{path}?{string.Join('&', kept)}" : path);
        Set("account_name", options?.AccountName);
        Set("flow_purpose", options?.FlowPurpose);
        Set("team_id", options?.TeamId);
        static string Encode(string value) => Uri.EscapeDataString(value).Replace("%20", "+");
        var search = string.Join('&', query.OrderBy(q => q.Key, StringComparer.Ordinal).Select(q => $"{Encode(q.Key)}={Encode(q.Value)}"));
        return $"{page.AbsolutePath}?{search}{page.Fragment}";
    }

    /// <summary>Whether the login page still has a step to finish for a signed in user.</summary>
    public static bool Pending(Uri request)
    {
        var values = Query.Parse(request.Query);
        return values.Any(v => v.Key == "flow_purpose" && v.Value is "profiling" or "reauth" or "link_account")
            || values.Any(v => v.Key is "auth_request" or "flow");
    }
}

internal static class Query
{
    public static List<KeyValuePair<string, string>> Parse(string query) =>
        [.. query.TrimStart('?').Split('&', StringSplitOptions.RemoveEmptyEntries).Select(pair =>
        {
            var at = pair.IndexOf('=');
            static string Decode(string s) => Uri.UnescapeDataString(s.Replace('+', ' '));
            return KeyValuePair.Create(Decode(at < 0 ? pair : pair[..at]), at < 0 ? "" : Decode(pair[(at + 1)..]));
        })];

    public static string? Get(this IReadOnlyList<KeyValuePair<string, string>> values, string name) =>
        values.Where(v => v.Key == name).Select(v => v.Value).FirstOrDefault();

    public static string Format(IEnumerable<KeyValuePair<string, string>> values) =>
        string.Join('&', values.Select(v => $"{Uri.EscapeDataString(v.Key)}={Uri.EscapeDataString(v.Value)}"));

    public static string Append(string address, IEnumerable<KeyValuePair<string, string>> values) =>
        address + (address.Contains('?') ? "&" : "?") + Format(values);
}
