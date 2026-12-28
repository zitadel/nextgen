using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class RevokeSpec
{
    [Fact]
    public async Task AJobRevokesItsToken()
    {
        await using var app = await App.StartAsync();
        await app.Auth.Tokens.RevokeAsync(await ServiceToken(app));
    }

    [Fact]
    public async Task ATokenThatCannotBeRevokedIsReported()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        var token = await ServiceToken(app);
        faults.Down = true;
        await Throws(ZitadelErrorCode.ServerUnavailable, () => app.Auth.Tokens.RevokeAsync(token));
    }
}
