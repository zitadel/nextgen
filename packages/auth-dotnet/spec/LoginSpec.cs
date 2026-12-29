using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class LoginSpec
{
    [Fact]
    public async Task AUserWithoutASessionLogsIn()
    {
        await using var app = await App.StartAsync(map: Protect);
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada", "/orders"), (response.StatusCode, body, response.RequestMessage!.RequestUri!.AbsolutePath));
    }

    [Fact]
    public async Task ALoginNeverReturnsToAnotherSite()
    {
        await using var app = await App.StartAsync();
        var (response, _) = await app.GetAsync("/auth/login?return_to=https://evil.example.com/");
        Assert.Equal(new Uri(app.Url).Authority, response.RequestMessage!.RequestUri!.Authority);
    }

    [Fact]
    public async Task ACommandLineToolLogsIn()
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
    public async Task ACallbackWorksOnceAndOnlyForTheBrowserThatStarted()
    {
        await using var app = await App.StartAsync(map: Protect);
        var path = (await app.CallbackAsync("/orders")).PathAndQuery;
        var cookies = app.Cookies();
        Assert.Equal(HttpStatusCode.BadRequest, (await app.SendAsync(HttpMethod.Get, path)).StatusCode);
        Assert.True((int)(await app.SendAsync(HttpMethod.Get, path, cookies)).StatusCode < 400);
        // The server takes a code once; the browser no longer holds the attempt either.
        Assert.Equal(HttpStatusCode.BadRequest, (await app.SendAsync(HttpMethod.Get, path, cookies)).StatusCode);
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
