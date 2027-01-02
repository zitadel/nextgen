using Microsoft.AspNetCore.WebUtilities;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class LoginSpec
{
    [Fact]
    public async Task LogsAUserWithoutASessionIn()
    {
        await using var app = await App.StartAsync(map: Protect);
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada", "/orders"), (response.StatusCode, body, response.RequestMessage!.RequestUri!.AbsolutePath));
    }

    [Fact]
    public async Task NeverReturnsToAnotherSite()
    {
        await using var app = await App.StartAsync();
        var (response, _) = await app.GetAsync("/auth/login?return_to=https://evil.example.com/");
        Assert.Equal(new Uri(app.Url).Authority, response.RequestMessage!.RequestUri!.Authority);
    }

    [Fact]
    public async Task LogsACommandLineToolIn()
    {
        await using var app = await App.StartAsync();
        using var limit = new CancellationTokenSource(TimeSpan.FromSeconds(30));
        var set = await new ZitadelLoopbackLogin(app.Auth.Login).LoginAsync(address =>
        {
            _ = Task.Run(async () =>
            {
                using var client = new HttpClient();
                await client.GetAsync(address);
            });
            return Task.CompletedTask;
        }, cancellationToken: limit.Token);
        Assert.NotEmpty(set.AccessToken.Reveal());
        Assert.NotEmpty(set.IdToken!.Reveal());
    }

    [Fact]
    public async Task SendsTheBrowserToTheLoginServerWithPKCE()
    {
        await using var app = await App.StartAsync(map: Protect);
        var location = (await app.SendAsync(HttpMethod.Get, "/orders")).Headers.Location!;
        Assert.Equal("S256", QueryHelpers.ParseQuery(location.Query)["code_challenge_method"].ToString());
    }

    [Fact]
    public async Task RefusesACallbackThatNoLoginOfTheBrowserStarted()
    {
        await using var app = await App.StartAsync(map: Protect);
        var path = (await app.CallbackAsync("/orders")).PathAndQuery;
        Assert.Equal(HttpStatusCode.BadRequest, (await app.SendAsync(HttpMethod.Get, path)).StatusCode);
    }

    [Fact]
    public async Task RefusesACallbackThatWasUsedBefore()
    {
        await using var app = await App.StartAsync(map: Protect);
        var path = (await app.CallbackAsync("/orders")).PathAndQuery;
        var cookies = app.Cookies();
        Assert.True((int)(await app.SendAsync(HttpMethod.Get, path, cookies)).StatusCode < 400);
        Assert.Equal(HttpStatusCode.BadRequest, (await app.SendAsync(HttpMethod.Get, path, cookies)).StatusCode);
    }

    [Fact]
    public async Task RefusesALoginThatTheLoginServerRefused()
    {
        await using var app = await App.StartAsync(map: Protect);
        var refused = IssuerSpec.WithQuery(await app.CallbackAsync("/orders"), q =>
        {
            q.Remove("code");
            q.Set("error", "access_denied");
        });
        Assert.Equal(HttpStatusCode.Forbidden, (await app.GetAsync(refused)).Response.StatusCode);
    }

    [Fact]
    public async Task RefusesACookieThatWasChanged()
    {
        await using var app = await App.StartAsync(map: Protect);
        await app.GetAsync("/orders");
        var changed = app.Cookies().Replace("zitadel-session=", "zitadel-session=x");
        Assert.Equal(HttpStatusCode.Found, (await app.SendAsync(HttpMethod.Get, "/orders", changed)).StatusCode);
    }

    [Fact]
    public async Task ACommandLineToolGivesUpWithoutAnAnswer()
    {
        await using var app = await App.StartAsync();
        await app.Auth.ReadyAsync();
        using var limit = new CancellationTokenSource(TimeSpan.FromMilliseconds(500));
        await Throws(ZitadelErrorCode.TryAgain,
            () => new ZitadelLoopbackLogin(app.Auth.Login).LoginAsync(_ => Task.CompletedTask, cancellationToken: limit.Token));
    }
}
