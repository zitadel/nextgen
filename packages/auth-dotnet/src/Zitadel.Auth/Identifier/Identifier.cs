using System.Text.RegularExpressions;

namespace Zitadel.Auth;

internal static partial class Text
{
    public static string Required(string value, string field) =>
        string.IsNullOrEmpty(value) ? throw ZitadelAuthException.Config(field) : value;

    /// <summary>An https address, or an http address of the own machine, without query and fragment.</summary>
    public static bool IsSecureAddress(string value) =>
        value.Trim() == value && !value.Contains('#') && !value.Contains('?')
        && Uri.TryCreate(value, UriKind.Absolute, out var url) && IsSecure(url)
        && !UserInfo().IsMatch(value)
        && !value.Contains('\\') && value.Contains("://");

    public static bool IsSecure(Uri url) =>
        url.Scheme == "https" || (url.Scheme == "http" && url.Host is "localhost" or "127.0.0.1" or "[::1]");

    [GeneratedRegex(@"^[^/]*//[^/?#]*@")]
    private static partial Regex UserInfo();

    [GeneratedRegex(@"^(https://[^/?#]*):443(?=[/?#]|$)|^(http://[^/?#]*):80(?=[/?#]|$)", RegexOptions.IgnoreCase)]
    private static partial Regex DefaultPort();

    public static string WithoutDefaultPort(string address) => DefaultPort().Replace(address, "$1$2");
}

public readonly record struct ZitadelAudience
{
    private readonly string? _value;
    private ZitadelAudience(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelAudience From(string value) => new(Text.Required(value, "audience"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelClientId
{
    private readonly string? _value;
    private ZitadelClientId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelClientId From(string value) => new(Text.Required(value, "clientId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelIdpId
{
    private readonly string? _value;
    private ZitadelIdpId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelIdpId From(string value) => new(Text.Required(value, "idpId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelKeyId
{
    private readonly string? _value;
    private ZitadelKeyId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelKeyId From(string value) => new(Text.Required(value, "keyId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelProjectId
{
    private readonly string? _value;
    private ZitadelProjectId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelProjectId From(string value) => new(Text.Required(value, "projectId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelServerSessionId
{
    private readonly string? _value;
    private ZitadelServerSessionId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelServerSessionId From(string value) => new(Text.Required(value, "serverSessionId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelSessionId
{
    private readonly string? _value;
    private ZitadelSessionId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelSessionId From(string value) => new(Text.Required(value, "sessionId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelTeamId
{
    private readonly string? _value;
    private ZitadelTeamId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelTeamId From(string value) => new(Text.Required(value, "teamId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelUserId
{
    private readonly string? _value;
    private ZitadelUserId(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelUserId From(string value) => new(Text.Required(value, "userId"));
    public override string ToString() => Value;
}

public readonly record struct ZitadelIssuer
{
    private readonly string? _value;
    private ZitadelIssuer(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelIssuer From(string value) =>
        !Text.IsSecureAddress(value) ? throw ZitadelAuthException.Config("issuer") : new(value);
    public override string ToString() => Value;
}

public readonly record struct ZitadelResourceUrl
{
    private readonly string? _value;
    private ZitadelResourceUrl(string value) => _value = value;
    public string Value => _value ?? "";
    public static ZitadelResourceUrl From(string value) =>
        !Text.IsSecureAddress(value) ? throw ZitadelAuthException.Config("resourceUrl") : new(Text.WithoutDefaultPort(value));
    public override string ToString() => Value;
}

public sealed record ZitadelRole
{
    private ZitadelRole(string value) => Value = value;
    public string Value { get; }
    public static ZitadelRole From(string value) => new(Text.Required(value, "role"));
    public override string ToString() => Value;
}

public sealed record ZitadelScope
{
    private ZitadelScope(string value) => Value = value;
    public string Value { get; }
    public static ZitadelScope From(string value) =>
        value.Length == 0 || value.Any(char.IsWhiteSpace) ? throw ZitadelAuthException.Config("scope") : new(value);
    public override string ToString() => Value;
}
