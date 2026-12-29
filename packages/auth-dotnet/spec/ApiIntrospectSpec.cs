using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class ApiIntrospectSpec
{
    private static ZitadelProtectedResource Resource(App app) => app.Auth.Resource(ZitadelResourceUrl.From(App.Api),
        verifier: new ZitadelRemoteVerifier(app.Auth.TokenClient, app.Auth.Dialect));

    private static ValueTask<ZitadelPrincipal> Verify(ZitadelProtectedResource resource, ZitadelAccessToken token) =>
        new(resource.VerifyAsync(token));

    [Fact]
    public async Task RefusesATokenTheServerDoesNotKnow()
    {
        await using var app = await App.StartAsync();
        var resource = Resource(app);
        await Throws(ZitadelErrorCode.TokenInvalid, async () => await Verify(resource, ZitadelAccessToken.From("unknown")));
    }

    [Fact]
    public async Task AcceptsATokenThatTheServerCallsActive()
    {
        await using var app = await App.StartAsync();
        var resource = Resource(app);
        await Verify(resource, await ServiceToken(app));
    }

    [Fact]
    public async Task RefusesAnActiveTokenForAnotherApi()
    {
        await using var app = await App.StartAsync();
        var resource = app.Auth.Resource(ZitadelResourceUrl.From("https://billing.example.com"),
            verifier: new ZitadelRemoteVerifier(app.Auth.TokenClient, app.Auth.Dialect));
        await Throws(ZitadelErrorCode.TokenInvalid, async () => await Verify(resource, await ServiceToken(app)));
    }

    [Fact]
    public async Task Answers503WhenTheServerCannotBeAsked()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        var resource = Resource(app);
        var token = await ServiceToken(app);
        faults.Down = true;
        await Throws(ZitadelErrorCode.ServerUnavailable, async () => await Verify(resource, token));
    }
}
