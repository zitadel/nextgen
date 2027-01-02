namespace Zitadel.Auth.Tests;

public class FakesTest
{
    private static async Task<ZitadelUserSession?> SessionOfAsync(ZitadelFakeUser user, string path = "/")
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        return await auth.Sessions.LoadAsync(await user.RequestAsync(HttpMethod.Get, path, issuer.Clock));
    }

    [Fact]
    public async Task ClockAndRandom()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.UnixEpoch);
        clock.Advance(TimeSpan.FromSeconds(5));
        Assert.Equal(5, clock.Now().ToUnixTimeSeconds());
        await ScriptedTransportFailsAsAsked();
        var bytes = new byte[3];
        new ZitadelFixedRandom([1, 2]).Fill(bytes);
        Assert.Equal([1, 2, 1], bytes);
    }

    [Fact]
    public async Task FakeUserIsInTheContextOfItsRequest()
    {
        var session = (await SessionOfAsync(ZitadelFakeUser.Named("ada").InTeam(ZitadelTeamId.From("acme")).WithMfa()))!;
        Assert.Equal(("ada", "acme"), (session.UserId.Value, session.Team!.Value.Value));
        Assert.Equal(["mfa"], session.Principal(new ZitadelV4Dialect()).Amr);
    }

    [Fact]
    public async Task FakeUserRequest()
    {
        Assert.Equal("fake-access-token", ZitadelFakes.User().AccessToken().Reveal());
        Assert.False(ZitadelJwt.LooksLike(ZitadelFakes.OpaqueToken().Reveal()));
        var ada = ZitadelFakeUser.Named("ada").WithRole(ZitadelRole.From("admin")).WithScope(ZitadelScope.From("s"));
        Assert.Equal("ada", (await SessionOfAsync(ada.InTeam(ZitadelTeamId.From("t"))))!.UserId.Value);
        var issuer = new ZitadelFakeIssuer();
        var claims = ada.AsService().Claims();
        claims["aud"] = new System.Text.Json.Nodes.JsonArray("a");
        var token = ZitadelJwt.Peek(await issuer.TokenAsync(claims));
        Assert.Equal(("ada", "ada", "s", "a"), (token.String("sub"), token.String("client_id"), token.String("scope"), token.Strings("aud").Single()));
        var strong = (await SessionOfAsync(ZitadelFakeUser.Named("ada").WithMfa(), "/x"))!;
        Assert.Equal("ada", strong.UserId.Value);
        Assert.Equal(["mfa"], strong.Claims.Strings("amr"));
    }

    [Fact]
    public async Task AServiceIsAPrincipalWithoutASession()
    {
        var service = ZitadelFakeUser.Named("robot").AsService().InTeam(ZitadelTeamId.From("team-1"))
            .WithRole(ZitadelRole.From("admin")).WithScope(ZitadelScope.From("orders:read"));
        Assert.Null(service.Claims()["auth_time"]);
        var token = ZitadelJwt.Peek(await new ZitadelFakeIssuer().TokenAsync(service.Claims()));
        var principal = new ZitadelV4Dialect().Principal(token);
        Assert.Equal((ZitadelPrincipalKind.Service, "robot"), (principal.Kind, principal.Id.Value));
        Assert.True(principal.HasScope(ZitadelScope.From("orders:read")));
        Assert.True(principal.Holds(ZitadelRole.From("admin")));
        Assert.Null(service.Claims()["sid"]);
    }

    [Fact]
    public void FixedClockMovesOnlyOnAdvance()
    {
        var clock = new ZitadelFixedClock(DateTimeOffset.FromUnixTimeSeconds(10));
        var first = clock.Now();
        clock.Advance(TimeSpan.FromSeconds(60));
        Assert.Equal((10, 70), (first.ToUnixTimeSeconds(), clock.Now().ToUnixTimeSeconds()));
    }

    [Fact]
    public void FixedRandomRepeats()
    {
        var bytes = new byte[5];
        new ZitadelFixedRandom([1, 2]).Fill(bytes);
        Assert.Equal([1, 2, 1, 2, 1], bytes);
    }

    [Fact]
    public async Task ScriptedTransportFailsAsAsked()
    {
        var transport = new ZitadelScriptedTransport(new Stub(_ => Task.FromResult(new HttpResponseMessage())));
        using var client = new HttpClient(transport);
        transport.FailNext(1);
        await Assert.ThrowsAnyAsync<Exception>(() => client.GetAsync("https://a.example"));
        Assert.NotNull(await client.GetAsync("https://a.example"));
    }
}
