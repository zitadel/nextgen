using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class DiscoverySpec
{
    [Fact]
    public async Task TheServerIsDiscovered()
    {
        await using var app = await App.StartAsync();
        Assert.Equal($"{MockServer.Address}/zitadel/token", (await app.Auth.MetadataAsync()).TokenEndpoint);
    }

    [Fact]
    public async Task AServerThatDoesNotAnswerIsNotReady()
    {
        var auth = new ZitadelAuth(new() { Issuer = "http://127.0.0.1:1", ClientId = "test-client" });
        await Throws(ZitadelErrorCode.ServerUnavailable, () => auth.ReadyAsync());
    }
}
