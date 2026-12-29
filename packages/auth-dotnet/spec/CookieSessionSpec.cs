using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class CookieSessionSpec
{
    [Fact]
    public async Task AnExpiringTokenIsRenewed()
    {
        await using var app = await App.StartAsync("short", map: Protect);
        var (first, _) = await app.GetAsync("/orders");
        var (second, body) = await app.GetAsync("/orders");
        Assert.Equal("ada", body);
        Assert.NotEmpty(Token(second));
        Assert.NotEqual(Token(first), Token(second));
    }

    [Fact]
    public async Task AStoredSessionKeepsTheTokensOnTheServer()
    {
        await using var app = await App.StartAsync(options: new() { SessionSource = App.Stored() }, map: Protect);
        await app.GetAsync("/orders");
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        var cookie = Assert.Single(app.Jar.GetAllCookies(), c => c.Name == "zitadel-session");
        Assert.True(cookie.Value.Length <= 200, cookie.Value);
    }

    [Fact]
    public async Task AChangedCookieIsNotASession()
    {
        await using var app = await App.StartAsync(map: Protect);
        await app.GetAsync("/orders");
        var changed = app.Cookies().Replace("zitadel-session=", "zitadel-session=x");
        Assert.Equal(HttpStatusCode.Found, (await app.SendAsync(HttpMethod.Get, "/orders", changed)).StatusCode);
    }

    [Fact]
    public async Task AnIdleSessionEnds()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        await using var app = await App.StartAsync(options: new() { Clock = clock }, map: Protect);
        await app.GetAsync("/orders");
        clock.Advance(TimeSpan.FromHours(48));
        Assert.Equal(HttpStatusCode.Found, (await app.SendAsync(HttpMethod.Get, "/orders", app.Cookies())).StatusCode);
    }

    [Fact]
    public async Task ASessionEndsAtItsMaximumLifeEvenWhenItIsUsed()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        var source = new ZitadelCookieSession(new ZitadelSealer([ZitadelSecret.From(App.Seal)]), new(TimeSpan.FromMinutes(10), TimeSpan.FromMinutes(25)), clock, secure: false);
        await using var app = await App.StartAsync(options: new() { Clock = clock, SessionSource = source }, map: Protect);
        await app.GetAsync("/orders");
        clock.Advance(TimeSpan.FromMinutes(8));
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        clock.Advance(TimeSpan.FromMinutes(8));
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        clock.Advance(TimeSpan.FromMinutes(8));
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        clock.Advance(TimeSpan.FromMinutes(5));
        Assert.Equal(HttpStatusCode.Found, (await app.SendAsync(HttpMethod.Get, "/orders", app.Cookies())).StatusCode);
    }
}
