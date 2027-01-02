namespace Zitadel.Auth.Spec;

public class ServiceTokenSpec
{
    internal static async Task RefusedAsync(IZitadelTokenSource source)
    {
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(async () => await source.TokenAsync());
        Assert.Contains(error.Code, new[] { ZitadelErrorCode.ServerRefused, ZitadelErrorCode.RenewalRefused });
    }

    [Fact]
    public async Task GetsATokenWithoutAUserAndCanRevokeIt()
    {
        await using var app = await App.StartAsync();
        var token = await Spec.ServiceToken(app);
        Assert.NotEmpty(token.Reveal());
        await app.Auth.Tokens.RevokeAsync(token);
    }

    [Fact]
    public async Task PassesOnTheRefusalOfAClientThatProvesNothing()
    {
        await using var app = await App.StartAsync(options: new() { Http = new Faults { Refuse = true } });
        await RefusedAsync(app.Auth.Tokens.Service(resource: ZitadelResourceUrl.From(App.Api)));
    }

    [Fact]
    public async Task ReusesTheTokenWhileItLasts()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        await Spec.ServiceToken(app);
        await Spec.ServiceToken(app);
        Assert.Equal(1, faults.Tokens);
    }

    [Fact]
    public async Task GetsANewTokenBeforeTheOldOneExpires()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UtcNow);
        var faults = new Faults();
        await using var app = await App.StartAsync("short", new() { Http = faults, Clock = clock });
        await Spec.ServiceToken(app);
        clock.Advance(TimeSpan.FromSeconds(280));
        await Spec.ServiceToken(app);
        Assert.Equal(2, faults.Tokens);
    }

    [Fact]
    public async Task FailsWhenTheServerCannotBeReached()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults });
        faults.Down = true;
        await Spec.Throws(ZitadelErrorCode.ServerUnavailable, async () => await Spec.ServiceToken(app));
    }
}
