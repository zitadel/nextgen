
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class AssertionTokenSpec
{
    [Fact]
    public async Task AMachineKeyGetsAToken()
    {
        await using var app = await App.StartAsync();
        var source = app.Auth.Tokens.Assertion("robot", ZitadelFakes.Signer(), [ZitadelScope.From("openid")], ZitadelResourceUrl.From(App.Api));
        Assert.NotEmpty((await source.TokenAsync()).Reveal());
    }

    [Fact]
    public async Task AServerRefusalOfTheAssertionIsPassedOn()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        var source = app.Auth.Tokens.Assertion("robot", ZitadelFakes.Signer());
        faults.Refuse = true;
        var error = await Throws(ZitadelErrorCode.ServerRefused, async () => await source.TokenAsync());
        Assert.Equal("invalid_grant", error.ServerError);
    }

    [Fact]
    public void AFileThatIsNotAKeyIsRefused() =>
        Assert.Equal(ZitadelErrorCode.ConfigInvalid,
            Assert.Throws<ZitadelAuthException>(() => new ZitadelKeyFileSigner("{\"type\":\"serviceaccount\"}")).Code);
}
