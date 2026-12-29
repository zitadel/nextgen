using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class LoopbackTest
{
    private static (ZitadelFakeIssuer, ZitadelLoopbackLogin) Tool()
    {
        var issuer = new ZitadelFakeIssuer();
        // A tool has no redirect address and no secrets.
        var auth = new ZitadelAuth(new ZitadelAuthConfig { Issuer = issuer.Issuer, ClientId = issuer.ClientId }, issuer.Options());
        return (issuer, new ZitadelLoopbackLogin(auth.Login));
    }

    [Fact]
    public async Task GetsTheTokensThroughTheCallbackOnTheLoopbackAddress()
    {
        var (issuer, tool) = Tool();
        using var browser = new HttpClient();
        var statuses = new List<int>();
        Task? browsing = null;
        var tokens = await tool.LoginAsync(async address =>
        {
            var query = Query.Parse(address.Query);
            issuer.Nonce = query.Get("nonce");
            // The browser answers while the tool waits.
            browsing = Task.Run(async () =>
            {
                foreach (var state in new[] { "other", query.Get("state")! })
                {
                    using var response = await browser.GetAsync($"{query.Get("redirect_uri")}?code=c&state={state}");
                    statuses.Add((int)response.StatusCode);
                }
            });
            await Task.CompletedTask;
        }, cancellationToken: TestContext.Current.CancellationToken);
        await browsing!;
        Assert.Equal([404, 200], statuses);
        Assert.NotNull(tokens.RefreshToken);
    }

    [Fact]
    public async Task GivesTryAgainWhenTheWaitEnds()
    {
        using var limit = new CancellationTokenSource(TimeSpan.FromMilliseconds(50));
        await Support.CodeAsync("try_again", () => Tool().Item2.LoginAsync(_ => Task.CompletedTask, cancellationToken: limit.Token));
    }

    [Fact]
    public async Task GivesLoginRefusedWhenTheBrowserCannotBeOpened() =>
        await Support.CodeAsync("login_refused", () => Tool().Item2.LoginAsync(_ => throw new InvalidOperationException("no browser")));
}
