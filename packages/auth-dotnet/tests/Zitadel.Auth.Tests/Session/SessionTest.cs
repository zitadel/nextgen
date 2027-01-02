namespace Zitadel.Auth.Tests;

public class SessionTest
{
    private sealed class World
    {
        public ZitadelFakeIssuer Issuer = new();
        public ZitadelSessions Sessions = null!;
        public IReadOnlyList<string> Cookies = [];
        public ZitadelFixedClock Clock => Issuer.Clock;

        public static async Task<World> StartAsync(bool stored = false)
        {
            var world = new World();
            var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
            var lifetime = new ZitadelLifetime(TimeSpan.FromMinutes(10), TimeSpan.FromHours(1));
            var services = new ZitadelServices(world.Issuer, world.Clock);
            var client = new ZitadelTokenClient(_ => Task.FromResult(ZitadelServerMetadata.Parse(
                System.Text.Json.Nodes.JsonNode.Parse($$"""{"issuer":"{{world.Issuer.Issuer}}","token_endpoint":"{{world.Issuer.Issuer}}/token"}""").Element(),
                world.Issuer.Issuer)), new ZitadelPublicCredential(ZitadelClientId.From("c")), services);
            IZitadelUserSessionSource source = stored
                ? new ZitadelStoredSession(sealer, lifetime, new ZitadelMemoryStore(), world.Clock)
                : new ZitadelCookieSession(sealer, lifetime, world.Clock);
            world.Sessions = new(source, new ZitadelTokenRenewer(client, sealer, services), world.Clock, (_, _) => new Uri("https://app.example/auth/login"));
            var session = ZitadelFakes.User(world.Clock);
            world.Cookies = await world.Sessions.SaveAsync(session with
            {
                Tokens = session.Tokens with { ExpiresAt = world.Clock.Now().AddSeconds(10), RefreshToken = ZitadelRefreshToken.From("r") },
            });
            return world;
        }

        public HttpRequestMessage Request(IReadOnlyList<string>? cookies = null) => Support.Get("https://app.example/",
            ("cookie", string.Join("; ", (cookies ?? Cookies).Where(c => !c.Contains("Max-Age=0", StringComparison.Ordinal)).Select(c => c.Split(';')[0]))));
        public Task<ZitadelOpenedSession> OpenAsync() => Sessions.OpenAsync(Request());
        public void Refuse() => Issuer.Answers["/token"] = () => Stub.Json("""{"error":"invalid_grant"}""", 400);
        public int TokenCalls => Issuer.Requests.Count(r => r.Url.AbsolutePath == "/token");
    }

    [Fact]
    public async Task RenewsAnExpiringTokenAndReturnsTheNewCookie()
    {
        var world = await World.StartAsync();
        var opened = await world.OpenAsync();
        Assert.NotEqual("fake-access-token", opened.Session!.AccessToken().Reveal());
        Assert.NotEmpty(opened.Cookies);
    }

    [Theory]
    [InlineData(false)]
    [InlineData(true)]
    public async Task ClearsTheCookieOfAnExpiredSession(bool stored)
    {
        var world = await World.StartAsync(stored);
        world.Clock.Advance(TimeSpan.FromMinutes(11));
        var opened = await world.OpenAsync();
        Assert.Null(opened.Session);
        Assert.Contains(opened.Cookies, c => c.StartsWith("__Host-zitadel-session=; Path=/; Max-Age=0", StringComparison.Ordinal));
    }

    [Fact]
    public async Task KeepsTheSessionWhenTheServerIsDown()
    {
        var down = await World.StartAsync();
        down.Issuer.Answers["/token"] = () => new(System.Net.HttpStatusCode.ServiceUnavailable);
        Assert.Equal("fake-access-token", (await down.OpenAsync()).Session!.AccessToken().Reveal());
        down.Clock.Advance(TimeSpan.FromSeconds(20));
        var later = await down.OpenAsync();
        Support.Code("server_unavailable", () => later.Session!.AccessToken());
    }

    [Theory]
    [InlineData(false)]
    [InlineData(true)]
    public async Task WritesNothingWhenTheServerIsDownForARenewal(bool stored)
    {
        var world = await World.StartAsync(stored);
        world.Issuer.Answers["/token"] = () => new(System.Net.HttpStatusCode.ServiceUnavailable);
        var opened = await world.OpenAsync();
        Assert.Empty(opened.Cookies);
    }

