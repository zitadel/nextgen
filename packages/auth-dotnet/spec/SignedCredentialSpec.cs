
namespace Zitadel.Auth.Spec;

public class SignedCredentialSpec
{
    private static IZitadelTokenSource Source(App app) => app.Auth.Tokens.Service(
        resource: ZitadelResourceUrl.From(App.Api),
        credential: new ZitadelSignedCredential(ZitadelFakes.Signer(), ZitadelClientId.From("test-client")));

    [Fact]
    public async Task AJobProvesItselfWithASignedToken()
    {
        await using var app = await App.StartAsync();
        Assert.NotEmpty((await Source(app).TokenAsync()).Reveal());
    }

    [Fact]
    public async Task ASignedProofThatTheServerRefusesGivesNoToken()
    {
        await using var app = await App.StartAsync(options: new() { Http = new Faults { Refuse = true } });
        await ServiceTokenSpec.RefusedAsync(Source(app));
    }
}
