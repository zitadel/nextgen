using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class DiscoverySpec
{
    [Fact]
    public async Task FindsTheEndpointsOfTheServer()
    {
        await using var app = await App.StartAsync();
        Assert.Equal($"{MockServer.Address}/zitadel/token", (await app.Auth.MetadataAsync()).TokenEndpoint);
    }

    [Fact]
    public async Task ReadsTheDocumentAgainAfterAnOutage()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        faults.Down = true;
        await Throws(ZitadelErrorCode.ServerUnavailable, () => app.Auth.MetadataAsync());
        faults.Down = false;
        Assert.Equal($"{MockServer.Address}/zitadel/token", (await app.Auth.MetadataAsync()).TokenEndpoint);
    }

    [Fact]
    public async Task FailsEarlyForAnAddressWithoutAServer()
    {
        var auth = new ZitadelAuth(new() { Issuer = "http://127.0.0.1:1", ClientId = "test-client" });
        await Throws(ZitadelErrorCode.ServerUnavailable, () => auth.ReadyAsync());
    }

    [Fact]
    public async Task ReadsTheDocumentOnce()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        await app.Auth.MetadataAsync();
        await app.Auth.MetadataAsync();
        Assert.Equal(1, faults.Discoveries);
    }
}
