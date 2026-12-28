using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class ApiLocalSpec
{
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
