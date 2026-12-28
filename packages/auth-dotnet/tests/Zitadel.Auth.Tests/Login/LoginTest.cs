using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class LoginTest
{
    public class AClientIdIsNeededToLogIn
    {
        [Fact]
        public async Task RefusesToStartWithoutOne()
        {
            var issuer = new ZitadelFakeIssuer();
            var auth = new ZitadelAuth(issuer.Config() with { ClientId = null }, issuer.Options());
            var error = await CodeAsync("config_invalid", () => auth.Login.StartAsync());
            Assert.Equal("clientId", error.Field);
        }
    }

    public class Loopback
    {
        private static (ZitadelFakeIssuer, ZitadelLoopbackLogin) Tool()
        {
            var issuer = new ZitadelFakeIssuer();
            // A tool has no redirect address and no secrets.
            var auth = new ZitadelAuth(new ZitadelAuthConfig { Issuer = issuer.Issuer, ClientId = issuer.ClientId }, issuer.Options());
            return (issuer, new ZitadelLoopbackLogin(auth.Login));
        }

        [Fact]
        public async Task GetsTheTokensThroughTheCallbackOnTheLoopbackAddress()
        {
            var (issuer, tool) = Tool();
            using var browser = new HttpClient();
            var statuses = new List<int>();
            Task? browsing = null;
            var tokens = await tool.LoginAsync(async address =>
            {
                var query = Query.Parse(address.Query);
                issuer.Nonce = query.Get("nonce");
                // The browser answers while the tool waits.
                browsing = Task.Run(async () =>
                {
                    foreach (var state in new[] { "other", query.Get("state")! })
                    {
                        using var response = await browser.GetAsync($"{query.Get("redirect_uri")}?code=c&state={state}");
                        statuses.Add((int)response.StatusCode);
                    }
                });
                await Task.CompletedTask;
            }, cancellationToken: TestContext.Current.CancellationToken);
            await browsing!;
            Assert.Equal([404, 200], statuses);
            Assert.NotNull(tokens.RefreshToken);
        }

        [Fact]
        public async Task GivesTryAgainWhenTheWaitEnds()
        {
            using var limit = new CancellationTokenSource(TimeSpan.FromMilliseconds(50));
            await Support.CodeAsync("try_again", () => Tool().Item2.LoginAsync(_ => Task.CompletedTask, cancellationToken: limit.Token));
        }

        [Fact]
        public async Task GivesLoginRefusedWhenTheBrowserCannotBeOpened() =>
            await Support.CodeAsync("login_refused", () => Tool().Item2.LoginAsync(_ => throw new InvalidOperationException("no browser")));
    }

    private const string Callback = "https://app.example.com/auth/callback";
    private static readonly ZitadelResourceUrl Pay = ZitadelResourceUrl.From("https://pay.example.com");
    private static readonly ZitadelResourceUrl Calendar = ZitadelResourceUrl.From("https://calendar.example.com");
    private static readonly Dictionary<ZitadelResourceUrl, ZitadelProjectId> Projects = new() { [Pay] = ZitadelProjectId.From("287") };

    private sealed record Started(ZitadelRedirect Redirect, List<KeyValuePair<string, string>> Params)
    {
        public string State => Params.Get("state")!;
        public string Cookie => Redirect.Cookies[0].Split(';')[0];
        public HttpRequestMessage Answer(string? query = null) =>
            Get($"{Callback}?{(query ?? "code=c&state=STATE").Replace("STATE", State)}", ("cookie", Cookie));
    }

    private sealed class World
    {
        public ZitadelFakeIssuer Issuer { get; } = new();
        public ZitadelAuth Auth { get; }

        public World(Func<ZitadelAuthOptions, ZitadelAuthOptions>? change = null, Func<ZitadelAuthConfig, ZitadelAuthConfig>? config = null)
        {
            var options = Issuer.Options();
            Auth = new(config?.Invoke(Issuer.Config()) ?? Issuer.Config(), change?.Invoke(options) ?? options);
        }

        public async Task<Started> BeginAsync(ZitadelLoginStartOptions? start = null)
        {
            var redirect = await Auth.Login.StartAsync(start);
            var parameters = Query.Parse(redirect.Location.Query);
            Issuer.Nonce = parameters.Get("nonce");
            return new(redirect, parameters);
        }
    }

    [Fact]
    public async Task Login()
    {
        var world = new World();
        var begun = await world.BeginAsync(new() { Team = ZitadelTeamId.From("t1"), LoginHint = "a@b.c", Prompt = "login" });
        Assert.Equal(("code", "S256", "a@b.c", "login"), (begun.Params.Get("response_type"), begun.Params.Get("code_challenge_method"),
            begun.Params.Get("login_hint"), begun.Params.Get("prompt")));
        Assert.Contains("openid offline_access", begun.Params.Get("scope"), StringComparison.Ordinal);
        Assert.Contains("urn:zitadel:iam:org:id:t1", begun.Params.Get("scope"), StringComparison.Ordinal);
        Assert.StartsWith("__Host-zitadel-attempt=", begun.Redirect.Cookies[0], StringComparison.Ordinal);
        Assert.DoesNotContain(begun.State, begun.Redirect.Cookies[0], StringComparison.Ordinal);

        foreach (var (scopes, expected) in new (string[]?, string)[] { (null, "openid offline_access"), (["email"], "openid email"), (["offline_access"], "openid offline_access"), ([], "openid offline_access") })
        {
            var scoped = new World(config: c => c with { Scopes = scopes?.Select(ZitadelScope.From).ToList() });
            var asked = (await scoped.BeginAsync()).Params.Get("scope")!.Split(' ').Where(s => !s.StartsWith("urn:", StringComparison.Ordinal));
            Assert.Equal(expected, string.Join(' ', asked));
        }

        var done = new World();
        var one = await done.BeginAsync(new() { ReturnTo = "/orders" });
        var result = await done.Auth.Login.FinishAsync(one.Answer(), TestContext.Current.CancellationToken);
        Assert.Equal(("/orders", "user-1"), (result.ReturnTo, result.Session.UserId.Value));
        Assert.Contains(result.Cookies, c => c.StartsWith("__Host-zitadel-session=", StringComparison.Ordinal));
        Assert.NotNull(done.Issuer.Requests.First(r => r.Url.AbsolutePath == "/token").Form("code_verifier"));

        var ada = new World();
        ada.Issuer.LogIn(ZitadelFakeUser.Named("ada").InTeam(ZitadelTeamId.From("acme")));
        var two = await ada.BeginAsync();
        var session = (await ada.Auth.Login.FinishAsync(two.Answer(), TestContext.Current.CancellationToken)).Session;
        Assert.Equal(("ada", "acme", "session-of-ada"), (session.UserId.Value, session.Team!.Value.Value, session.ServerSessionId!.Value.Value));
        Assert.Null(session.Claims.Get("nonce"));
        Assert.NotNull(session.Tokens.RefreshToken);

        var opaque = new World();
        var three = await opaque.BeginAsync(new() { Scopes = [ZitadelScope.From("orders")] });
        var id = await opaque.Issuer.TokenAsync(new() { ["aud"] = opaque.Issuer.ClientId, ["nonce"] = opaque.Issuer.Nonce });
        opaque.Issuer.Answers["/token"] = () => Stub.Json($$"""{"access_token":"opaque","token_type":"Bearer","id_token":"{{id}}","expires_in":60}""");
        var named = (await opaque.Auth.Login.FinishAsync(three.Answer(), TestContext.Current.CancellationToken)).Session;
        Assert.Equal(three.Params.Get("scope"), string.Join(' ', named.Tokens.Scopes));
    }

    [Fact]
    public async Task ALoginRefusalKeepsTheConsentLinkAndItsCause()
    {
        var world = new World();
        var one = await world.BeginAsync();
        var error = await CodeAsync("login_refused", () => world.Auth.Login.FinishAsync(one.Answer(
            "error=consent_required&state=STATE&consent_url=https%3A%2F%2Fissuer.example.com%2Fconsent&cause=terms")));
        Assert.Equal(new Uri("https://issuer.example.com/consent"), error.ConsentUrl);
        Assert.Equal("terms", error.ConsentCause);
    }

    [Fact]
    public async Task FinishRefusals()
    {
        var once = new World();
        var begun = await once.BeginAsync();
        await once.Auth.Login.FinishAsync(begun.Answer(), TestContext.Current.CancellationToken);
        await CodeAsync("callback_invalid", () => once.Auth.Login.FinishAsync(begun.Answer()));

        foreach (var (query, code) in new[]
        {
            ("code=c&state=wrong", "callback_invalid"), ("error=access_denied&state=STATE", "login_refused"),
            ("state=STATE", "callback_invalid"), ("code=c&state=STATE&iss=https://evil.example", "issuer_mismatch"),
        })
        {
            var world = new World();
            var one = await world.BeginAsync();
            await CodeAsync(code, () => world.Auth.Login.FinishAsync(one.Answer(query)));
            Assert.DoesNotContain(world.Issuer.Requests, r => r.Url.AbsolutePath == "/token");
        }

        var fresh = new World();
        var two = await fresh.BeginAsync();
        await CodeAsync("callback_invalid", () => fresh.Auth.Login.FinishAsync(Get($"{Callback}?code=c&state={two.State}")));
        fresh.Issuer.Clock.Advance(TimeSpan.FromSeconds(601));
        await CodeAsync("callback_invalid", () => fresh.Auth.Login.FinishAsync(two.Answer()));

        var nonce = new World();
        var three = await nonce.BeginAsync();
        nonce.Issuer.Nonce = "other";
        await CodeAsync("token_invalid", () => nonce.Auth.Login.FinishAsync(three.Answer()));

        var foreign = new World();
        var theirs = await foreign.BeginAsync();
        foreign.Issuer.Claims["azp"] = "other";
        await CodeAsync("token_invalid", () => foreign.Auth.Login.FinishAsync(theirs.Answer()));

        var team = new World();
        var four = await team.BeginAsync(new() { Team = ZitadelTeamId.From("t1") });
        await CodeAsync("login_refused", () => team.Auth.Login.FinishAsync(four.Answer()));

        var refused = new World();
        refused.Issuer.Answers["/token"] = () => Stub.Json("""{"error":"invalid_grant"}""", 400);
        var five = await refused.BeginAsync();
        await CodeAsync("server_refused", () => refused.Auth.Login.FinishAsync(five.Answer()));
        var mark = $"zitadel:attempt:{Crypto.Sha256(five.State)}";
        refused.Issuer.Clock.Advance(TimeSpan.FromSeconds(2));
        Assert.Null(await refused.Auth.Cache.GetAsync(mark, TestContext.Current.CancellationToken));
    }

    private sealed class Hook(Func<ZitadelUserSession, ZitadelUserSession> run) : IZitadelLoginHook
    {
        public Task<ZitadelUserSession> AfterLoginAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) => Task.FromResult(run(session));
    }

    [Fact]
    public async Task HookRefuses()
    {
        var cause = new InvalidOperationException("blocked");
        var world = new World(o => o with { LoginHooks = [new Hook(_ => throw cause)] });
        var one = await world.BeginAsync();
        var error = await CodeAsync("login_refused", () => world.Auth.Login.FinishAsync(one.Answer()));
        Assert.Same(cause, error.InnerException);
        var changed = new World(o => o with { LoginHooks = [new Hook(s => s with { UserId = ZitadelUserId.From("x") })] });
        var two = await changed.BeginAsync();
        await CodeAsync("config_invalid", () => changed.Auth.Login.FinishAsync(two.Answer()));
    }

    [Fact]
    public async Task AssuranceRefused()
    {
        var world = new World();
        var one = await world.BeginAsync(new() { Assurance = new(Mfa: true) });
        await CodeAsync("assurance_required", () => world.Auth.Login.FinishAsync(one.Answer()));
    }

    private sealed class Mine : IZitadelAuthorizeStep
    {
        public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default) =>
            new(request with { Params = [.. request.Params.Where(p => p.Key != "state"), new("state", "mine")] });
        public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default) => new(answer);
    }

    private sealed class Adds(string name) : IZitadelAuthorizeStep
    {
        public ValueTask<ZitadelAuthorizeRequest> PrepareAsync(ZitadelAuthorizeRequest request, CancellationToken cancellationToken = default) =>
            new(request with { Params = [.. request.Params, new(name, "mine")] });
        public ValueTask<ZitadelAuthorizeAnswer> AcceptAsync(ZitadelAuthorizeAnswer answer, CancellationToken cancellationToken = default) => new(answer);
    }

    [Fact]
    public async Task OwnStepCannotReplaceSecurityValues()
    {
        var world = new World(o => o with { AuthorizeSteps = [new Mine()] });
        await CodeAsync("config_invalid", () => world.Auth.Login.StartAsync());
        foreach (var name in new[] { "scope", "request" })
        {
            var added = new World(o => o with { AuthorizeSteps = [new Adds(name)] });
            await CodeAsync("config_invalid", () => added.Auth.Login.StartAsync());
        }
    }

    [Fact]
    public async Task SecondTabStaysValid()
    {
        var world = new World();
        var first = await world.BeginAsync();
        var second = await world.Auth.Login.StartAsync(null, Get(Callback, ("cookie", first.Cookie)), TestContext.Current.CancellationToken);
        world.Issuer.Nonce = first.Params.Get("nonce");
        Assert.NotNull(await world.Auth.Login.FinishAsync(Get($"{Callback}?code=c&state={first.State}",
            ("cookie", second.Cookies[0].Split(';')[0])), TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task TheSessionKeepsTheResourcesOfTheLogin()
    {
        var scoped = await new World().BeginAsync(new() { Resources = [Pay], Projects = Projects });
        Assert.Contains("project:id:287:aud", scoped.Params.Get("scope"), StringComparison.Ordinal);
        await CodeAsync("config_invalid", () => new World().Auth.Login.StartAsync(new() { Projects = Projects }));
        var world = new World();
        var one = await world.BeginAsync(new() { Resources = [Pay, Calendar], Projects = Projects });
        var session = (await world.Auth.Login.FinishAsync(one.Answer(), TestContext.Current.CancellationToken)).Session;
        var exchange = world.Issuer.Requests.First(r => r.Url.AbsolutePath == "/token");
        Assert.Equal([Pay.Value, Calendar.Value], Query.Parse(exchange.Body).Where(p => p.Key == "resource").Select(p => p.Value));
        Assert.Equal("287", session.RequestedResources[Pay]!.Value.Value);
        Assert.Null(session.RequestedResources[Calendar]);
    }
}
