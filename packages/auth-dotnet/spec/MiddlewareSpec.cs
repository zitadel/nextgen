using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class MiddlewareSpec
{
    private static Task<App> Who() => App.StartAsync(map: (web, _, _) =>
        web.MapGet("/who", (HttpContext context) => "user=" + context.GetZitadelSession()?.UserId.Value));

    [Fact]
    public async Task ReachesTheHandlerAsAGuest()
    {
        await using var app = await Who();
        Assert.Equal("user=", (await app.GetAsync("/who")).Body);
    }

    [Fact]
    public async Task GivesTheSessionToTheApplication()
    {
        await using var app = await Who();
        Assert.Equal("user=", (await app.GetAsync("/who")).Body);
        await app.GetAsync("/auth/login");
        Assert.Equal("user=ada", (await app.GetAsync("/who")).Body);
    }

    private sealed class Reads : IZitadelGuard
    {
        public string Name => "reads";

        public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
        {
            await request.Content!.ReadAsStringAsync(cancellationToken);
            return new ZitadelProceed();
        }
    }

    private static Task<App> Echo() => App.StartAsync(map: (web, auth, url) =>
    {
        Protect(web, auth, url);
        web.MapPost("/api", async (HttpRequest request) => await new StreamReader(request.Body).ReadToEndAsync())
            .RequireZitadel(auth.Resource(ZitadelResourceUrl.From(App.Api)).Guard());
        web.MapPost("/signed", async (HttpRequest request) => await new StreamReader(request.Body).ReadToEndAsync())
            .RequireZitadel(new Reads());
    });

    [Fact]
    public async Task AGuardThatReadsTheBodyLeavesItToTheHandler()
    {
        await using var app = await Echo();
        using var client = new HttpClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, app.Url + "/signed") { Content = new StringContent("hello") };
        Assert.Equal("hello", await (await client.SendAsync(request)).Content.ReadAsStringAsync());
    }

    [Fact]
    public async Task GuardsAnApiAndLeavesTheBodyToTheHandler()
    {
        await using var app = await Echo();
        var token = Token((await app.GetAsync("/orders")).Response);
        using var client = new HttpClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, app.Url + "/api") { Content = new StringContent("hello") };
        request.Headers.TryAddWithoutValidation("authorization", $"Bearer {token}");
        Assert.Equal("hello", await (await client.SendAsync(request)).Content.ReadAsStringAsync());
    }

    [Fact]
    public async Task LogsInGivesTheSessionAndLogsOut()
    {
        await using var app = await Who();
        Assert.Equal("user=", (await app.GetAsync("/who")).Body);
        await app.GetAsync("/auth/login");
        Assert.Equal("user=ada", (await app.GetAsync("/who")).Body);
        var response = await app.Stay.PostAsync(app.Url + "/auth/logout", new FormUrlEncodedContent(new Dictionary<string, string>()));
        Assert.Equal(HttpStatusCode.SeeOther, response.StatusCode);
        Assert.DoesNotContain(app.Jar.GetAllCookies().Cast<Cookie>(), cookie => cookie.Name.Contains("session"));
        Assert.Equal("user=", (await app.GetAsync("/who")).Body);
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
