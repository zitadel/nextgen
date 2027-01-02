using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class CookieRenewalSpec
{
    [Fact]
    public async Task WritesTheRenewedTokensBackToTheCookie()
    {
        await using var app = await App.StartAsync("short", map: Protect);
        await app.GetAsync("/orders");
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
        Assert.True(response.Headers.Contains("set-cookie"));
    }

    [Fact]
    public async Task TheUserStaysLoggedInAfterTheAccessTokenExpired()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        await using var app = await App.StartAsync("short", new() { Clock = clock }, Protect);
        await app.GetAsync("/orders");
        clock.Advance(TimeSpan.FromSeconds(25));
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
    }
}
