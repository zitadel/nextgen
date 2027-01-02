using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>The error codes that every Zitadel library shares.</summary>
public static class ZitadelErrorCode
{
    public const string AssuranceRequired = "assurance_required";
    public const string CallbackInvalid = "callback_invalid";
    public const string ConfigInvalid = "config_invalid";
    public const string CredentialFailed = "credential_failed";
    public const string IssuerMismatch = "issuer_mismatch";
    public const string IssuerNotAllowed = "issuer_not_allowed";
    public const string LoginRefused = "login_refused";
    public const string LoginRequired = "login_required";
    public const string PermissionMissing = "permission_missing";
    public const string ProofInvalid = "proof_invalid";
    public const string ProofLimitReached = "proof_limit_reached";
    public const string ProofRepeated = "proof_repeated";
    public const string RenewalRefused = "renewal_refused";
    public const string ServerRefused = "server_refused";
    public const string ServerUnavailable = "server_unavailable";
    public const string SessionTooLarge = "session_too_large";
    public const string StoreUnavailable = "store_unavailable";
    public const string TokenExpired = "token_expired";
    public const string TokenInvalid = "token_invalid";
    public const string TryAgain = "try_again";
    public const string WebhookInvalid = "webhook_invalid";
}

/// <summary>The one error type of the library. Its message holds the code only, never a token or a secret.</summary>
public sealed class ZitadelAuthException : Exception
{
    public ZitadelAuthException(string code, string? field = null, Exception? cause = null,
        string? standard = null, string? serverError = null, string? serverDescription = null, Uri? loginUrl = null,
        Uri? consentUrl = null, string? consentCause = null)
        : base(field is null ? code : $"{code} ({field})", cause)
    {
        Code = code;
        Field = field;
        Standard = standard;
        ServerError = serverError;
        ServerDescription = serverDescription;
        LoginUrl = loginUrl;
        ConsentUrl = consentUrl;
        ConsentCause = consentCause;
    }

    public string Code { get; }
    /// <summary>The setting that is wrong, for config_invalid.</summary>
    public string? Field { get; }
    /// <summary>The OAuth error that a response to the caller names.</summary>
    public string? Standard { get; }
    public string? ServerError { get; }
    public string? ServerDescription { get; }
    public Uri? LoginUrl { get; }
    /// <summary>The page where the user gives consent, when the login server answers consent_required.</summary>
    public Uri? ConsentUrl { get; }
    /// <summary>The reason the login server gives for asking consent.</summary>
    public string? ConsentCause { get; }

    public bool Temporary => Code is ZitadelErrorCode.CredentialFailed or ZitadelErrorCode.ProofLimitReached or ZitadelErrorCode.ServerUnavailable
        or ZitadelErrorCode.StoreUnavailable or ZitadelErrorCode.TryAgain;

    public int HttpStatus => Code switch
    {
        "callback_invalid" or "issuer_mismatch" => 400,
        "assurance_required" or "login_required" or "proof_invalid" or "proof_repeated" or "token_expired"
            or "token_invalid" or "webhook_invalid" => 401,
        "login_refused" or "permission_missing" => 403,
        "proof_limit_reached" => 429,
        "server_refused" => 502,
        "credential_failed" or "server_unavailable" or "store_unavailable" or "try_again" => 503,
        _ => 500,
    };

    public static bool Is(Exception? error, string code) => error is ZitadelAuthException auth && auth.Code == code;

    internal static ZitadelAuthException Config(string field, Exception? cause = null) =>
        new(ZitadelErrorCode.ConfigInvalid, field, cause);
}

/// <summary>A WWW-Authenticate challenge of the Bearer or DPoP scheme.</summary>
public sealed partial record ZitadelChallenge
{
    public string Scheme { get; init; } = "Bearer";
    public string? Realm { get; init; }
    public string? Error { get; init; }
    public string? ErrorDescription { get; init; }
    public IReadOnlyList<string>? Scope { get; init; }
    public IReadOnlyList<string>? AcrValues { get; init; }
    public long? MaxAgeSeconds { get; init; }
    public string? ResourceMetadata { get; init; }
    public IReadOnlyList<string>? Algs { get; init; }

    [GeneratedRegex("""([A-Za-z0-9_.-]+)(?:\s*(=)\s*(?:"([^"\\]*(?:\\.[^"\\]*)*)("?)|([^\s,"]*)))?""")]
    private static partial Regex Parameter();

