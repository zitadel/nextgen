using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class RefreshSpec
{
    /// <summary>A login whose access token is due for a renewal, or one that lasts an hour with the zitadel issuer.</summary>
    private static async Task<(App, Faults)> LoggedIn(ZitadelAuthOptions? options = null, string issuer = "short")
    {
        var faults = new Faults();
        var app = await App.StartAsync(issuer, (options ?? new()) with { Http = faults }, Protect);
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        return (app, faults);
    }

    private static async Task<HttpStatusCode> Orders(App app, string cookies) =>
        (await app.SendAsync(HttpMethod.Get, "/orders", cookies)).StatusCode;

    [Fact]
    public async Task RenewsATokenThatIsDue()
    {
        var (app, faults) = await LoggedIn();
        await using var _ = app;
        faults.Renewals = 0;
        Assert.Equal((HttpStatusCode.OK, 1), (await Orders(app, app.Cookies()), faults.Renewals));
    }

    [Fact]
    public async Task KeepsATokenThatIsNotDue()
    {
        var (app, faults) = await LoggedIn(issuer: "zitadel");
        await using var _ = app;
        faults.Renewals = 0;
        Assert.Equal((HttpStatusCode.OK, 0), (await Orders(app, app.Cookies()), faults.Renewals));
    }

    [Fact]
    public async Task RenewsOnceForParallelRequests()
    {
        var (app, faults) = await LoggedIn();
        await using var _ = app;
        var old = app.Cookies();
        faults.Renewals = 0;
        var statuses = await Task.WhenAll(Enumerable.Range(0, 5).Select(x => Orders(app, old)));
        Assert.All(statuses, status => Assert.Equal(HttpStatusCode.OK, status));
        Assert.Equal(1, faults.Renewals);
    }

    [Fact]
    public async Task ARefusedRenewalEndsAStoredSession()
    {
        var (app, faults) = await LoggedIn(new() { SessionSource = App.Stored() });
        await using var _ = app;
        faults.Refuse = true;
        Assert.Equal(HttpStatusCode.Found, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task KeepsACookieSessionWhileItsRefusedTokenStillLasts()
    {
        var (app, faults) = await LoggedIn();
        await using var _ = app;
        faults.Refuse = true;
        Assert.Equal(HttpStatusCode.OK, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task EndsACookieSessionThatCannotBeRenewedAMinuteAfterItsTokenExpired()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        var (app, faults) = await LoggedIn(new() { Clock = clock });
        await using var _ = app;
        faults.Refuse = true;
        clock.Advance(TimeSpan.FromMinutes(2));
        Assert.Equal(HttpStatusCode.Found, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task Answers503DuringAnOutageAfterTheTokenExpired()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        var (app, faults) = await LoggedIn(new() { Clock = clock });
        await using var _ = app;
        clock.Advance(TimeSpan.FromMinutes(2));
        faults.Down = true;
        Assert.Equal(HttpStatusCode.ServiceUnavailable, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task AsksToTryAgainInTheMinuteAfterARefusedTokenExpired()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        var (app, faults) = await LoggedIn(new() { Clock = clock });
        await using var _ = app;
        clock.Advance(TimeSpan.FromSeconds(30));
        faults.Refuse = true;
        Assert.Equal(HttpStatusCode.ServiceUnavailable, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task KeepsTheSessionWhenTheServerCannotBeReached()
    {
        var (app, faults) = await LoggedIn();
        await using var _ = app;
        faults.Down = true;
        Assert.Equal(HttpStatusCode.OK, await Orders(app, app.Cookies()));
        faults.Down = false;
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
    }
}
