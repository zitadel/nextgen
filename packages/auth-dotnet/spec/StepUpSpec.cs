using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class StepUpSpec
{
    [Fact]
    public async Task ARiskyActionAsksForAStrongerLogin()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/pay", Whoami).RequireZitadel(auth.Guards.StepUp(new ZitadelAssurance(Mfa: true))));
        await app.GetAsync("/auth/login");
        var (response, _) = await app.GetAsync("/pay", app.Stay);
        Assert.Equal(HttpStatusCode.Found, response.StatusCode);
        Assert.Contains("acr_values=mfa", response.Headers.Location!.OriginalString);
    }

    [Fact]
    public async Task RefusesAPasswordLoginWhereTwoFactorsAreAsked()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) => web.MapGet("/start", async (HttpContext context) =>
        {
            var redirect = await auth.Login.StartAsync(new() { Assurance = new ZitadelAssurance(Mfa: true) });
            foreach (var cookie in redirect.Cookies) context.Response.Headers.Append("set-cookie", cookie);
            return Results.Redirect(redirect.Location.OriginalString);
        }));
        Assert.True((int)(await app.GetAsync("/start")).Response.StatusCode >= 400);
    }

    [Fact]
    public async Task LetsAFreshEnoughLoginIn()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/safe", Whoami).RequireZitadel(auth.Guards.StepUp(new ZitadelAssurance(MaxAgeSeconds: 600))));
        Assert.Equal(HttpStatusCode.OK, (await app.GetAsync("/safe")).Response.StatusCode);
    }

    [Fact]
    public async Task SendsALoginThatIsTooOldToTheLoginPage()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        await using var app = await App.StartAsync(options: new() { Clock = clock }, map: (web, auth, _) =>
        {
            web.MapGet("/safe", Whoami).RequireZitadel(auth.Guards.StepUp(new ZitadelAssurance(MaxAgeSeconds: 60)));
            web.MapGet("/", Whoami).RequireZitadel(auth.Guards.Login());
        });
        await app.GetAsync("/");
        clock.Advance(TimeSpan.FromSeconds(180));
        var (response, _) = await app.GetAsync("/safe", app.Stay);
        Assert.Contains("max_age=60", response.Headers.Location!.OriginalString);
    }

    [Fact]
    public async Task AsksAnApiCallerForAStrongerLogin()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/api", () => Results.NoContent()).RequireZitadel(auth.Guards.StepUp(new ZitadelAssurance(Mfa: true),
                auth.Resource(ZitadelResourceUrl.From(App.Api)).Guard())));
        using var client = new HttpClient();
        using var request = new HttpRequestMessage(HttpMethod.Get, app.Url + "/api");
        request.Headers.TryAddWithoutValidation("authorization", $"Bearer {(await ServiceToken(app)).Reveal()}");
        var response = await client.SendAsync(request);
        Assert.Contains("insufficient_user_authentication", string.Join(",", response.Headers.GetValues("www-authenticate")));
    }
}
