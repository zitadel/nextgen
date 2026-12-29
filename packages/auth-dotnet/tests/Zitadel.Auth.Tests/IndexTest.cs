using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class IndexTest
{
    private static string Package()
    {
        var at = new DirectoryInfo(AppContext.BaseDirectory);
        while (!File.Exists(Path.Combine(at.FullName, "Zitadel.Auth.slnx"))) at = at.Parent!;
        return at.FullName;
    }

    [Fact]
    public void EveryPublicTypeStartsWithZitadel()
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
    public void SkillHasNoDeeperHeadings() =>
        Assert.DoesNotContain("\n###", "\n" + File.ReadAllText(Path.Combine(Package(), "SKILL.md")), StringComparison.Ordinal);
}
