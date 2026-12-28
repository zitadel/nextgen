using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class ConfigTest
{
    private static ZitadelAuthConfig Base => new()
    {
        Issuer = "https://id.example.com",
        ClientId = "app",
        RedirectUrl = "https://app.example.com/cb",
        Secrets = [ZitadelSecret.From(new string('s', 32))],
        Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1))
    };

    [Fact]
    public void LoginPathVectors()
    {
        var file = Vectors.Load("hosted")["loginPaths"]!;
        foreach (var (at, path) in file["valid"].Texts().Index())
        {
            Assert.Equal(path, (Base with { LoginPath = path }).Check().LoginPath);
            Ran.Case("hosted", "loginPaths.valid", at);
        }
        // Empty means the default.
        foreach (var (at, path) in file["invalid"].Texts().Index())
        {
            if (path == "") { Ran.Case("hosted", "loginPaths.invalid", at); continue; }
            Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => (Base with { LoginPath = path }).Check()).Code);
            Assert.Null(ZitadelAuthConfig.LocalPath(path));
            Ran.Case("hosted", "loginPaths.invalid", at);
        }
    }

    internal static ZitadelSignInOptions Options(JsonNode node) => new(node["accountName"]?.GetValue<string>(),
        node["flowPurpose"]?.GetValue<string>(), node["teamId"]?.GetValue<string>());

    [Fact]
    public void SignInOptionVectors()
    {
        var file = Vectors.Load("hosted")["signInOptions"]!;
        foreach (var (at, one) in file["valid"]!.AsArray().Index())
        {
            Options(one!).Check();
            Ran.Case("hosted", "signInOptions.valid", at);
        }
        foreach (var (at, one) in file["invalid"]!.AsArray().Index())
        {
            Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => Options(one!).Check()).Code);
            Ran.Case("hosted", "signInOptions.invalid", at);
        }
    }

    private static Dictionary<string, string?> Env => new()
    {
        ["ZITADEL_ISSUER"] = "https://a.example",
        ["ZITADEL_CLIENT_ID"] = "c",
        ["ZITADEL_REDIRECT_URL"] = "https://app.example/auth/callback",
        ["ZITADEL_SECRET"] = $"{new string('a', 32)},{new string('b', 32)}",
        ["ZITADEL_SESSION_IDLE"] = "60",
        ["ZITADEL_SESSION_MAX"] = "120",
    };

    private static Dictionary<string, string?> HostedEnv => new()
    {
        ["ZITADEL_URL"] = "https://id.example.com",
        ["ZITADEL_PROJECT_ID"] = "abc",
        ["ZITADEL_PROJECT_SECRET"] = "s",
    };

    private static Dictionary<string, string?> With(Dictionary<string, string?> env, string name, string? value)
    {
        if (value is null) env.Remove(name);
        else env[name] = value;
        return env;
    }

    [Fact]
    public void FromEnv()
    {
        var config = ZitadelAuthConfig.FromEnv(Env);
        Assert.Equal(new(TimeSpan.FromSeconds(60), TimeSpan.FromSeconds(120)), config.Lifetime);
        Assert.Equal(2, config.Secrets!.Count);
        Assert.Null(config.ClientSecret);
        Assert.Null(ZitadelAuthConfig.FromEnv(new Dictionary<string, string?> { ["ZITADEL_ISSUER"] = "https://a.example", ["ZITADEL_CLIENT_ID"] = "c" }).RedirectUrl);
    }

    [Theory]
    [InlineData("ZITADEL_ISSUER", null)]
    [InlineData("ZITADEL_CLIENT_ID", null)]
    [InlineData("ZITADEL_REDIRECT_URL", null)]
    [InlineData("ZITADEL_SECRET", null)]
    [InlineData("ZITADEL_SESSION_IDLE", null)]
    [InlineData("ZITADEL_SESSION_MAX", null)]
    [InlineData("ZITADEL_CLIENT_SECRET", "")]
    [InlineData("ZITADEL_ISSUER", "")]
    [InlineData("ZITADEL_CLIENT_ID", "")]
    [InlineData("ZITADEL_SESSION_IDLE", "x")]
    [InlineData("ZITADEL_SESSION_MAX", "0")]
    [InlineData("ZITADEL_SECRET", "a,,b")]
    public void FromEnvNamesTheVariable(string name, string? value) =>
        Support.Field(name, () => ZitadelAuthConfig.FromEnv(With(Env, name, value)));

    [Fact]
    public void WithDefaults()
    {
        var plain = new ZitadelAuthConfig { Issuer = "https://a.example", ClientId = "app" };
        var config = plain.Check();
        Assert.Equal((TimeSpan.FromSeconds(60), "/"), (config.Leeway, config.DefaultReturnTo));
        Assert.Null(config.RedirectUrl);
        Assert.Equal(TimeSpan.Zero, (plain with { Leeway = TimeSpan.Zero }).Check().Leeway);
        Support.Field("issuer", () => (plain with { Issuer = "http://id.example.com" }).Check());
        Support.Field("clientId", () => (plain with { ClientId = "" }).Check());
        Support.Field("defaultReturnTo", () => (plain with { DefaultReturnTo = "//evil.example" }).Check());
        Support.Field("leewaySeconds", () => (plain with { Leeway = TimeSpan.FromSeconds(-1) }).Check());
    }

    [Fact]
    public void ValidateWebLogin()
    {
        Base.Check();
        Support.Field("redirectUrl", () => (Base with { RedirectUrl = "http://app.example/cb" }).Check());
        Support.Field("secrets", () => (Base with { Secrets = [ZitadelSecret.From("short")] }).Check());
        Support.Field("lifetime.max", () => (Base with { Lifetime = new(TimeSpan.FromSeconds(10), TimeSpan.FromSeconds(5)) }).Check());
        Support.Field("redirectUrl", () => (Base with { RedirectUrl = null }).Check());
        Support.Field("secrets", () => (Base with { Secrets = null }).Check());
        Support.Field("lifetime", () => (Base with { Lifetime = null }).Check());
        Support.Field("lifetime.idle", () => (Base with { Lifetime = new(TimeSpan.Zero, TimeSpan.FromSeconds(5)) }).Check());
    }

    [Fact]
    public void HostedSettingsFromEnv()
    {
        var config = ZitadelAuthConfig.FromEnv(HostedEnv);
        Assert.True(config.IsHosted);
        Assert.Equal(("https://id.example.com", "abc", "s"), (config.Issuer, config.ProjectId, config.ProjectSecret!.Reveal()));
        foreach (var name in new[] { "ZITADEL_URL", "ZITADEL_PROJECT_SECRET" })
            Support.Field(name, () => ZitadelAuthConfig.FromEnv(With(HostedEnv, name, null)));
    }

    [Fact]
    public void AClientIDKeepsTheOIDCSettings()
    {
        var config = ZitadelAuthConfig.FromEnv(With(Env, "ZITADEL_PROJECT_ID", "abc"));
        Assert.False(config.IsHosted);
        Assert.Equal(("https://a.example", "c"), (config.Issuer, config.ClientId));
    }

    [Fact]
    public void HostedDefaults()
    {
        var config = ZitadelAuthConfig.FromEnv(HostedEnv);
        Assert.Equal(("/login", TimeSpan.FromSeconds(5), false), (config.LoginPath, config.ProxyTimeout, config.TrustForwardedHeaders));
        Support.Field("projectSecret", () => (config with { ProjectSecret = null }).Check());
        Support.Field("proxyTimeout", () => (config with { ProxyTimeout = TimeSpan.FromMilliseconds(-1) }).Check());
        Support.Field("flowPurpose", () => (config with { SignIn = new(FlowPurpose: "other") }).Check());
        (config with { RedirectUrl = "https://app.example/auth/callback" }).Check();
    }
}
