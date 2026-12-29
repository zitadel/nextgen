using System.Text;

namespace Zitadel.Auth;

/// <summary>How long a session lives without use, and at most.</summary>
public sealed record ZitadelLifetime(TimeSpan Idle, TimeSpan Max);

/// <summary>Values that the login page of the hosted mode reads.</summary>
public sealed record ZitadelSignInOptions(string? AccountName = null, string? FlowPurpose = null, string? TeamId = null)
{
    private static readonly string[] Purposes = ["login", "register", "recovery", "profiling", "reauth", "link_account"];

    internal void Check()
    {
        static bool Plain(string? value, int limit) => value is null
            || (value.EnumerateRunes().Count() <= limit && !value.Any(c => char.IsControl(c) || IsBidiControl(c)));
        if (!string.IsNullOrEmpty(FlowPurpose) && !Purposes.Contains(FlowPurpose)) throw ZitadelAuthException.Config("flowPurpose");
        if (!Plain(AccountName, 254)) throw ZitadelAuthException.Config("accountName");
        if (!Plain(TeamId, 128)) throw ZitadelAuthException.Config("teamId");
    }

    private static bool IsBidiControl(char c) =>
        c is '\u061c' or '\u200e' or '\u200f' or (>= '\u202a' and <= '\u202e') or (>= '\u2066' and <= '\u2069');
}

/// <summary>
/// The settings. <see cref="Check"/> validates them and fills the defaults. Without a client ID and with a
/// project ID the application runs in hosted mode.
/// </summary>
public sealed record ZitadelAuthConfig
{
    public const string DefaultLoginPath = "/login";

    public required string Issuer { get; init; }
    public string? ClientId { get; init; }
    public ZitadelSecret? ClientSecret { get; init; }
    public string? RedirectUrl { get; init; }
    public IReadOnlyList<ZitadelSecret>? Secrets { get; init; }
    public ZitadelLifetime? Lifetime { get; init; }
    public IReadOnlyList<ZitadelScope>? Scopes { get; init; }
    public string? DefaultReturnTo { get; init; }
    public TimeSpan? Leeway { get; init; }
    public TimeSpan? Timeout { get; init; }
    public IReadOnlyList<string>? MfaAcrValues { get; init; }
    public string? ProjectId { get; init; }
    public ZitadelSecret? ProjectSecret { get; init; }
    public string? LoginPath { get; init; }
    public ZitadelSignInOptions? SignIn { get; init; }
    public bool TrustForwardedHeaders { get; init; }
    public TimeSpan? ProxyTimeout { get; init; }

    public bool IsHosted => string.IsNullOrEmpty(ClientId) && !string.IsNullOrEmpty(ProjectId);

    /// <summary>The client ID that a login, logout or token call sends. An API needs none, so a missing one is refused here.</summary>
    internal string RequiredClientId() => string.IsNullOrEmpty(ClientId) && !IsHosted ? throw ZitadelAuthException.Config("clientId") : ClientId!;

    /// <summary>A path of this application: no other host, no dot segments, no control characters.</summary>
    internal static string? LocalPath(string value)
    {
        if (!value.StartsWith('/') || value.StartsWith("//", StringComparison.Ordinal) || !IsWellFormed(value)
            || value.Any(c => c == '\\' || c < 0x20 || c == 0x7f)) return null;
        var segments = value.Split('?', '#')[0][1..].Split('/');
        for (var index = 0; index < segments.Length; index++)
        {
            var read = segments[index].Replace("%2e", ".", StringComparison.OrdinalIgnoreCase);
            if (read is "." or ".." || (read.Length == 0 && index != segments.Length - 1)) return null;
        }
        return value;
    }

    private static bool IsWellFormed(string value)
    {
        try { new UTF8Encoding(false, true).GetByteCount(value); return true; }
        catch (EncoderFallbackException) { return false; }
    }

