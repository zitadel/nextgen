using System.Net;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class AuthTest
{
    private static readonly ZitadelResourceUrl Api = ZitadelResourceUrl.From("https://orders.example.com");

    private static ZitadelHostedSession HostedSession(Func<HttpRequestMessage, HttpResponseMessage> answer) =>
        new(ZitadelProjectId.From("proj-1"), ZitadelSecret.From(new string('p', 32)),
            new ZitadelServices(new Stub(r => Task.FromResult(answer(r)))));

    [Fact]
    public void GivesItsCacheAndClockNotItsTransport()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        Assert.Same(auth.Services.Cache, auth.Cache);
        Assert.Same(auth.Services.Clock, auth.Clock);
        Assert.DoesNotContain(typeof(ZitadelAuth).GetProperties(), p => p.Name is "Http" or "Timeout");
    }

    [Fact]
    public void MakesNoCallWhenItIsBuilt()
    {
        var issuer = new ZitadelFakeIssuer();
        _ = new ZitadelAuth(issuer.Config(), issuer.Options());
        Assert.Empty(issuer.Requests);
    }

    [Fact]
    public async Task ReadsMetadataAndKeysWhenAsked()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        await auth.ReadyAsync();
        Assert.Equal(["/.well-known/openid-configuration", "/keys"], issuer.Requests.Select(r => r.Url.AbsolutePath));
    }

    [Fact]
    public void RefusesASecretAndACredentialTogether()
    {
        var issuer = new ZitadelFakeIssuer();
        var credential = new ZitadelPublicCredential(ZitadelClientId.From("c"));
        Code("config_invalid", () => new ZitadelAuth(issuer.Config() with { ClientSecret = ZitadelSecret.From("s") }, new() { Credential = credential }));
    }

    [Theory]
    [InlineData(0)]
    [InlineData(1)]
    public void RefusesTheHandWrittenMetadata(int which)
    {
        var issuer = new ZitadelFakeIssuer();
        var metadata = which == 0
            ? new ZitadelServerMetadata("https://other.example", "https://a/t") { KeysUrl = "https://a/k" }
            : new ZitadelServerMetadata("https://issuer.example.com", "https://a/t");
        Field("serverMetadata", () => new ZitadelAuth(issuer.Config(), new() { ServerMetadata = metadata }));
    }

    [Fact]
    public void RefusesAMissingIssuer()
    {
        var issuer = new ZitadelFakeIssuer();
        Code("config_invalid", () => new ZitadelAuth(issuer.Config() with { Issuer = "" }));
    }

    [Fact]
    public void RefusesAPlainHttpRedirectAddress()
    {
        var issuer = new ZitadelFakeIssuer();
        Field("redirectUrl", () => new ZitadelAuth(issuer.Config() with { RedirectUrl = "http://app.example.com/cb" }));
    }

    [Fact]
    public async Task WorksAsAnApiWithoutWebSettings()
    {
        var issuer = new ZitadelFakeIssuer();
        var api = new ZitadelAuth(issuer.Config() with { RedirectUrl = null, Secrets = null, Lifetime = null }, issuer.Options());
        Field("redirectUrl", () => api.Logout);
        Assert.Equal("redirectUrl", (await CodeAsync("config_invalid", () => api.Login.StartAsync())).Field);
        Assert.NotNull(api.Resource(ZitadelResourceUrl.From("https://a.example")));
    }

    [Fact]
    public void HasNoSessionsWithoutWebSettings()
    {
        var issuer = new ZitadelFakeIssuer();
        var api = new ZitadelAuth(issuer.Config() with { RedirectUrl = null, Secrets = null, Lifetime = null }, issuer.Options());
        Field("redirectUrl", () => api.Sessions);
        Field("redirectUrl", () => api.Middleware());
    }

    [Fact]
    public async Task HasADefaultGuardWithoutWebSettings()
    {
        var issuer = new ZitadelFakeIssuer();
        var api = new ZitadelAuth(issuer.Config() with { RedirectUrl = null, Secrets = null, Lifetime = null }, issuer.Options());
        var refused = Assert.IsType<ZitadelRefuse>(await api.DefaultGuard.DecideAsync(Get("/orders")));
        Assert.Equal(401, refused.Status);
    }

    [Fact]
    public async Task LogsInToReachTheProtectedPage()
    {
        var browser = new Browser();
        Assert.Equal("orders of user-1", await (await browser.FollowAsync("/orders")).Content.ReadAsStringAsync());
    }

    [Fact]
    public async Task LogsOutAtTheServerAndRevokesTheTokens()
    {
        var browser = new Browser();
        await browser.FollowAsync("/orders");
        var left = await browser.LogOutAsync();
        Assert.Equal((HttpStatusCode.SeeOther, "/logout"), (left.StatusCode, left.Headers.Location!.AbsolutePath));
        Assert.NotEmpty(browser.Issuer.Revoked);
    }

    [Fact]
    public async Task ReturnsFromTheLogoutToTheNamedPageLoggedOut()
    {
        var browser = new Browser();
        await browser.FollowAsync("/orders");
        var left = await browser.LogOutAsync();
        var state = Query.Parse(left.Headers.Location!.Query).Get("state")!;
        var back = await browser.SendAsync($"/auth/logout/callback?state={Uri.EscapeDataString(state)}");
        Assert.Equal((HttpStatusCode.SeeOther, "/bye"), (back.StatusCode, back.Headers.Location!.OriginalString));
        Assert.Equal(HttpStatusCode.Found, (await browser.SendAsync("/orders")).StatusCode);
    }

    [Fact]
    public async Task ServesTheReservedPathAndHasNoLoginRoute()
    {
        var issuer = new ZitadelFakeIssuer();
        issuer.Answers["/api/v1/x"] = () => Stub.Json("ok");
        var routes = new ZitadelAuth(issuer.Config(), issuer.Options() with { SessionSource = HostedSession(_ => Stub.Json("{}")) }).Routes();
        Assert.Equal(HttpStatusCode.OK, (await routes.HandleAsync(Get("/__nextgen/api/v1/x"))).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await routes.HandleAsync(Get("/auth/login"))).StatusCode);
        Assert.Equal([$"{issuer.Issuer}/api/v1/x"], issuer.Requests.Select(r => r.Url.AbsoluteUri));
    }

    [Fact]
    public async Task LogsOutWithoutACallToTheEndSessionEndpoint()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with
        {
            SessionSource = HostedSession(r => r.RequestUri!.AbsolutePath.EndsWith("/csrf", StringComparison.Ordinal)
                ? Stub.Json("""{"csrf_token":"c"}""")
                : Stub.Json("""{"session_id":"s","project_id":"proj-1","user_id":"u"}""")),
        });
        var ended = await auth.Logout.StartAsync(Get("/auth/logout", ("cookie", "__Host-zitadel_session_proj-1=t")));
        Assert.Equal("/", ended.Location.OriginalString);
    }

    [Fact]
    public async Task AnswersACrossSiteLogoutWith403()
    {
        var response = await new Browser().SendAsync("/auth/logout", HttpMethod.Post, null, ("sec-fetch-site", "cross-site"));
        Assert.Equal(HttpStatusCode.Forbidden, response.StatusCode);
    }

    [Fact]
    public async Task VerifiesATokenOfTheApi()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        await auth.ReadyAsync();
        issuer.LogIn(ZitadelFakeUser.Named("ada").InTeam(ZitadelTeamId.From("acme")).WithRole(ZitadelRole.From("admin")));
        var token = ZitadelAccessToken.From(await issuer.TokenAsync(new() { ["aud"] = Api.Value }));
        var principal = await auth.TokenVerifier.VerifyAsync(token, auth.Resource(Api).Expectation);
        Assert.Equal("ada", principal.Id.Value);
    }

    [Fact]
    public async Task RefusesAnActionThatNoDeciderAnswers()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        await auth.ReadyAsync();
        issuer.LogIn(ZitadelFakeUser.Named("ada").InTeam(ZitadelTeamId.From("acme")).WithRole(ZitadelRole.From("admin")));
        var token = ZitadelAccessToken.From(await issuer.TokenAsync(new() { ["aud"] = Api.Value }));
        var principal = await auth.TokenVerifier.VerifyAsync(token, auth.Resource(Api).Expectation);
        await CodeAsync("config_invalid", () => auth.CanAllAsync(principal, ZitadelAction.From("view"), [new ZitadelObjectRef("d", "1")]));
    }

    [Fact]
    public void BuildsAStepUpGuard()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        Assert.NotNull(auth.Guards.StepUp(new(Mfa: true)));
    }

    // Allows the object "a" only.
    private sealed class OnlyA : IZitadelDecider
    {
        public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
            Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(q => new ZitadelAnswer(q.Object?.Id == "a"))]);
    }

    private static (ZitadelAuth, ZitadelPrincipal, ZitadelAction, ZitadelObjectRef, ZitadelObjectRef) Decided()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Decider = new OnlyA() });
        return (auth, ZitadelFakes.User(issuer.Clock).Principal(auth.Dialect), ZitadelAction.From("view"), new("doc", "a"), new("doc", "b"));
    }

    [Fact]
    public async Task AnswersTrueOrFalseAndDecideGivesTheWholeAnswer()
    {
        var (auth, principal, view, a, b) = Decided();
        Assert.True(await auth.CanAsync(principal, view, a));
        Assert.False(await auth.CanAsync(principal, view, b));
        Assert.False((await auth.DecideAsync(principal, view, b)).Allowed);
    }

    [Fact]
    public async Task AnswersFalseForOneRefusedObjectAndDecideAllKeepsTheOrder()
    {
        var (auth, principal, view, a, b) = Decided();
        Assert.True(await auth.CanAllAsync(principal, view, [a]));
        Assert.False(await auth.CanAllAsync(principal, view, [a, b]));
        Assert.True(await auth.CanAllAsync(principal, view, []));
        Assert.Equal([true, false], (await auth.DecideAllAsync(principal, view, [a, b])).Select(x => x.Allowed));
    }

    [Fact]
    public async Task IsReadyWithoutACallAndProtectsAPage()
    {
        var app = new HostedApp();
        await app.Auth.ReadyAsync();
        var away = await app.SendAsync("/orders", "other");
        Assert.Equal("/login?next=%2Forders", away.Headers.Location!.OriginalString);
        Assert.Contains("\"user_id\":\"ada\"", await (await app.SendAsync("/orders")).Content.ReadAsStringAsync());
    }

    [Theory]
    [InlineData("/auth/login")]
    [InlineData("/auth/callback")]
    [InlineData("/auth/logout/callback")]
    [InlineData("/auth/backchannel-logout")]
    public async Task ServesNo(string path) =>
        Assert.Equal(HttpStatusCode.NotFound, (await new HostedApp().SendAsync(path)).StatusCode);

    [Fact]
    public void HasNoReadsWithoutOne() => Assert.Null(new HostedApp().Auth.Me(null));

    [Fact]
    public async Task EndsItAtZitadel()
    {
        var app = new HostedApp();
        var response = await app.SendAsync("/auth/logout", method: HttpMethod.Post);
        Assert.Equal((HttpStatusCode.SeeOther, "/"), (response.StatusCode, response.Headers.Location!.OriginalString));
        Assert.Single(response.SetCookies());
        Assert.Equal(HttpStatusCode.Found, (await app.SendAsync("/orders")).StatusCode);
    }

    [Fact]
    public async Task RefusesAFormOfAnotherSite()
    {
        var foreign = await new HostedApp().Auth.Routes().HandleAsync(Request("/auth/logout", HttpMethod.Post, ("origin", "https://evil.example")));
        Assert.Equal(HttpStatusCode.Forbidden, foreign.StatusCode);
    }

    [Fact]
    public async Task Answers401WithoutARedirect()
    {
        var result = await new HostedApp().Auth.Guards.StepUp(new(Mfa: true)).DecideAsync(HostedApp.Request("/a"));
        var refused = Assert.IsType<ZitadelRefuse>(result);
        Assert.Equal(401, refused.Status);
        Assert.DoesNotContain(refused.Headers, h => h.Key.Equals("location", StringComparison.OrdinalIgnoreCase));
    }

    [Fact]
    public async Task NamesTheTeam()
    {
        var app = new HostedApp();
        var session = await app.Auth.Sessions.LoadAsync(HostedApp.Request("/a"));
        var error = await CodeAsync("login_required", () => app.Auth.Sessions.SwitchTeamAsync(session!, ZitadelTeamId.From("acme")));
        Assert.Equal("https://app.example.com/login?next=%2F&team_id=acme", error.LoginUrl!.AbsoluteUri);
    }

    private sealed class Marked : IZitadelGuard
    {
        public string Name => "marked";
        public Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default) =>
            Task.FromResult<ZitadelGuardResult>(new ZitadelProceed());
    }

    // .NET has no decorator: a part of the options replaces the default.
    [Fact]
    public void DecoratorRunsAfterAllOptions()
    {
        var issuer = new ZitadelFakeIssuer();
        var guard = new Marked();
        var credential = new ZitadelPublicCredential(ZitadelClientId.From("c"));
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Credential = credential, DefaultGuard = guard });
        Assert.Same(guard, auth.DefaultGuard);
        Assert.Same(credential, auth.Credential);
    }

    [Fact]
    public async Task KeepsTheOldKeysUntilTheNewAddressHasAUsableSet()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var other = ZitadelFakes.Signer("b");
        System.Text.Json.Nodes.JsonObject Claims()
        {
            var now = issuer.Clock.Now().ToUnixTimeSeconds();
            return new() { ["iss"] = issuer.Issuer, ["sub"] = "ada", ["client_id"] = "c", ["jti"] = $"{now}", ["aud"] = Api.Value, ["iat"] = now, ["exp"] = now + 300 };
        }
        Task<string> Issued() => issuer.TokenAsync(Claims());
        Task<string> Rotated() => new ZitadelJwt(clock: issuer.Clock).SignAsync(Claims(), other, new() { ["typ"] = "at+jwt" });
        async Task<ZitadelPrincipal> Verify(Task<string> token) =>
            await auth.TokenVerifier.VerifyAsync(ZitadelAccessToken.From(await token), auth.Resource(Api).Expectation);
        Assert.Equal("ada", (await Verify(Issued())).Id.Value);

        var metadata = $$"""{"issuer":"{{issuer.Issuer}}","token_endpoint":"{{issuer.Issuer}}/token","jwks_uri":"{{issuer.Issuer}}/moved"}""";
        issuer.Answers["/.well-known/openid-configuration"] = () => new(HttpStatusCode.OK) { Content = new StringContent(metadata) };
        issuer.Answers["/moved"] = () => new(HttpStatusCode.InternalServerError);
        issuer.Clock.Advance(TimeSpan.FromSeconds(3601));
        await CodeAsync("server_unavailable", () => Verify(Rotated()));
        Assert.Equal("ada", (await Verify(Issued())).Id.Value);

        var jwk = other.PublicKey().Jwk.DeepClone().AsObject();
        jwk["kid"] = "b";
        var keys = new System.Text.Json.Nodes.JsonObject { ["keys"] = new System.Text.Json.Nodes.JsonArray(jwk) }.ToJsonString();
        issuer.Answers["/moved"] = () => new(HttpStatusCode.OK) { Content = new StringContent(keys) };
        issuer.Clock.Advance(TimeSpan.FromSeconds(31));
        Assert.Equal("ada", (await Verify(Rotated())).Id.Value);
        await CodeAsync("token_invalid", () => Verify(Issued()));
    }
}
