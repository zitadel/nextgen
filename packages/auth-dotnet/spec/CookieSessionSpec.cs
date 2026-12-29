using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class CookieSessionSpec
{
    [Fact]
    public async Task RenewsAnExpiringToken()
    {
        await using var app = await App.StartAsync("short", map: Protect);
        var (first, _) = await app.GetAsync("/orders");
        var (second, body) = await app.GetAsync("/orders");
        Assert.Equal("ada", body);
        Assert.NotEmpty(Token(second));
        Assert.NotEqual(Token(first), Token(second));
    }

    [Fact]
    public async Task KeepsTheTokensOfAStoredSessionOnTheServer()
    {
        await using var app = await App.StartAsync(options: new() { SessionSource = App.Stored() }, map: Protect);
        await app.GetAsync("/orders");
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        var cookie = Assert.Single(app.Jar.GetAllCookies(), c => c.Name == "zitadel-session");
        Assert.True(cookie.Value.Length <= 200, cookie.Value);
    }

    [Fact]
    public async Task EndsAfterTheIdleLimit()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        await using var app = await App.StartAsync(options: new() { Clock = clock }, map: Protect);
        await app.GetAsync("/orders");
        clock.Advance(TimeSpan.FromHours(48));
        Assert.Equal(HttpStatusCode.Found, (await app.SendAsync(HttpMethod.Get, "/orders", app.Cookies())).StatusCode);
    }

    [Fact]
    public async Task EndsAfterItsMaximumLifeAlthoughItWasUsed()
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
        var ended = await app.SendAsync(HttpMethod.Get, "/orders", app.Cookies());
        Assert.Equal(HttpStatusCode.Found, ended.StatusCode);
        Assert.Contains(ended.Headers.GetValues("set-cookie"), c => c.StartsWith("zitadel-session=; Path=/; Max-Age=0", StringComparison.Ordinal));
    }
}
