using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class RefreshSpec
{
    /// <summary>A login whose access token is due for a renewal.</summary>
    private static async Task<(App, Faults)> Expiring(ZitadelAuthOptions? options = null)
    {
        var faults = new Faults();
        var app = await App.StartAsync("short", (options ?? new()) with { Http = faults }, Protect);
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        return (app, faults);
    }

    private static async Task<HttpStatusCode> Orders(App app, string cookies) =>
        (await app.SendAsync(HttpMethod.Get, "/orders", cookies)).StatusCode;

    [Fact]
    public async Task RequestsAtTheSameTimeRenewOnce()
    {
        var (app, faults) = await Expiring();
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
        var (app, faults) = await Expiring(new() { SessionSource = App.Stored() });
        await using var _ = app;
        faults.Refuse = true;
        Assert.Equal(HttpStatusCode.Found, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task ARefusedRenewalKeepsACookieSessionWhileItsTokenLasts()
    {
        var (app, faults) = await Expiring();
        await using var _ = app;
        faults.Refuse = true;
        Assert.Equal(HttpStatusCode.OK, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task ARefusedRenewalEndsACookieSessionAfterItsTokenExpired()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        var (app, faults) = await Expiring(new() { Clock = clock });
        await using var _ = app;
        faults.Refuse = true;
        clock.Advance(TimeSpan.FromMinutes(2));
        Assert.Equal(HttpStatusCode.Found, await Orders(app, app.Cookies()));
    }

    [Fact]
    public async Task AServerOutageKeepsTheSession()
    {
        var (app, faults) = await Expiring();
        await using var _ = app;
        faults.Down = true;
        Assert.Equal(HttpStatusCode.OK, await Orders(app, app.Cookies()));
        faults.Down = false;
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
    }
}
