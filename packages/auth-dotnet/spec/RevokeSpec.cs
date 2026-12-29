using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class RevokeSpec
{
    [Fact]
    public async Task TellsTheServerToDropTheToken()
    {
        await using var app = await App.StartAsync();
        await app.Auth.Tokens.RevokeAsync(await ServiceToken(app));
    }

    [Fact]
    public async Task FailsWhenTheServerRefusesToRevoke()
    {
        var faults = new Faults { RevokeAnswer = HttpStatusCode.BadRequest };
        await using var app = await App.StartAsync(options: new() { Http = faults });
        var token = await ServiceToken(app);
        await Throws(ZitadelErrorCode.ServerRefused, () => app.Auth.Tokens.RevokeAsync(token));
    }

    [Fact]
    public async Task RevokesTheTokensAtTheLogoutRoute()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults }, map: Protect);
        await app.GetAsync("/orders");
        await app.Stay.PostAsync(app.Url + "/auth/logout", new FormUrlEncodedContent(new Dictionary<string, string>()));
        Assert.True(faults.Revocations > 0);
    }

    [Fact]
    public async Task EndsTheSessionAlthoughTheTokenCouldNotBeRevoked()
    {
        var faults = new Faults { RevokeAnswer = HttpStatusCode.ServiceUnavailable };
        await using var app = await App.StartAsync(options: new() { Http = faults }, map: Protect);
        await app.GetAsync("/orders");
        await app.Stay.PostAsync(app.Url + "/auth/logout", new FormUrlEncodedContent(new Dictionary<string, string>()));
        Assert.Equal(HttpStatusCode.Found, (await app.GetAsync("/orders", app.Stay)).Response.StatusCode);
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