    public static ZitadelChallenge? Parse(params IEnumerable<string> headers)
    {
        foreach (var header in headers)
        {
            var text = header.TrimStart();
            var end = 0;
            while (end < text.Length && !char.IsWhiteSpace(text[end])) end++;
            var scheme = text[..end];
            if (!scheme.Equals("bearer", StringComparison.OrdinalIgnoreCase) && !scheme.Equals("dpop", StringComparison.OrdinalIgnoreCase)) continue;
            var found = new Dictionary<string, string>(StringComparer.Ordinal);
            foreach (Match match in Parameter().Matches(text[end..].TrimStart()))
            {
                if (!match.Groups[2].Success) continue;
                found[match.Groups[1].Value.ToLowerInvariant()] = match.Groups[4].Value == "\""
                    ? Regex.Replace(match.Groups[3].Value, @"\\(.)", "$1")
                    : match.Groups[5].Value;
            }
            IReadOnlyList<string>? List(string name) => found.TryGetValue(name, out var v) ? v.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries) : null;
            var age = found.GetValueOrDefault("max_age");
            return new ZitadelChallenge
            {
                Scheme = scheme,
                Realm = found.GetValueOrDefault("realm"),
                Error = found.GetValueOrDefault("error"),
                ErrorDescription = found.GetValueOrDefault("error_description"),
                Scope = List("scope"),
                AcrValues = List("acr_values"),
                MaxAgeSeconds = age is { Length: > 0 } && age.All(char.IsAsciiDigit) && long.TryParse(age, out var seconds) ? seconds : null,
                ResourceMetadata = found.GetValueOrDefault("resource_metadata"),
                Algs = List("algs"),
            };
        }
        return null;
    }

    public override string ToString()
    {
        var list = new List<string>();
        void Add(string name, string? value)
        {
            if (string.IsNullOrEmpty(value)) return;
            var clean = value.Replace("\r", "").Replace("\n", "").Replace("\0", "").Replace("\\", "\\\\").Replace("\"", "\\\"");
            list.Add(name == "max_age" ? $"{name}={value}" : $"{name}=\"{clean}\"");
        }
        Add("realm", Realm);
        Add("error", Error);
        Add("error_description", ErrorDescription);
        Add("scope", Scope is null ? null : string.Join(' ', Scope));
        Add("acr_values", AcrValues is null ? null : string.Join(' ', AcrValues));
        Add("max_age", MaxAgeSeconds?.ToString(System.Globalization.CultureInfo.InvariantCulture));
        Add("resource_metadata", ResourceMetadata);
        Add("algs", Algs is null ? null : string.Join(' ', Algs));
        return list.Count == 0 ? Scheme : $"{Scheme} {string.Join(", ", list)}";
    }
}

/// <summary>A problem details document (RFC 9457).</summary>
public sealed record ZitadelProblem
{
    public ZitadelProblem(string title, int status, string? type = null, string? detail = null,
        string? instance = null, IReadOnlyDictionary<string, object?>? extensions = null)
    {
        if (status is < 400 or > 599) throw ZitadelAuthException.Config("status");
        Title = title;
        Status = status;
        Type = string.IsNullOrEmpty(type) ? null : type;
        Detail = detail;
        Instance = instance;
        Extensions = extensions;
    }

    public string? Type { get; }
    public string Title { get; }
    public int Status { get; }
    public string? Detail { get; }
    public string? Instance { get; }
    public IReadOnlyDictionary<string, object?>? Extensions { get; }

    public string ToJson()
    {
        var all = new Dictionary<string, object?>(StringComparer.Ordinal);
        foreach (var (name, value) in Extensions ?? new Dictionary<string, object?>()) all[name] = value;
        if (Type is not null) all["type"] = Type;
        all["title"] = Title;
        all["status"] = Status;
        if (Detail is not null) all["detail"] = Detail;
        if (Instance is not null) all["instance"] = Instance;
        return JsonSerializer.Serialize(all);
    }

    public HttpResponseMessage ToResponse()
    {
        var content = new ByteArrayContent(Encoding.UTF8.GetBytes(ToJson()));
        content.Headers.TryAddWithoutValidation("content-type", "application/problem+json");
        return new HttpResponseMessage((System.Net.HttpStatusCode)Status) { Content = content };
    }
}