    public ZitadelAuthConfig Check()
    {
        ZitadelIssuer.From(Issuer ?? "");
        var hosted = IsHosted;
        if (hosted && ProjectSecret is null) throw ZitadelAuthException.Config("projectSecret");
        if (!hosted && ClientId is not null) ZitadelClientId.From(ClientId);
        var loginPath = string.IsNullOrEmpty(LoginPath) ? DefaultLoginPath : LoginPath;
        if (LocalPath(loginPath) is null) throw ZitadelAuthException.Config("loginPath");
        SignIn?.Check();
        if (ProxyTimeout is { } proxy && proxy <= TimeSpan.Zero) throw ZitadelAuthException.Config("proxyTimeout");
        if (RedirectUrl is not null && (!ZitadelServerMetadata.IsSecureUrl(RedirectUrl) || RedirectUrl.Contains('#'))) throw ZitadelAuthException.Config("redirectUrl");
        if (!hosted && (RedirectUrl is not null || Secrets is not null || Lifetime is not null))
        {
            if (ClientId is null) throw ZitadelAuthException.Config("clientId");
            if (RedirectUrl is null) throw ZitadelAuthException.Config("redirectUrl");
            if (Secrets is not { Count: > 0 } || Secrets.Any(s => Encoding.UTF8.GetByteCount(s.Reveal()) < 32))
                throw ZitadelAuthException.Config("secrets");
            if (Lifetime is null) throw ZitadelAuthException.Config("lifetime");
            if (Lifetime.Idle <= TimeSpan.Zero) throw ZitadelAuthException.Config("lifetime.idle");
            if (Lifetime.Max <= TimeSpan.Zero || Lifetime.Max < Lifetime.Idle) throw ZitadelAuthException.Config("lifetime.max");
        }
        if (DefaultReturnTo is { } to && !(to.StartsWith('/') && (to.Length == 1 || to[1] is not ('/' or '\\'))))
            throw ZitadelAuthException.Config("defaultReturnTo");
        if (Leeway is { } leeway && (leeway < TimeSpan.Zero || leeway > TimeSpan.FromMinutes(5))) throw ZitadelAuthException.Config("leewaySeconds");
        return this with
        {
            LoginPath = loginPath,
            ProxyTimeout = ProxyTimeout ?? TimeSpan.FromSeconds(5),
            DefaultReturnTo = DefaultReturnTo ?? "/",
            Leeway = Leeway ?? TimeSpan.FromSeconds(60),
        };
    }

    /// <summary>Reads the ZITADEL_* variables. An error names the variable.</summary>
    public static ZitadelAuthConfig FromEnv(IReadOnlyDictionary<string, string?>? env = null)
    {
        string? Read(string name) => env is null ? Environment.GetEnvironmentVariable(name) : env.GetValueOrDefault(name);
        string Required(string name) => Read(name) is { Length: > 0 } value ? value : throw ZitadelAuthException.Config(name);
        TimeSpan Seconds(string name)
        {
            var value = Required(name);
            return value[0] != '0' && value.All(char.IsAsciiDigit) && int.TryParse(value, out var number)
                ? TimeSpan.FromSeconds(number) : throw ZitadelAuthException.Config(name);
        }
        if (string.IsNullOrEmpty(Read("ZITADEL_CLIENT_ID")) && !string.IsNullOrEmpty(Read("ZITADEL_PROJECT_ID")))
        {
            var address = Required("ZITADEL_URL");
            return new ZitadelAuthConfig
            {
                Issuer = address,
                ProjectId = Required("ZITADEL_PROJECT_ID"),
                ProjectSecret = ZitadelSecret.From(Required("ZITADEL_PROJECT_SECRET")),
            }.Check();
        }
        var config = new ZitadelAuthConfig
        {
            Issuer = Required("ZITADEL_ISSUER"),
            ClientId = Read("ZITADEL_CLIENT_ID") is null ? null : Required("ZITADEL_CLIENT_ID"),
            ClientSecret = Read("ZITADEL_CLIENT_SECRET") is null ? null : ZitadelSecret.From(Required("ZITADEL_CLIENT_SECRET")),
        };
        if (new[] { "ZITADEL_REDIRECT_URL", "ZITADEL_SECRET", "ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX" }.Any(n => Read(n) is not null))
        {
            var redirect = Required("ZITADEL_REDIRECT_URL");
            var parts = Required("ZITADEL_SECRET").Split(',', StringSplitOptions.TrimEntries);
            if (parts.Contains("")) throw ZitadelAuthException.Config("ZITADEL_SECRET");
            config = config with
            {
                RedirectUrl = redirect,
                Secrets = [.. parts.Select(ZitadelSecret.From)],
                Lifetime = new(Seconds("ZITADEL_SESSION_IDLE"), Seconds("ZITADEL_SESSION_MAX")),
            };
        }
        return config.Check();
    }
}
