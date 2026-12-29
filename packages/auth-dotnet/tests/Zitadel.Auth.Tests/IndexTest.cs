using System.Text.RegularExpressions;
using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class IndexTest
{
    private static readonly string[] ErrorCodes =
    [
        "assurance_required", "callback_invalid", "config_invalid", "credential_failed", "issuer_mismatch", "issuer_not_allowed",
        "login_refused", "login_required", "permission_missing", "proof_invalid", "proof_limit_reached", "proof_repeated",
        "renewal_refused", "server_refused", "server_unavailable", "session_too_large", "store_unavailable", "token_expired",
        "token_invalid", "try_again", "webhook_invalid",
    ];

    private static readonly string[] Environment =
    [
        "ZITADEL_ISSUER", "ZITADEL_CLIENT_ID", "ZITADEL_CLIENT_SECRET", "ZITADEL_REDIRECT_URL", "ZITADEL_SECRET",
        "ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX", "ZITADEL_URL", "ZITADEL_PROJECT_ID", "ZITADEL_PROJECT_SECRET",
    ];

    private static readonly Dictionary<string, string> Settings = new()
    {
        ["issuer"] = "Issuer", ["clientId"] = "ClientId", ["clientSecret"] = "ClientSecret", ["redirectUrl"] = "RedirectUrl",
        ["secrets"] = "Secrets", ["lifetime"] = "Lifetime", ["scopes"] = "Scopes", ["defaultReturnTo"] = "DefaultReturnTo",
        ["leeway"] = "Leeway", ["timeout"] = "Timeout", ["mfaAcrValues"] = "MfaAcrValues", ["projectId"] = "ProjectId",
        ["projectSecret"] = "ProjectSecret", ["loginPath"] = "LoginPath", ["signIn"] = "SignIn",
        ["trustForwardedHeaders"] = "TrustForwardedHeaders", ["proxyTimeout"] = "ProxyTimeout",
    };

    private static readonly string[] CacheKeys =
    [
        "zitadel:keys:", "zitadel:metadata:", "zitadel:token:", "zitadel:renewal:", "zitadel:introspection:",
        "zitadel:attempt:", "zitadel:replay:", "zitadel:mcp:", "zitadel:mcp:question:",
    ];

    private static readonly string[] ReadmeSections =
    [
        "Install", "Supported frameworks", "Quick start", "Login", "Protect routes", "Protect an API", "Protect an MCP server",
        "Sessions and logout", "Hosted login", "Permissions", "Configuration", "Testing", "Examples", "License",
    ];

    private static readonly string[] SkillSections =
    [
        "Rules", "Getting started", "Login", "Protect routes", "Protect an API", "Protect an MCP server", "Sessions and logout",
        "Hosted login", "Permissions", "Errors", "Testing",
    ];

    private static string Package()
    {
        var at = new DirectoryInfo(AppContext.BaseDirectory);
        while (!File.Exists(Path.Combine(at.FullName, "Zitadel.Auth.slnx"))) at = at.Parent!;
        return at.FullName;
    }

    private static string Source() => string.Join("\n", Directory.EnumerateFiles(Path.Combine(Package(), "src"), "*.cs", SearchOption.AllDirectories)
        .Select(File.ReadAllText));

    private static List<string> Headings(string file) =>
        [.. Regex.Replace(File.ReadAllText(Path.Combine(Package(), file)), "```[\\s\\S]*?```", "")
            .Split('\n')
            .Where(line => line.StartsWith("## ", StringComparison.Ordinal))
            .Select(line => line[3..].TrimEnd('\r'))];

    [Fact]
    public void StartsEachTypeAndClassWithZitadel()
    {
        var names = new[] { typeof(ZitadelAuth).Assembly, typeof(ZitadelPolicy).Assembly, typeof(ZitadelAuthenticationHandler).Assembly, typeof(ZitadelMcpExtensions).Assembly }
            .SelectMany(a => a.GetExportedTypes())
            .Where(t => !t.IsNested)
            .Select(t => t.Name)
            .Where(name => !name.StartsWith("Zitadel", StringComparison.Ordinal) && !name.StartsWith("IZitadel", StringComparison.Ordinal))
            .ToList();
        Assert.Empty(names);
    }

    [Theory]
    [InlineData("/auth/login", "GET", 302)]
    [InlineData("/auth/callback", "GET", 400)]
    [InlineData("/auth/logout", "POST", 303)]
    [InlineData("/auth/logout/callback", "GET", 400)]
    [InlineData("/auth/backchannel-logout", "POST", 400)]
    public async Task ServesTheRouteWithItsStatus(string path, string method, int status)
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with
        {
            SessionSource = new ZitadelStoredSession(new ZitadelSealer([ZitadelSecret.From(ZitadelFakeUser.TestSecret)]), issuer.Config().Lifetime!,
                new ZitadelMemoryStore(), clock: issuer.Clock),
        });
        var response = await auth.Routes().HandleAsync(Support.Request($"https://app.example.com{path}", new HttpMethod(method)),
            TestContext.Current.CancellationToken);
        Assert.Equal(status, (int)response.StatusCode);
    }

    [Fact]
    public void HasTheSameErrorCodes()
    {
        var codes = typeof(ZitadelErrorCode).GetFields().Select(f => (string)f.GetRawConstantValue()!).Distinct().Order();
        Assert.Equal(ErrorCodes.Order(), codes);
    }

    [Fact]
    public void ReadsTheSameVariables()
    {
        var source = Source();
        foreach (var name in Environment) Assert.Contains($"\"{name}\"", source, StringComparison.Ordinal);
    }

    [Fact]
    public void HasTheSameSettings()
    {
        var text = File.ReadAllText(Path.Combine(Package(), "src/Zitadel.Auth/Config/Config.cs"))
            + File.ReadAllText(Path.Combine(Package(), "src/Zitadel.Auth/Options.cs"));
        foreach (var property in Settings.Values) Assert.Contains(property, text, StringComparison.Ordinal);
    }

    [Fact]
    public void ServesTheHostedProxyUnderTheSamePath() => Assert.Contains("\"/__nextgen\"", Source(), StringComparison.Ordinal);

    [Fact]
    public void SplitsTheSessionCookieInTheSameWay() => Assert.Contains("4000", Source(), StringComparison.Ordinal);

    [Fact]
    public void NamesTheCookiesTheSame()
    {
        var source = Source();
        foreach (var name in new[] { "zitadel-session", "zitadel-attempt", "zitadel-logout" })
            Assert.Contains($"\"{name}\"", source, StringComparison.Ordinal);
    }

    [Fact]
    public void UsesTheSameCacheKeys()
    {
        var source = Source();
        foreach (var prefix in CacheKeys) Assert.Contains(prefix, source, StringComparison.Ordinal);
    }

    [Fact]
    public void ReadmeMdHasTheSectionsOfAllLibraries() => Assert.Equal(ReadmeSections, Headings("README.md"));

    [Fact]
    public void SkillMdHasTheSectionsOfAllLibraries() => Assert.Equal(SkillSections, Headings("SKILL.md"));

    [Fact]
    public void SkillMdHasNoDeeperHeadingsAsInTheOtherLibraries() =>
        Assert.DoesNotMatch("(?m)^###", File.ReadAllText(Path.Combine(Package(), "SKILL.md")));

    [Fact]
    public void ReadmeMdNamesEachSettingThatTheLibraryReads()
    {
        var readme = File.ReadAllText(Path.Combine(Package(), "README.md"));
        var read = Regex.Matches(File.ReadAllText(Path.Combine(Package(), "src/Zitadel.Auth/Config/Config.cs")), "ZITADEL_[A-Z_]+")
            .Select(m => m.Value)
            .Where(name => name != "ZITADEL_");
        Assert.Empty(read.Where(name => !readme.Contains($"`{name}`", StringComparison.Ordinal)));
    }
}
