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
    public async Task ALoginThatIsWeakerThanAskedIsRefused()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) => web.MapGet("/start", async (HttpContext context) =>
        {
            var redirect = await auth.Login.StartAsync(new() { Assurance = new ZitadelAssurance(Mfa: true) });
            foreach (var cookie in redirect.Cookies) context.Response.Headers.Append("set-cookie", cookie);
            return Results.Redirect(redirect.Location.OriginalString);
        }));
        Assert.True((int)(await app.GetAsync("/start")).Response.StatusCode >= 400);
    }
}
