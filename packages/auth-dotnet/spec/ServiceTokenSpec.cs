namespace Zitadel.Auth.Spec;

public class ServiceTokenSpec
{
    internal static async Task RefusedAsync(IZitadelTokenSource source)
    {
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(async () => await source.TokenAsync());
        Assert.Contains(error.Code, new[] { ZitadelErrorCode.ServerRefused, ZitadelErrorCode.RenewalRefused });
    }

    [Fact]
    public async Task AJobGetsATokenWithoutAUser()
    {
        await using var app = await App.StartAsync();
        var token = await Spec.ServiceToken(app);
        Assert.NotEmpty(token.Reveal());
        await app.Auth.Tokens.RevokeAsync(token);
    }

    [Fact]
    public async Task AJobWithARefusedCredentialGetsNoToken()
    {
        await using var app = await App.StartAsync(options: new() { Http = new Faults { Refuse = true } });
        await RefusedAsync(app.Auth.Tokens.Service(resource: ZitadelResourceUrl.From(App.Api)));
    }

    [Fact]
    public async Task AJobWhenTheServerIsDownGetsAnUnavailableError()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        faults.Down = true;
        await Spec.Throws(ZitadelErrorCode.ServerUnavailable, async () => await Spec.ServiceToken(app));
    }
}
