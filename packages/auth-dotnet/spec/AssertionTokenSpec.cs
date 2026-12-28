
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
    public void AFileThatIsNotAKeyIsRefused() =>
        Assert.Equal(ZitadelErrorCode.ConfigInvalid,
            Assert.Throws<ZitadelAuthException>(() => new ZitadelKeyFileSigner("{\"type\":\"serviceaccount\"}")).Code);
}