    [Fact]
    public async Task RenewsAStoredSessionOnceForParallelRequestsAndSavesIt()
    {
        var stored = await World.StartAsync(true);
        await Task.WhenAll(stored.OpenAsync(), stored.OpenAsync());
        Assert.Equal(1, stored.TokenCalls);
        Assert.Equal("refresh-1", (await stored.Sessions.LoadAsync(stored.Request()))!.Tokens.RefreshToken!.Reveal());
    }

    [Fact]
    public async Task SavesTheRenewedTokensOfAStoredSessionWhenTheCallerHasLeft()
    {
        var left = await World.StartAsync(true);
        using var aborted = new CancellationTokenSource();
        var open = left.Sessions.OpenAsync(left.Request(), aborted.Token);
        aborted.Cancel();
        try { await open; } catch (OperationCanceledException) { }
        await left.OpenAsync();
        Assert.Equal("refresh-1", (await left.Sessions.LoadAsync(left.Request()))!.Tokens.RefreshToken!.Reveal());
    }

    [Fact]
    public async Task DoesNotRenewOnLoadSoThatNoCookieIsLost()
    {
        var loaded = await World.StartAsync();
        await loaded.Sessions.LoadAsync(loaded.Request(), TestContext.Current.CancellationToken);
        Assert.Empty(loaded.Issuer.Requests);
    }

    [Fact]
    public void DescribesTheCaller()
    {
        var session = ZitadelFakes.User(new ZitadelFixedClock()) with { Amr = ["mfa"], Actor = ZitadelUserId.From("boss") };
        var principal = session.Principal(new ZitadelV4Dialect());
        Assert.Equal(("user-1", "boss"), (principal.Id.Value, principal.Actor?.Value));
        Assert.Equal(["mfa"], principal.Amr);
    }

    [Fact]
    public void GivesTheTokenUntilItExpiresThenTryAgain()
    {
        var clock = new ZitadelFixedClock();
        var one = ZitadelFakes.User(clock);
        Assert.Equal("fake-access-token", one.AccessToken().Reveal());
        clock.Advance(TimeSpan.FromHours(1));
        Support.Code("try_again", () => one.AccessToken());
    }

    [Fact]
    public void NeedsALoginForAResourceThatItHasNoTokenFor() =>
        Support.Code("login_required", () => ZitadelFakes.User().AccessTokenFor(ZitadelResourceUrl.From("https://a")));

    [Fact]
    public async Task EndsAStoredSessionAfterARefusal()
    {
        var world = await World.StartAsync(true);
        world.Refuse();
        await Support.CodeAsync("renewal_refused", () => world.OpenAsync());
        Assert.Null(await world.Sessions.LoadAsync(world.Request(), TestContext.Current.CancellationToken));
    }

    [Theory]
    [InlineData(20, "try_again")]
    [InlineData(90, "login_required")]
    public async Task NeverDeletesTheCookieAfterARefusalSecondsLaterGivesTheCode(int seconds, string code)
    {
        var world = await World.StartAsync();
        world.Refuse();
        world.Clock.Advance(TimeSpan.FromSeconds(seconds));
        var opened = await world.OpenAsync();
        Support.Code(code, () => opened.Session!.AccessToken());
        Assert.Empty(opened.Cookies);
    }

    [Fact]
    public async Task EndsALoginWithoutARefreshTokenWithItsToken()
    {
        var last = await World.StartAsync();
        var session = ZitadelFakes.User(last.Clock);
        var cookies = await last.Sessions.SaveAsync(session with { Tokens = session.Tokens with { ExpiresAt = last.Clock.Now(), RefreshToken = null } }, TestContext.Current.CancellationToken);
        Assert.Null((await last.Sessions.OpenAsync(last.Request(cookies), TestContext.Current.CancellationToken)).Session);
    }

    [Fact]
    public async Task SwitchesOnlyToTheActiveTeamWithoutANewLogin()
    {
        var world = await World.StartAsync();
        var session = ZitadelFakes.User() with { Team = ZitadelTeamId.From("a") };
        Assert.Same(session, await world.Sessions.SwitchTeamAsync(session, ZitadelTeamId.From("a"), TestContext.Current.CancellationToken));
        await Support.CodeAsync("login_required", () => world.Sessions.SwitchTeamAsync(session, ZitadelTeamId.From("b")));
    }

    [Fact]
    public void GivesThePrincipalTheGrantedScopes()
    {
        var session = ZitadelFakes.User(new ZitadelFixedClock());
        session = session with { Tokens = session.Tokens with { Scopes = [ZitadelScope.From("orders:read")] } };
        var principal = session.Principal(new ZitadelV4Dialect());
        Assert.True(principal.HasScope(ZitadelScope.From("orders:read")));
        Assert.False(principal.HasScope(ZitadelScope.From("orders:write")));
    }
}
