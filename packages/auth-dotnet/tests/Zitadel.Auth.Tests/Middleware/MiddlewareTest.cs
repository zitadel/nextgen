using System.Net;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class MiddlewareTest
{
    private const string Base = "/auth";

    private sealed class World
    {
        public ZitadelFakeIssuer Issuer = new();
        public ZitadelAuth Auth = null!;
        public string Cookie = "";

        public static async Task<World> StartAsync()
        {
            var world = new World();
            world.Auth = new(world.Issuer.Config(), world.Issuer.Options());
            var saved = await world.Auth.Sessions.SaveAsync(ZitadelFakes.User(world.Issuer.Clock));
            world.Cookie = string.Join("; ", saved.Select(c => c.Split(';')[0]));
            return world;
        }

        public Task<HttpResponseMessage> SendAsync(HttpRequestMessage request) => Auth.Routes().HandleAsync(request);
    }

    private static string Header(HttpResponseMessage response, string name) =>
        response.Headers.NonValidated.TryGetValues(name, out var values) ? values.First() : "";

    private sealed class Receiver : IZitadelLogoutReceiver
    {
        public Task<HttpResponseMessage> ReceiveAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) => Task.FromResult(new HttpResponseMessage());
    }

    private static HttpResponseMessage Text(string? text) => new() { Content = new StringContent(text ?? "") };

    private static IZitadelGuard Resource(ZitadelAuth auth) => auth.Resource(ZitadelResourceUrl.From("https://api.example.com")).Guard();

    private static async Task<HttpRequestMessage> BesideATokenAsync(World world, string cookie) => Get("/", ("cookie", cookie),
        ("authorization", $"Bearer {await world.Issuer.TokenAsync(new() { ["sub"] = "bob", ["aud"] = "https://api.example.com" })}"));

    // An application of the hosted mode behind the middleware, whose server answers each probe with the status.
    private sealed class Hosted
    {
        public List<string> Calls = [];
        private readonly ZitadelAuth _auth;

        public Hosted(int status) => _auth = new(new() { Issuer = "https://id.example.com", ProjectId = "abc", ProjectSecret = ZitadelSecret.From("x") },
            new()
            {
                Http = new Stub(r =>
                {
                    Calls.Add(r.RequestUri!.AbsolutePath);
                    return Task.FromResult(Stub.Json("""{"session_id":"s","project_id":"abc","user_id":"ada"}""", status));
                }),
            });

        public Task<HttpResponseMessage> VisitAsync(string path, string cookie, bool guarded = false) =>
            _auth.Middleware().HandleAsync(Get(path, ("cookie", $"{cookie}=tok"), ("accept", "text/html")), async (request, _, _) =>
            {
                if (guarded)
                {
                    var result = await _auth.Guards.Login().DecideAsync(request);
                    if (result is not ZitadelProceed) return Guarding.Response(result, request);
                }
                return Text("page");
            });
    }

    [Fact]
    public async Task StartsAndFinishesALogin()
    {
        var world = await World.StartAsync();
        var start = await world.SendAsync(Get($"{Base}/login?return_to=/orders"));
        Assert.Equal(302, (int)start.StatusCode);
        var parameters = Query.Parse(start.Headers.Location!.Query);
        world.Issuer.Nonce = parameters.Get("nonce");
        var attempt = start.SetCookies()[0].Split(';')[0];
        var done = await world.SendAsync(Get($"{Base}/callback?code=c&state={parameters.Get("state")}", ("cookie", attempt)));
        Assert.Equal((303, "/orders"), ((int)done.StatusCode, Header(done, "location")));
    }

    [Fact]
    public async Task PassesTheLoginHintOn()
    {
        var world = await World.StartAsync();
        var hint = await world.SendAsync(Get($"{Base}/login?login_hint=a@b.c"));
        Assert.Equal("a@b.c", Query.Parse(hint.Headers.Location!.Query).Get("login_hint"));
    }

    [Fact]
    public async Task LogsOutOnPostFromItsOwnOriginOnly()
    {
        var world = await World.StartAsync();
        HttpRequestMessage Post(params (string, string)[] headers) => Request($"{Base}/logout", HttpMethod.Post, headers.Prepend(("cookie", world.Cookie)).ToArray());
        Assert.Equal(403, (int)(await world.SendAsync(Post(("origin", "https://evil.example")))).StatusCode);
        Assert.Equal(303, (int)(await world.SendAsync(Post(("origin", App)))).StatusCode);
        Assert.Equal(404, (int)(await world.SendAsync(Get($"{Base}/logout", ("cookie", world.Cookie)))).StatusCode);
    }

    [Fact]
    public async Task RefusesALogoutOfAnotherSiteOfTheSameDomain()
    {
        var world = await World.StartAsync();
        var out_ = await world.SendAsync(Request($"{Base}/logout", HttpMethod.Post, ("cookie", world.Cookie), ("sec-fetch-site", "same-site")));
        Assert.Equal(403, (int)out_.StatusCode);
    }

    [Fact]
    public async Task SetsNoCallerForAWriteThatAnotherSiteSent()
    {
        var world = await World.StartAsync();
        var (refused, context) = await world.Auth.Middleware().OpenAsync(
            Request($"{Base}/orders", HttpMethod.Post, ("cookie", world.Cookie), ("sec-fetch-site", "cross-site")), default);
        Assert.Null(refused);
        Assert.Null(context!.Session);
        Assert.Null(context.Principal);
    }

    [Fact]
    public async Task StartsALoginForTheNamedTeam()
    {
        var world = await World.StartAsync();
        Assert.Contains("urn%3Azitadel%3Aiam%3Aorg%3Aid%3At9", Header(await world.SendAsync(Get($"{Base}/login?team=t9")), "location"), StringComparison.Ordinal);
    }

    [Fact]
    public async Task StartsALoginForTheNamedResource()
    {
        var world = await World.StartAsync();
        var named = await world.SendAsync(Get($"{Base}/login?resource=https%3A%2F%2Fapi.example.com"));
        Assert.Equal(["https://api.example.com"], Query.Parse(named.Headers.Location!.Query).Where(p => p.Key == "resource").Select(p => p.Value));
    }

    [Fact]
    public async Task MapsABadResourceTo400()
    {
        var world = await World.StartAsync();
        Assert.Equal(400, (int)(await world.SendAsync(Get($"{Base}/login?resource=nope"))).StatusCode);
    }

    [Fact]
    public async Task MapsABadCallbackTo400()
    {
        var world = await World.StartAsync();
        Assert.Equal(400, (int)(await world.SendAsync(Get($"{Base}/callback?state=x"))).StatusCode);
    }

    [Fact]
    public async Task AnswersARefusedLoginWith403()
    {
        var world = await World.StartAsync();
        var begun = await world.SendAsync(Get($"{Base}/login"));
        var state = Query.Parse(begun.Headers.Location!.Query).Get("state");
        var refused = await world.SendAsync(Get($"{Base}/callback?error=access_denied&state={state}", ("cookie", begun.SetCookies()[0].Split(';')[0])));
        Assert.Equal(403, (int)refused.StatusCode);
    }

    [Theory]
    [InlineData("a", false)]
    [InlineData("/a", true)]
    [InlineData("{x}", true)]
    public async Task RefusesAReceiver(string name, bool withHandler)
    {
        var world = await World.StartAsync();
        IZitadelLogoutReceiver? receiver = withHandler ? new Receiver() : null;
        Field("logoutReceivers", () => new ZitadelRouteHandler(world.Auth.Logout, "https://app.example.com/auth/callback",
            receivers: new Dictionary<string, IZitadelLogoutReceiver> { [name] = receiver! }));
    }

    [Fact]
    public async Task RunsTheHandlerOnceAndLetsItsErrorsThrough()
    {
        var world = await World.StartAsync();
        var middleware = world.Auth.Middleware();
        var runs = 0;
        await CodeAsync("renewal_refused", () => middleware.HandleAsync(Get("/", ("cookie", world.Cookie)),
            (_, _, _) => { runs++; throw new ZitadelAuthException(ZitadelErrorCode.RenewalRefused); }));
        Assert.Equal(1, runs);
    }

    [Fact]
    public async Task HandsTheSessionToTheHandler()
    {
        var world = await World.StartAsync();
        var session = await world.Auth.Middleware().HandleAsync(Get("/", ("cookie", world.Cookie)), (_, c, _) => Task.FromResult(Text(c.Session?.UserId.Value)));
        Assert.Equal("user-1", await session.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task HandsTheCallerToTheHandler()
    {
        var world = await World.StartAsync();
        var caller = await world.Auth.Middleware().HandleAsync(Get("/", ("cookie", world.Cookie)), (_, c, _) => Task.FromResult(Text(c.Principal?.Id.Value)));
        Assert.Equal("user-1", await caller.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task NamesNoCallerAfterARefusedRenewalOfAnExpiredToken()
    {
        var world = await World.StartAsync();
        world.Issuer.Answers["/token"] = () => Stub.Json("""{"error":"invalid_grant"}""", 400);
        var now = world.Issuer.Clock.Now();
        var user = ZitadelFakes.User(world.Issuer.Clock) with
        {
            Tokens = new ZitadelTokenSet(ZitadelAccessToken.From("fake-access-token"))
            {
                ExpiresAt = now.AddSeconds(-61),
                RefreshToken = ZitadelRefreshToken.From("r"),
            },
        };
        var saved = await world.Auth.Sessions.SaveAsync(user);
        var cookie = string.Join("; ", saved.Select(c => c.Split(';')[0]));
        ZitadelGuardContext? seen = null;
        await world.Auth.Middleware().HandleAsync(Get("/", ("cookie", cookie)),
            (_, c, _) => { seen = c; return Task.FromResult(Text("")); });
        Assert.Null(seen!.Principal);
        Assert.NotNull(seen.Session);
    }

    [Fact]
    public async Task PassesARequestWithoutASessionOn()
    {
        var world = await World.StartAsync();
        var none = await world.Auth.Middleware().HandleAsync(Get("/"), (_, c, _) => Task.FromResult(Text(c.Session is null ? "none" : "some")), TestContext.Current.CancellationToken);
        Assert.Equal("none", await none.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task KeepsTheCookie()
    {
        var response = await new Hosted(500).VisitAsync("/", "__Host-zitadel_session_abc");
        Assert.Equal("page", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
        Assert.Empty(response.SetCookies());
    }

    [Theory]
    [InlineData(200, 200, 0)]
    [InlineData(401, 302, 1)]
    [InlineData(500, 503, 0)]
    public async Task AnswersTheStatusOfTheServerWithTheStatus(int status, int want, int cookies)
    {
        var hosted = new Hosted(status);
        var response = await hosted.VisitAsync("/a", "__Host-zitadel_session_abc", true);
        Assert.Equal(want, (int)response.StatusCode);
        Assert.Equal(cookies, response.SetCookies().Count);
        Assert.Single(hosted.Calls);
        if (cookies > 0) Assert.Equal("private, no-store", Header(response, "cache-control"));
    }

    [Theory]
    [InlineData(false)]
    [InlineData(true)]
    public async Task SetsTheCookieOnceGuarded(bool guarded)
    {
        var response = await new Hosted(200).VisitAsync("/", "__Host-zitadel_session", guarded);
        Assert.Single(response.SetCookies());
        Assert.Equal("private, no-store", Header(response, "cache-control"));
    }

    [Theory]
    [InlineData("/__nextgen/api/v1/x")]
    [InlineData("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")]
    [InlineData("/auth/logout")]
    public async Task AsksNothingFor(string path)
    {
        var hosted = new Hosted(200);
        await hosted.VisitAsync(path, "__Host-zitadel_session");
        Assert.Empty(hosted.Calls);
    }

    private static ZitadelAuth OtherInstance(World world) =>
        new(world.Issuer.Config() with { Secrets = [ZitadelSecret.From(new string('z', 32))] }, world.Issuer.Options());

    [Fact]
    public async Task RefusesTwoInstancesThatFindDifferentCallers()
    {
        var world = await World.StartAsync();
        var request = Get("/orders", ("cookie", world.Cookie));
        Assert.IsType<ZitadelProceed>(await world.Auth.Guards.Login().DecideAsync(request, cancellationToken: TestContext.Current.CancellationToken));
        ZitadelGuardContext? seen = null;
        await OtherInstance(world).Middleware().HandleAsync(request, (_, c, _) => { seen = c; return Task.FromResult(Text("")); }, TestContext.Current.CancellationToken);
        Assert.Null(seen!.Principal);
        Assert.Null(seen.Session);
    }

    [Fact]
    public async Task RefusesABadTokenNextToAGoodCookieAndDoesNotRunTheHandler()
    {
        var world = await World.StartAsync();
        var ran = 0;
        var request = Get("/orders", ("cookie", world.Cookie), ("authorization", "Bearer nonsense"));
        var response = await world.Auth.Middleware().HandleAsync(request, async (r, c, t) =>
        {
            var decided = await world.Auth.Guards.Login().DecideAsync(r, c, t);
            if (decided is not ZitadelProceed) return Guarding.Response(decided, r);
            ran++;
            return Text("ran");
        }, TestContext.Current.CancellationToken);
        Assert.Equal(0, ran);
        Assert.NotEqual(HttpStatusCode.OK, response.StatusCode);
    }

    [Fact]
    public async Task DoesNotUseTheCookieOfALoginGuardNextToAValidToken()
    {
        var world = await World.StartAsync();
        ZitadelGuardContext? seen = null;
        var request = await BesideATokenAsync(world, world.Cookie);
        Assert.IsType<ZitadelProceed>(await Resource(world.Auth).DecideAsync(request, cancellationToken: TestContext.Current.CancellationToken));
        var response = await world.Auth.Middleware().HandleAsync(request, (_, c, _) => { seen = c; return Task.FromResult(Text("ran")); }, TestContext.Current.CancellationToken);
        Assert.Equal(200, (int)response.StatusCode);
        Assert.Null(seen!.Session);
        Assert.Null(seen.Principal);
    }

    [Fact]
    public async Task HandsTheHandlerTheTokenCallerNextToASessionOfAnotherUser()
    {
        var world = await World.StartAsync();
        var request = await BesideATokenAsync(world, world.Cookie);
        var response = await world.Auth.Middleware().HandleAsync(request, async (r, c, t) =>
        {
            var decided = await Resource(world.Auth).DecideAsync(r, c, t);
            var proceed = Assert.IsType<ZitadelProceed>(decided);
            return Text($"{proceed.Principal?.Id.Value},{c.Session?.UserId.Value}");
        }, TestContext.Current.CancellationToken);
        Assert.Equal("bob,", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task DoesNotExposeTheFirstSessionToAnotherInstanceBehindAllGuards()
    {
        var world = await World.StartAsync();
        var other = OtherInstance(world);
        var all = new ZitadelAllGuards([other.Guards.SignedOut("/home"), world.Auth.Guards.Login()]);
        var request = Get("/orders", ("cookie", world.Cookie));
        var response = await other.Middleware().HandleAsync(request, async (r, c, t) =>
        {
            var decided = await all.DecideAsync(r, c, t);
            return decided is ZitadelProceed ? Text("ran") : Guarding.Response(decided, r);
        }, TestContext.Current.CancellationToken);
        Assert.NotEqual("bob,", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task DoesNotRunTheHandlerBehindTheSessionMiddlewareOfAnotherInstance()
    {
        var world = await World.StartAsync();
        var other = OtherInstance(world);
        var request = Get("/orders", ("cookie", world.Cookie));
        Assert.IsType<ZitadelProceed>(await world.Auth.Guards.Login().DecideAsync(request, cancellationToken: TestContext.Current.CancellationToken));
        var response = await other.Middleware().HandleAsync(request, async (r, c, t) =>
        {
            var decided = await other.Guards.Login().DecideAsync(r, c, t);
            return decided is ZitadelProceed ? Text("ran") : Guarding.Response(decided, r);
        }, TestContext.Current.CancellationToken);
        Assert.NotEqual("ran", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }
}
