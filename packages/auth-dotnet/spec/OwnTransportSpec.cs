using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class OwnTransportSpec
{
    [Fact]
    public async Task EveryCallUsesTheTransportOfTheApplication()
    {
        var transport = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = transport });
        await app.Auth.ReadyAsync();
        Assert.NotEqual(0, transport.Calls);
    }

    [Fact]
    public async Task ACallThatTheTransportCannotMakeFails()
    {
        await using var app = await App.StartAsync(options: new() { Http = new Faults { Down = true } });
        await Throws(ZitadelErrorCode.ServerUnavailable, () => app.Auth.ReadyAsync());
    }
}
