using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;

namespace Zitadel.Auth.Spec;

public class MiddlewareSpec
{
    private static Task<App> Who() => App.StartAsync(map: (web, _, _) =>
        web.MapGet("/who", (HttpContext context) => "user=" + context.GetZitadelSession()?.UserId.Value));

    [Fact]
    public async Task TheMiddlewareKeepsTheSessionOfARequest()
    {
        await using var app = await Who();
        Assert.Equal("user=", (await app.GetAsync("/who")).Body);
        await app.GetAsync("/auth/login");
        Assert.Equal("user=ada", (await app.GetAsync("/who")).Body);
    }

    [Fact]
    public async Task TheMiddlewareTreatsAChangedCookieAsAGuest()
    {
        await using var app = await Who();
        await app.GetAsync("/auth/login");
        foreach (Cookie cookie in app.Jar.GetAllCookies()) cookie.Value = "x" + cookie.Value;
        Assert.Equal("user=", (await app.GetAsync("/who")).Body);
    }
}
