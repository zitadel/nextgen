using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class ConfigTest
{
    private static JsonObject HostedData => JsonNode.Parse("""
    {
      "description": "Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text.",
      "loginPaths": {
        "valid": [
          "/login",
          "/auth/sign-in",
          "/login/",
          "/login?lang=de",
          "/a.b/login"
        ],
        "invalid": [
          "",
          "login",
          "//evil.example",
          "https://evil.example/login",
          "/\\evil.example",
          "/a//b",
          "/../admin",
          "/a/%2e%2e/b",
          "/./login",
          "/\tlogin",
          "/log\nin"
        ]
      },
      "signInOptions": {
        "valid": [
          {},
          {
            "accountName": "ada@example.com",
            "flowPurpose": "reauth",
            "teamId": "acme"
          },
          {
            "flowPurpose": "link_account"
          }
        ],
        "invalid": [
          {
            "flowPurpose": "other"
          },
          {
            "accountName": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
          },
          {
            "accountName": "a\u0000b"
          },
          {
            "accountName": "a\u202eb"
          },
          {
            "teamId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
          },
          {
            "teamId": "a\nb"
          }
        ]
      },
      "loginRedirects": [
        {
          "name": "next holds the path and the query",
          "loginPath": "/login",
          "request": "/reports?tab=open",
          "options": {},
          "path": "/login",
          "query": {
            "next": "/reports?tab=open"
          }
        },
        {
          "name": "sign-in options go beside next",
          "loginPath": "/login",
          "request": "/a",
          "options": {
            "accountName": "ada@example.com",
            "flowPurpose": "reauth",
            "teamId": "acme"
          },
          "path": "/login",
          "query": {
            "next": "/a",
            "account_name": "ada@example.com",
            "flow_purpose": "reauth",
            "team_id": "acme"
          }
        },
        {
          "name": "an earlier next is not nested",
          "loginPath": "/login",
          "request": "/a?next=%2Fb&x=1",
          "options": {},
          "path": "/login",
          "query": {
            "next": "/a?x=1"
          }
        },
        {
          "name": "the login path keeps its query but not its next",
          "loginPath": "/login?lang=de&next=%2Fz",
          "request": "/a",
          "options": {},
          "path": "/login",
          "query": {
            "lang": "de",
            "next": "/a"
          }
        }
      ],
      "pendingSignIn": {
        "pending": [
          "auth_request=1",
          "flow=abc",
          "flow=",
          "flow_purpose=profiling",
          "flow_purpose=reauth",
          "flow_purpose=link_account"
        ],
        "none": [
          "",
          "flow_purpose=login",
          "flow_purpose=register",
          "flow_purpose=recovery",
          "next=%2Fa"
        ]
      },
      "probe": [
        {
          "name": "live",
          "status": 200,
          "body": {
            "session_id": "s",
            "project_id": "abc",
            "user_id": "ada",
            "user": {
              "identifier": "ada@example.com",
              "identifier_property": "email",
              "display": "Ada"
            }
          },
          "verdict": "live"
        },
        {
          "name": "unauthorized",
          "status": 401,
          "body": {
            "code": "auth.unauthorized"
          },
          "verdict": "refused"
        },
        {
          "name": "session not found",
          "status": 404,
          "body": {
            "code": "sess.not_found"
          },
          "verdict": "refused"
        },
        {
          "name": "route not found",
          "status": 404,
          "body": {
            "code": "req.not_found"
          },
          "verdict": "undecided"
        },
        {
          "name": "bare not found",
          "status": 404,
          "body": {},
          "verdict": "undecided"
        },
        {
          "name": "another project",
          "status": 403,
          "body": {
            "code": "sess.project_mismatch"
          },
          "verdict": "anonymous"
        },
        {
          "name": "forbidden",
          "status": 403,
          "body": {
            "code": "auth.forbidden"
          },
          "verdict": "undecided"
        },
        {
          "name": "answer of another project",
          "status": 200,
          "body": {
            "session_id": "s",
            "project_id": "abcd",
            "user_id": "ada"
          },
          "verdict": "anonymous"
        },
        {
          "name": "no user",
          "status": 200,
          "body": {
            "session_id": "s",
            "project_id": "abc"
          },
          "verdict": "anonymous"
        },
        {
          "name": "not JSON",
          "status": 200,
          "body": "<html>",
          "verdict": "undecided"
        },
        {
          "name": "server error",
          "status": 500,
          "body": {},
          "verdict": "undecided"
        },
        {
          "name": "rate limit",
          "status": 429,
          "body": {},
          "verdict": "undecided"
        }
      ],
      "cookieNames": [
        {
          "project": "abc",
          "secure": true,
          "name": "__Host-zitadel_session_abc",
          "shared": "__Host-zitadel_session"
        },
        {
          "project": "abc",
          "secure": false,
          "name": "zitadel_session_abc",
          "shared": "zitadel_session"
        },
        {
          "project": "a b;c",
          "secure": true,
          "name": "__Host-zitadel_session_a%20b%3Bc",
          "shared": "__Host-zitadel_session"
        }
      ],
      "proxyPaths": {
        "forwarded": [
          "/__nextgen/api/v1/projects/abc/sessions/me",
          "/__nextgen/idp/google/callback",
          "/__nextgen/oauth/abc",
          "/__nextgen/oauth/abc/token",
          "/__nextgen/oauth/abc/.well-known/openid-configuration",
          "/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
          "/__nextgen/.well-known/openid-configuration/oauth/abc",
          "/.well-known/oauth-authorization-server/__nextgen/oauth/abc"
        ],
        "refused": [
          "/__nextgen/oauth",
          "/__nextgen/oauth/abcd",
          "/__nextgen/oauth/abcd/token",
          "/__nextgen/oauth/ab",
          "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
          "/__nextgen/.well-known/openid-configuration/oauth/abcd",
          "/__nextgen/.well-known/oauth-authorization-server/oauth",
          "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
          "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
          "/.well-known/oauth-authorization-server/__nextgen/oauth",
          "/__nextgen/%6Fauth/abc/token",
          "/__nextgen/oauth/abc/../abcd/token",
          "/__nextgen/oauth/abc%2F..%2Fabcd",
          "/__nextgen/admin"
        ]
      },
      "forwardedFor": [
        {
          "name": "not trusted",
          "trust": false,
          "peer": "192.0.2.1",
          "sent": "203.0.113.9",
          "forwarded": "192.0.2.1"
        },
        {
          "name": "trusted",
          "trust": true,
          "peer": "192.0.2.1",
          "sent": "203.0.113.9",
          "forwarded": "203.0.113.9, 192.0.2.1"
        },
        {
          "name": "trusted without a chain",
          "trust": true,
          "peer": "192.0.2.1",
          "sent": "",
          "forwarded": "192.0.2.1"
        }
      ],
      "meReads": {
        "profile": "/api/v1/projects/abc/users/me",
        "userSchema": "/api/v1/projects/abc/users/me/schema",
        "sessionDetails": "/api/v1/projects/abc/sessions/me",
        "sessions": "/api/v1/projects/abc/users/me/sessions",
        "passkeys": "/api/v1/projects/abc/users/me/passkeys",
        "identityLinks": "/api/v1/projects/abc/users/me/identity_links",
        "consents": "/api/v1/projects/abc/users/me/consents",
        "passwordState": "/api/v1/projects/abc/users/me/password",
        "accessTokens": "/api/v1/platform/users/me/personal_access_tokens",
        "teams": "/api/v1/projects/abc/users/me/teams"
      }
    }
    """)!.AsObject();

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
        var file = HostedData["loginPaths"]!;
        foreach (var (at, path) in file["valid"].Texts().Index())
        {
            Assert.Equal(path, (Base with { LoginPath = path }).Check().LoginPath);
        }
        foreach (var (at, path) in file["invalid"].Texts().Index())
        {
            // An empty setting means the default, so only a path is refused.
            if (path != "") Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => (Base with { LoginPath = path }).Check()).Code);
            Assert.Null(ZitadelAuthConfig.LocalPath(path));
        }
    }

    internal static ZitadelSignInOptions Options(JsonNode node) => new(node["accountName"]?.GetValue<string>(),
        node["flowPurpose"]?.GetValue<string>(), node["teamId"]?.GetValue<string>());

    [Fact]
    public void SignInOptionVectors()
    {
        var file = HostedData["signInOptions"]!;
        foreach (var (at, one) in file["valid"]!.AsArray().Index())
        {
            Options(one!).Check();
        }
        foreach (var (at, one) in file["invalid"]!.AsArray().Index())
        {
            Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => Options(one!).Check()).Code);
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

    [Fact]
    public void FromEnvNeedsNoClientIdToCheckTokens()
    {
        var config = ZitadelAuthConfig.FromEnv(new Dictionary<string, string?> { ["ZITADEL_ISSUER"] = "https://a.example" });
        Assert.Null(config.ClientId);
    }

    [Theory]
    [InlineData("ZITADEL_ISSUER", null)]
    [InlineData("ZITADEL_REDIRECT_URL", null)]
    [InlineData("ZITADEL_SECRET", null)]
    [InlineData("ZITADEL_SESSION_IDLE", null)]
    [InlineData("ZITADEL_SESSION_MAX", null)]
    [InlineData("ZITADEL_CLIENT_SECRET", "")]
    [InlineData("ZITADEL_ISSUER", "")]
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
        Assert.Equal("", (plain with { ClientId = "" }).Check().ClientId);
        Support.Field("defaultReturnTo", () => (plain with { DefaultReturnTo = "//evil.example" }).Check());
        Support.Field("leewaySeconds", () => (plain with { Leeway = TimeSpan.FromSeconds(-1) }).Check());
        Support.Field("leewaySeconds", () => (plain with { Leeway = TimeSpan.FromSeconds(301) }).Check());
        Assert.Equal(TimeSpan.FromMinutes(5), (plain with { Leeway = TimeSpan.FromMinutes(5) }).Check().Leeway);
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
