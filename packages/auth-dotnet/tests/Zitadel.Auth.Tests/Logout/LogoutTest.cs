namespace Zitadel.Auth.Tests;

public class LogoutTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("logout", "cases");

    [Theory, MemberData(nameof(Cases))]
    public async Task LogoutVectors(int index, string name)
    {
        var file = Vectors.Load("logout");
        var one = file["cases"]![index]!;
        var clock = Vectors.Clock(file["now"]!.GetValue<long>());
        var issuer = file["issuer"].Text();
        var metadata = $$"""{"issuer":"{{issuer}}","authorization_endpoint":"{{issuer}}/authorize","token_endpoint":"{{issuer}}/token","jwks_uri":"{{issuer}}/keys"}""";
        var secret = ZitadelSecret.From(new string('s', 32));
        var lifetime = new ZitadelLifetime(TimeSpan.FromHours(1), TimeSpan.FromHours(1));
        var auth = new ZitadelAuth(new()
        {
            Issuer = issuer,
            ClientId = file["clientId"].Text(),
            RedirectUrl = "https://app.example.com/auth/callback",
            Secrets = [secret],
            Lifetime = lifetime,
        }, new()
        {
            Clock = clock,
            Http = new Stub(r => Task.FromResult(Stub.Json(r.RequestUri!.AbsolutePath.EndsWith("/keys", StringComparison.Ordinal) ? file["jwks"]!.ToJsonString() : metadata))),
            SessionSource = new ZitadelStoredSession(new ZitadelSealer([secret]), lifetime, new ZitadelMemoryStore(), clock: clock),
        });
        var request = new HttpRequestMessage(HttpMethod.Post, "https://app.example.com/auth/backchannel-logout")
        {
            Content = new FormUrlEncodedContent([new("logout_token", one["token"].Text())]),
        };
        using var response = await auth.Logout.BackChannel().ReceiveAsync(request, TestContext.Current.CancellationToken);
        Assert.True(one["accepted"]!.GetValue<bool>() == ((int)response.StatusCode == 200), $"{name}: {(int)response.StatusCode}");
        Ran.Case("logout", "cases", index);
    }

    private static readonly ZitadelLifetime Lasting = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));

    private sealed class FlakyStore : IZitadelUserSessionStore, IZitadelSessionIndex
    {
        private readonly ZitadelMemoryStore _store = new();
        public bool Fail;
        public Task CreateAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) => _store.CreateAsync(record, cancellationToken);
        public Task<ZitadelUserSessionRecord?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) => _store.ReadAsync(id, cancellationToken);
        public Task<bool> UpdateIfPresentAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) => _store.UpdateIfPresentAsync(record, cancellationToken);
        public Task DeleteAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) => _store.DeleteAsync(id, cancellationToken);
        public Task DeleteByUserAsync(ZitadelUserId id, CancellationToken cancellationToken = default) => _store.DeleteByUserAsync(id, cancellationToken);
        public Task DeleteByServerSessionAsync(ZitadelServerSessionId id, CancellationToken cancellationToken = default)
        {
            if (!Fail) return _store.DeleteByServerSessionAsync(id, cancellationToken);
            Fail = false;
            throw new InvalidOperationException("down");
        }
    }

    private sealed class World
    {
        public ZitadelFakeIssuer Issuer = new();
        public FlakyStore Store = new();
        public ZitadelStoredSession Source;
        public ZitadelAuth Auth;
        public ZitadelUserSession Session = null!;
        public string Cookie = "";

        public static async Task<World> StartAsync()
        {
            var world = new World();
            var config = world.Issuer.Config();
            world.Source = new(new ZitadelSealer(config.Secrets!), Lasting, world.Store, world.Issuer.Clock);
            world.Auth = new(config, world.Issuer.Options() with { SessionSource = world.Source });
            world.Session = ZitadelFakes.User(world.Issuer.Clock) with
            {
                ServerSessionId = ZitadelServerSessionId.From("server-session-1"),
                Tokens = new ZitadelTokenSet(ZitadelAccessToken.From("fake-access-token")) { IdToken = ZitadelIdToken.From("id-token") },
            };
            world.Cookie = (await world.Source.SaveAsync(world.Session))[0].Split(';')[0];
            return world;
        }

        private World()
        {
            Source = null!;
            Auth = null!;
        }

        public HttpRequestMessage Request => Support.Get("/logout", ("cookie", Cookie));
        public async Task<bool> StoredAsync() => await Store.ReadAsync(Session.Id) is not null;

        public async Task<int> PostAsync(System.Text.Json.Nodes.JsonObject? claims = null, string type = "JWT")
        {
            var all = new System.Text.Json.Nodes.JsonObject
            {
                ["aud"] = Issuer.ClientId,
                ["sid"] = "server-session-1",
                ["jti"] = "1",
                ["auth_time"] = null,
                ["events"] = new System.Text.Json.Nodes.JsonObject { ["http://schemas.openid.net/event/backchannel-logout"] = new System.Text.Json.Nodes.JsonObject() },
            };
            foreach (var (name, value) in claims ?? []) all[name] = value?.DeepClone();
            return await SendAsync(await Issuer.TokenAsync(all, type));
        }

        public async Task<int> SendAsync(string token)
        {
            var request = Support.Request("/auth/backchannel-logout", HttpMethod.Post);
            request.Content = new FormUrlEncodedContent([new("logout_token", token)]);
            using var response = await Auth.Logout.BackChannel().ReceiveAsync(request);
            return (int)response.StatusCode;
        }
    }

    private static async Task<string> FinishAsync(World world, ZitadelRedirect redirect)
    {
        var state = Query.Parse(redirect.Location.Query).Get("state");
        var back = Support.Get($"/auth/logout/callback?state={state}", ("cookie", redirect.Cookies[1].Split(';')[0]));
        return (await world.Auth.Logout.FinishAsync(back)).Location.OriginalString;
    }

    [Fact]
    public async Task StartAndFinish()
    {
        var down = await World.StartAsync();
        down.Issuer.Answers["/.well-known/openid-configuration"] = () => new(System.Net.HttpStatusCode.InternalServerError);
        var local = await down.Auth.Logout.StartAsync(down.Request, new("/bye"), TestContext.Current.CancellationToken);
        Assert.Equal("/bye", local.Location.OriginalString);
        Assert.Contains("Max-Age=0", local.Cookies[0], StringComparison.Ordinal);

        var world = await World.StartAsync();
        var redirect = await world.Auth.Logout.StartAsync(world.Request, new("/bye"), TestContext.Current.CancellationToken);
        Assert.Equal("/logout", redirect.Location.AbsolutePath);
        Assert.Equal("https://app.example.com/auth/logout/callback", Query.Parse(redirect.Location.Query).Get("post_logout_redirect_uri"));
        Assert.False(await world.StoredAsync());
        Assert.Contains("Max-Age=0", redirect.Cookies[0], StringComparison.Ordinal);
        Assert.Equal("/bye", await FinishAsync(world, redirect));

        var dotted = await World.StartAsync();
        Assert.Equal("/bye.html", await FinishAsync(dotted, await dotted.Auth.Logout.StartAsync(dotted.Request, new("/bye.html"), TestContext.Current.CancellationToken)));
        await Support.CodeAsync("callback_invalid", () => dotted.Auth.Logout.FinishAsync(Support.Get("/auth/logout/callback?state=x")));
        await Support.CodeAsync("callback_invalid", () => dotted.Auth.Logout.FinishAsync(Support.Get("/auth/logout/callback?state=x", ("cookie", "__Host-zitadel-logout=x./bye"))));

        var revoking = await World.StartAsync();
        var revoked = await revoking.Auth.Logout.StartAsync(revoking.Request, new(RevokeTokens: true), TestContext.Current.CancellationToken);
        Assert.Equal("id-token", Query.Parse(revoked.Location.Query).Get("id_token_hint"));
        Assert.Contains(revoking.Issuer.Requests, r => r.Url.AbsolutePath == "/revoke");
    }

    [Fact]
    public async Task RevocationSkipsAResourceWithoutAToken()
    {
        var failing = await World.StartAsync();
        failing.Issuer.Answers["/revoke"] = () => new(System.Net.HttpStatusCode.InternalServerError);
        await failing.Auth.Logout.StartAsync(failing.Request, new(RevokeTokens: true), TestContext.Current.CancellationToken);
        Assert.False(await failing.StoredAsync());

        var world = await World.StartAsync();
        var session = (await world.Source.ReadAsync(world.Session.Id, TestContext.Current.CancellationToken))!;
        var orders = ZitadelResourceUrl.From("https://orders.example.com");
        await world.Source.SaveAsync(session with
        {
            Tokens = session.Tokens with { RefreshToken = ZitadelRefreshToken.From("refresh") },
            RequestedResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?> { [ZitadelResourceUrl.From("https://payroll.example.com")] = null },
            ResourceTokens = new Dictionary<ZitadelResourceUrl, ZitadelTokenSet> { [orders] = new(ZitadelAccessToken.From("orders-token")) },
        }, TestContext.Current.CancellationToken);
        await world.Auth.Logout.StartAsync(world.Request, new(RevokeTokens: true), TestContext.Current.CancellationToken);
        Assert.Equal(["refresh", "fake-access-token", "orders-token"],
            world.Issuer.Requests.Where(r => r.Url.AbsolutePath == "/revoke").Select(r => r.Form("token")));
    }

    [Fact]
    public async Task StartWithoutSessionAndForeignReturn()
    {
        var world = await World.StartAsync();
        var redirect = await world.Auth.Logout.StartAsync(Support.Get("/"), new("/bye"), TestContext.Current.CancellationToken);
        Assert.Equal("/bye", redirect.Location.OriginalString);
        Assert.Empty(redirect.Cookies);
        var foreign = await world.Auth.Logout.StartAsync(Support.Get("/"), new("https://evil.example.com"), TestContext.Current.CancellationToken);
        Assert.Equal("/", foreign.Location.OriginalString);
    }

    [Fact]
    public async Task LogoutOnlyReturnsToThisSite()
    {
        var world = await World.StartAsync();
        foreach (var (to, location) in new[]
        {
            ("/orders?page=2", "/orders?page=2"), ("/", "/"), ("//evil.example.com", "/"), ("/\\evil.example.com", "/"), ("/%2F%2Fevil.example.com", "/"),
            ("/%5Cevil.example.com", "/"), ("https://evil.example.com/a", "/"), ("javascript:alert(1)", "/"), ("orders", "/"),
        })
            Assert.Equal(location, (await world.Auth.Logout.StartAsync(Support.Get("/logout"), new(to), TestContext.Current.CancellationToken)).Location.OriginalString);
    }

    [Fact]
    public async Task AHostedLogoutClearsTheCookieWhenTheServerIsDown()
    {
        var auth = new ZitadelAuth(new()
        {
            Issuer = "https://id.example.com",
            ProjectId = "abc",
            ProjectSecret = ZitadelSecret.From("x"),
            DefaultReturnTo = "/bye",
        }, new() { Http = new Stub(_ => throw new HttpRequestException("down")) });
        var redirect = await auth.Logout.StartAsync(Support.Request("/auth/logout", HttpMethod.Post, ("cookie", "__Host-zitadel_session_abc=tok")),
            cancellationToken: TestContext.Current.CancellationToken);
        Assert.Equal("/bye", redirect.Location.OriginalString);
        Assert.Equal(["__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"], redirect.Cookies);
    }

    [Fact]
    public async Task BackChannel()
    {
        foreach (var type in new[] { "JWT", "logout+jwt", "application/JWT" })
        {
            var ok = await World.StartAsync();
            Assert.Equal(200, await ok.PostAsync(type: type));
            Assert.False(await ok.StoredAsync());
        }
        foreach (var claims in new[] { """{"nonce":"n"}""", """{"events":{}}""", """{"events":{"http://schemas.openid.net/event/backchannel-logout":1}}""", """{"jti":null}""", """{"sid":null,"sub":null}""", """{"aud":"x"}""" })
        {
            var bad = await World.StartAsync();
            Assert.Equal(400, await bad.PostAsync(System.Text.Json.Nodes.JsonNode.Parse(claims)!.AsObject()));
            Assert.True(await bad.StoredAsync());
        }
        var world = await World.StartAsync();
        world.Store.Fail = true;
        Assert.Equal(503, await world.PostAsync());
        Assert.Equal(200, await world.PostAsync());
        Assert.False(await world.StoredAsync());
        Assert.NotNull(await world.Auth.Cache.GetAsync($"zitadel:replay:logout:{Crypto.Sha256("1")}", TestContext.Current.CancellationToken));
        Assert.Equal(400, await world.PostAsync());
        using var get = await world.Auth.Logout.BackChannel().ReceiveAsync(Support.Get("/auth/backchannel-logout"), TestContext.Current.CancellationToken);
        Assert.Equal(405, (int)get.StatusCode);
        Assert.Equal(400, await world.SendAsync("nonsense"));
        var large = await World.StartAsync();
        Assert.Equal(400, await large.PostAsync(new() { ["padding"] = new string('a', 1024 * 1024) }));
        Assert.True(await large.StoredAsync());
    }

    [Fact]
    public void BackChannelNeedsAnIndex()
    {
        var issuer = new ZitadelFakeIssuer();
        Support.Field("sessionSource", () => new ZitadelAuth(issuer.Config(), issuer.Options()).Logout.BackChannel());
    }
}
