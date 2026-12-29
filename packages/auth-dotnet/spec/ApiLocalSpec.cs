using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class ApiLocalSpec
{
    [Fact]
    public async Task AnApiAcceptsTheTokenOfThisApi()
    {
        await using var app = await App.StartAsync();
        var principal = await app.Auth.Resource(ZitadelResourceUrl.From(App.Api)).VerifyAsync(await ServiceToken(app));
        Assert.Equal(ZitadelPrincipalKind.Service, principal.Kind);
    }

    [Fact]
    public async Task AnApiRefusesATokenInTheAddress()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/api", () => Results.NoContent()).RequireZitadel(auth.Resource(ZitadelResourceUrl.From(App.Api),
                callers: [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service]).Guard()));
        var token = await ServiceToken(app);
        Assert.Equal(HttpStatusCode.Unauthorized, (await app.SendAsync(HttpMethod.Get, $"/api?access_token={token.Reveal()}")).StatusCode);
    }

    [Fact]
    public async Task AnApiRefusesTheTokenOfAnotherApi()
    {
        await using var app = await App.StartAsync();
        var resource = app.Auth.Resource(ZitadelResourceUrl.From("https://billing.example.com"));
        var token = await ServiceToken(app);
        await Throws(ZitadelErrorCode.TokenInvalid, () => resource.VerifyAsync(token));
    }

    [Fact]
    public async Task AnApiRefusesAChangedToken()
    {
        await using var app = await App.StartAsync();
        var resource = app.Auth.Resource(ZitadelResourceUrl.From(App.Api));
        var changed = ZitadelAccessToken.From((await ServiceToken(app)).Reveal() + "x");
        await Throws(ZitadelErrorCode.TokenInvalid, () => resource.VerifyAsync(changed));
    }
}
