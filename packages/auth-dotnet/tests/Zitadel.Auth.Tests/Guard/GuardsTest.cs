using System.Diagnostics;
using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class GuardsTest
{
    private const string Url = "https://app.example.com/orders?a=1";
    private static readonly ZitadelRole Admin = ZitadelRole.From("admin");
    private static readonly (string, string) Page = ("accept", "text/html");

    private sealed record Seen(int Status, string Body, HttpResponseMessage Response)
    {
        public string Header(string name) => Response.Headers.NonValidated.TryGetValues(name, out var values) ? string.Join(", ", values) : "";
    }

    private static async Task<Seen> ServeAsync(IZitadelGuard guard, HttpRequestMessage request)
    {
        var result = await guard.DecideAsync(request);
        if (result is not ZitadelProceed proceed)
        {
            var refused = Guarding.Response(result, request);
            return new((int)refused.StatusCode, await refused.Content.ReadAsStringAsync(), refused);
        }
        var response = new HttpResponseMessage();
        foreach (var (name, value) in proceed.Headers ?? new Dictionary<string, string>()) response.Headers.TryAddWithoutValidation(name, value);
        return new(200, proceed.Principal?.Id.Value ?? "nobody", response);
    }

    private sealed class World
    {
        public ZitadelFakeIssuer Issuer = new();
        public ZitadelAuth Auth = null!;
        public string Cookie = "";
        public ZitadelExpectation Expectation => new(ZitadelIssuer.From(Issuer.Issuer), [ZitadelAudience.From(Issuer.ClientId)]);
        public ZitadelGuards Guards => Auth.Guards;

        public static async Task<World> StartAsync(Func<ZitadelUserSession, ZitadelUserSession>? session = null, IZitadelDecider? decider = null)
        {
            var world = new World();
            world.Auth = new(world.Issuer.Config(), world.Issuer.Options() with { Decider = decider });
            var user = ZitadelFakes.User(world.Issuer.Clock);
            var saved = await world.Auth.Sessions.SaveAsync(session?.Invoke(user) ?? user);
            world.Cookie = string.Join("; ", saved.Select(c => c.Split(';')[0]));
            return world;
        }

        public Task<Seen> CallAsync(IZitadelGuard guard, HttpMethod? method = null, params (string, string)[] headers) =>
            ServeAsync(guard, Request(Url, method, headers));
        public Task<Seen> SignedAsync(IZitadelGuard guard, HttpMethod? method = null, params (string, string)[] headers) =>
            CallAsync(guard, method, [("cookie", Cookie), .. headers]);
        public async Task<(string, string)> ApiAsync() => ("authorization", "Bearer " + await Issuer.TokenAsync(new()
        {
            ["sub"] = "ada",
            ["aud"] = new JsonArray(Issuer.ClientId),
            ["amr"] = new JsonArray("pwd"),
        }));
        public async Task<(string, string)> ServiceAsync() => ("authorization", "Bearer " + await Issuer.ServiceTokenAsync("svc", Issuer.ClientId));
    }

    public class AChainChecksTheCallerItReturns
    {
        private static async Task<(World, IZitadelGuard)> StartAsync(bool mfa = false)
        {
            var world = await World.StartAsync(user => Member("t")(user) with { Amr = mfa ? ["mfa"] : ["pwd"] });
            var resource = world.Auth.Resource(ZitadelResourceUrl.From("https://app.example.com"),
                audiences: [ZitadelAudience.From(world.Issuer.ClientId)]);
            return (world, resource.Guard());
        }

        private static async Task<Seen> MixedAsync(World world, IZitadelGuard guard, JsonObject? claims = null)
        {
            var token = new JsonObject
            {
                ["sub"] = "bob",
                ["aud"] = new JsonArray(world.Issuer.ClientId),
                ["amr"] = new JsonArray("pwd"),
            };
            foreach (var (name, value) in claims ?? []) token[name] = value?.DeepClone();
            return await world.SignedAsync(guard, null, ("authorization", "Bearer " + await world.Issuer.TokenAsync(token)));
        }

        [Fact]
        public async Task RefusesATokenWithoutTheRoleNextToTheSessionOfAnAdmin()
        {
            var (world, resource) = await StartAsync();
            Assert.Equal(403, (await MixedAsync(world, new ZitadelAllGuards(resource, world.Guards.Role(Admin)))).Status);
        }

        [Fact]
        public async Task RefusesStepUpOnTheTokenCallerNextToAStrongerSession()
        {
            var (world, resource) = await StartAsync(mfa: true);
            Assert.Equal(401, (await MixedAsync(world, new ZitadelAllGuards(resource, world.Guards.StepUp(new(Mfa: true))))).Status);
        }

        [Fact]
        public async Task RefusesAnActorTokenNextToTheSessionOfACallerWithoutAnActor()
        {
            var (world, resource) = await StartAsync();
            var claims = new JsonObject { ["act"] = new JsonObject { ["sub"] = "eve" } };
            Assert.Equal(403, (await MixedAsync(world, new ZitadelAllGuards(resource, world.Guards.Actor()), claims)).Status);
        }

        [Fact]
        public async Task ChecksTheTokenCallerNextToAWeakerSession()
        {
            var (world, resource) = await StartAsync();
            var claims = new JsonObject { ["amr"] = new JsonArray("mfa") };
            var seen = await MixedAsync(world, new ZitadelAllGuards(resource, world.Guards.StepUp(new(Mfa: true))), claims);
            Assert.Equal((200, "bob"), (seen.Status, seen.Body));
        }

        [Fact]
        public async Task ALoginGuardInAChainDoesNotUseTheCookieNextToAToken()
        {
            var (world, resource) = await StartAsync();
            Assert.Equal(401, (await MixedAsync(world, new ZitadelAllGuards(world.Guards.Login(), resource))).Status);
        }

        [Fact]
        public async Task ALoginGuardIgnoresTheCookieNextToAToken()
        {
            var (world, _) = await StartAsync();
            Assert.Equal(401, (await world.SignedAsync(world.Guards.Login(), null, ("authorization", "Bearer abc"))).Status);
        }

        [Fact]
        public async Task ALoginAfterARejectDoesNotPassAServiceCaller()
        {
            var world = await World.StartAsync();
            var service = await world.ServiceAsync();
            var open = world.Guards.Reject(new() { Callers = [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service], Expectation = world.Expectation });
            Assert.Equal(200, (await world.CallAsync(open, null, service)).Status);
            Assert.Equal(401, (await world.CallAsync(new ZitadelAllGuards(open, world.Guards.Login()), null, service)).Status);
        }

        [Fact]
        public async Task TwoInstancesThatFindDifferentCallersRefuseTheToken()
        {
            var (world, _) = await StartAsync();
            var api = ZitadelResourceUrl.From("https://app.example.com");
            var first = world.Auth.Resource(api, verifier: new Verifier(new() { ["sub"] = "ada" })).Guard();
            var second = world.Auth.Resource(api, verifier: new Verifier(new() { ["sub"] = "bob" })).Guard();
            Assert.Equal(403, (await world.CallAsync(new ZitadelAllGuards(first, second), null, ("authorization", "Bearer abc"))).Status);
        }

        [Fact]
        public async Task DoesNotPassTheRoleOfAnotherInstanceOnTheTokenCaller()
        {
            var (world, resource) = await StartAsync();
            var other = await World.StartAsync(Member("t"));
            var both = new ZitadelAllGuards(resource, other.Guards.Role(Admin));
            world.Cookie = other.Cookie;
            Assert.Equal(401, (await MixedAsync(world, both)).Status);
        }
    }

    public class ARefusalWithoutACauseIsRecorded
    {
        [Fact]
        public async Task RecordsTheCodeOnTheSpanOfTheGuard()
        {
            var world = await World.StartAsync();
            var codes = new List<object?>();
            using var parent = new Activity("test").Start();
            using var listener = new ActivityListener
            {
                ShouldListenTo = source => source.Name == ZitadelAttributes.SourceName,
                Sample = (ref ActivityCreationOptions<ActivityContext> _) => ActivitySamplingResult.AllData,
                ActivityStopped = activity =>
                {
                    if (activity.OperationName == ZitadelAttributes.SpanGuardDecide && activity.TraceId == parent.TraceId)
                        codes.Add(activity.GetTagItem(ZitadelAttributes.ErrorCode));
                },
            };
            ActivitySource.AddActivityListener(listener);
            var request = Request(Url, headers: [("cookie", world.Cookie)]);
            var result = await Guarding.DecideAsync(world.Guards.Role(Admin), request, TestContext.Current.CancellationToken);
            Assert.IsType<ZitadelRefuse>(result);
            Assert.Equal(["permission_missing"], codes.Select(c => c?.ToString()));
        }
    }

    private sealed class Fixed(Func<ZitadelGuardResult> result) : IZitadelGuard
    {
        public int Calls;
        public string Name => "fixed";
        public Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
        {
            Calls++;
            return Task.FromResult(result());
        }
    }

    private static ZitadelPrincipal Caller(string id) => new(ZitadelPrincipalKind.User, ZitadelUserId.From(id), amr: ["mfa"]);
    private static Fixed Passing(string? id = null) => new(() => new ZitadelProceed(id is null ? null : Caller(id)));

    private static Func<ZitadelUserSession, ZitadelUserSession> Member(string? team, bool admin = true, string? scope = "orders:read") => user =>
    {
        var claims = new JsonObject();
        if (admin) claims["urn:zitadel:iam:org:project:roles"] = new JsonObject { ["admin"] = new JsonObject { ["t"] = "x" } };
        if (scope is not null) claims["scope"] = scope;
        return user with { Team = team is null ? null : ZitadelTeamId.From(team), Claims = new ZitadelClaims(claims.Element()) };
    };

    [Fact]
    public async Task BuiltInGuards()
    {
        var world = await World.StartAsync();
        var (guards, expectation) = (world.Guards, world.Expectation);
        Assert.Equal("user-1", (await world.SignedAsync(guards.Login())).Body);
        var login = await world.CallAsync(guards.Login(), null, Page);
        Assert.Equal(302, login.Status);
        Assert.Contains("/authorize?", login.Header("location"), StringComparison.Ordinal);
        Assert.Contains("zitadel-attempt", login.Header("set-cookie"), StringComparison.Ordinal);
        var api = await world.CallAsync(guards.Reject());
        Assert.Equal((401, "Bearer"), (api.Status, api.Header("www-authenticate")));
        Assert.Equal(200, (await world.SignedAsync(guards.Reject())).Status);

        var service = await world.ServiceAsync();
        var open = guards.Reject(new() { Callers = [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service], Expectation = expectation });
        Assert.Equal(200, (await world.CallAsync(open, null, service)).Status);
        var users = guards.Reject(new() { Expectation = expectation });
        Assert.Equal(403, (await world.CallAsync(users, null, service)).Status);

        var token = await world.ApiAsync();
        var weak = await world.CallAsync(guards.StepUp(new(Mfa: true), users), null, token);
        Assert.Contains("insufficient_user_authentication", weak.Header("www-authenticate"), StringComparison.Ordinal);
        Assert.Contains("acr_values=mfa", (await world.SignedAsync(guards.StepUp(new(Mfa: true)), null, Page)).Header("location"), StringComparison.Ordinal);
        var strong = await World.StartAsync(u => u with { Amr = ["mfa"] });
        Assert.Equal(200, (await strong.SignedAsync(strong.Guards.StepUp(new(Mfa: true)))).Status);
        Code("config_invalid", () => guards.StepUp(new(MaxAgeSeconds: 0)));

        var member = await World.StartAsync(Member("t"));
        Assert.Equal(200, (await member.SignedAsync(new ZitadelAllGuards(member.Guards.Login(), member.Guards.Role(Admin)))).Status);
        var second = Passing("b");
        Assert.Equal(403, (await world.CallAsync(new ZitadelAllGuards(new Fixed(() => ZitadelRefuse.Of(403, "permission_missing")), second))).Status);
        Assert.Equal(0, second.Calls);
        Field("guards", () => new ZitadelAllGuards());

        var bad = await world.CallAsync(users, null, ("authorization", "Bearer nonsense"));
        Assert.Equal("Bearer error=\"invalid_token\"", bad.Header("www-authenticate"));
        var ambiguous = await world.SignedAsync(users, null, ("authorization", "Bearer a b"));
        Assert.Equal((400, "Bearer error=\"invalid_request\""), (ambiguous.Status, ambiguous.Header("www-authenticate")));
        var before = await world.CallAsync(new ZitadelAllGuards(users, guards.StepUp(new(Mfa: true))), null, token);
        Assert.Contains("insufficient_user_authentication", before.Header("www-authenticate"), StringComparison.Ordinal);
        Assert.Equal(401, (await world.CallAsync(guards.Login(), HttpMethod.Post)).Status);
        Assert.Equal(401, (await world.SignedAsync(guards.StepUp(new(Mfa: true)), HttpMethod.Post)).Status);

        var inner = Passing();
        var wrapped = await guards.StepUp(new(Mfa: true), inner).DecideAsync(Get(Url), new ZitadelGuardContext(Caller("a")), TestContext.Current.CancellationToken);
        Assert.Equal(1, inner.Calls);
        Assert.IsType<ZitadelRefuse>(wrapped);
        var only = await guards.StepUp(new(Mfa: true), new ZitadelAllGuards(Passing())).DecideAsync(Get(Url), new ZitadelGuardContext(Caller("a")), TestContext.Current.CancellationToken);
        Assert.IsType<ZitadelRefuse>(only);

        var (first, other) = (Passing("a"), Passing("b"));
        var all = new ZitadelAllGuards(first, guards.StepUp(new(Mfa: true), first), guards.StepUp(new(Mfa: true), other));
        Assert.Equal(403, (await world.CallAsync(all)).Status);
        Assert.Equal((1, 1), (first.Calls, other.Calls));
        Assert.Equal(200, (await world.CallAsync(new ZitadelAllGuards(users, guards.Actor()), null, token)).Status);
        var later = await world.CallAsync(new ZitadelAllGuards(open, guards.StepUp(new(Mfa: true), users)), null, service);
        Assert.Equal((403, ""), (later.Status, later.Header("www-authenticate")));
        Assert.Equal(403, (await world.CallAsync(new ZitadelAllGuards(Passing("a"), Passing("b")))).Status);

        foreach (var (header, value, method, status) in new (string?, string, HttpMethod, int)[]
        {
            ("sec-fetch-site", "cross-site", HttpMethod.Get, 200), ("sec-fetch-site", "same-origin", HttpMethod.Post, 200),
            ("sec-fetch-site", "none", HttpMethod.Post, 200), (null, "", HttpMethod.Delete, 200), ("origin", App, HttpMethod.Put, 200),
            ("sec-fetch-site", "same-site", HttpMethod.Post, 403), ("sec-fetch-site", "cross-site", HttpMethod.Patch, 403),
            ("origin", "https://evil.example.com", HttpMethod.Post, 403), ("origin", "null", HttpMethod.Post, 403),
        })
        {
            foreach (var guard in new[] { guards.Login(), guards.Reject() })
                Assert.Equal(status, (await world.SignedAsync(guard, method, header is null ? [] : [(header, value)])).Status);
        }
        Assert.Equal(200, (await world.CallAsync(users, HttpMethod.Post, token, ("sec-fetch-site", "cross-site"))).Status);
    }

    [Fact]
    public async Task ActorGuard()
    {
        var boss = await World.StartAsync(u => u with { Actor = ZitadelUserId.From("boss") });
        Assert.Equal(403, (await boss.SignedAsync(boss.Guards.Actor())).Status);
        Assert.Equal(200, (await boss.SignedAsync(boss.Guards.Actor([ZitadelUserId.From("boss")]))).Status);
        Assert.Equal(403, (await boss.SignedAsync(boss.Guards.Actor([ZitadelUserId.From("support")]))).Status);
        var self = await World.StartAsync();
        Assert.Equal(200, (await self.SignedAsync(self.Guards.Actor())).Status);
        Assert.Equal(403, (await self.CallAsync(new ZitadelActorGuard(Passing()))).Status);
    }

    [Fact]
    public async Task AnswersASessionThatCannotBeRenewedWith401()
    {
        var world = await World.StartAsync(user => user with
        {
            Tokens = new ZitadelTokenSet(ZitadelAccessToken.From("expired"))
            {
                RefreshToken = ZitadelRefreshToken.From("refresh-1"),
                ExpiresAt = user.CreatedAt.AddMinutes(-5),
            },
        });
        world.Issuer.Answers["/token"] = () => Stub.Json("""{"error":"invalid_grant"}""", 400);
        Assert.Equal(401, (await world.SignedAsync(world.Guards.Reject())).Status);
    }

    [Fact]
    public async Task GivesAGuardWithoutSessionsNoCallerOfASession()
    {
        var world = await World.StartAsync();
        var tokenOnly = world.Auth.Resource(ZitadelResourceUrl.From(App), audiences: [ZitadelAudience.From(world.Issuer.ClientId)]).Guard();
        var all = new ZitadelAllGuards(world.Guards.Login(), world.Guards.StepUp(new(Mfa: true), tokenOnly));
        Assert.Equal(401, (await world.SignedAsync(all)).Status);
    }

    [Theory]
    [InlineData("GET", "text/html", 302)]
    [InlineData("HEAD", "text/html, application/xhtml+xml;q=0.9", 302)]
    [InlineData("GET", "application/json", 401)]
    [InlineData("POST", "text/html", 401)]
    public async Task ARedirectsOnlyABrowserPageLoad(string method, string accept, int status)
    {
        var world = await World.StartAsync();
        var seen = await world.CallAsync(world.Guards.Login(), new HttpMethod(method), ("accept", accept));
        Assert.Equal(status, seen.Status);
    }

    [Fact]
    public async Task AMissingAcceptIsNotABrowserPage()
    {
        var world = await World.StartAsync();
        var seen = await world.CallAsync(world.Guards.Login());
        Assert.Equal((401, "Bearer"), (seen.Status, seen.Header("www-authenticate")));
    }

    [Fact]
    public async Task ATokenCallerIsNotSentToTheLoginPage()
    {
        var world = await World.StartAsync();
        var seen = await world.CallAsync(world.Guards.Login(), null, Page, ("authorization", "Bearer abc"));
        Assert.Equal((401, "Bearer"), (seen.Status, seen.Header("www-authenticate")));
    }

    [Fact]
    public async Task AStepUpOfAnApiCallerIsChallengedNotRedirected()
    {
        var world = await World.StartAsync();
        var seen = await world.SignedAsync(world.Guards.StepUp(new(Mfa: true)));
        Assert.Equal(401, seen.Status);
        Assert.Contains("insufficient_user_authentication", seen.Header("www-authenticate"), StringComparison.Ordinal);
    }

    [Fact]
    public async Task ARoleOfAnApiCallerIsChallengedNotRedirected()
    {
        var world = await World.StartAsync(Member("t"));
        var seen = await world.CallAsync(world.Guards.Role(Admin));
        Assert.Equal((401, "Bearer"), (seen.Status, seen.Header("www-authenticate")));
    }

    private sealed class Decides(Func<bool> allowed) : IZitadelDecider
    {
        public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
            Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(_ => new ZitadelAnswer(allowed()))]);
    }

    [Fact]
    public async Task PermissionGuard()
    {
        var scoped = await World.StartAsync(Member("t"));
        Assert.Equal(200, (await scoped.SignedAsync(scoped.Guards.Scope(ZitadelScope.From("orders:read")))).Status);
        Assert.Equal(403, (await scoped.SignedAsync(scoped.Guards.Scope(ZitadelScope.From("admin")))).Status);
        var edit = ZitadelAction.From("edit");
        var target = new ZitadelObjectRef("order", "1");
        foreach (var (decide, on, status) in new (Func<bool>, ZitadelObjectRef?, int)[]
        {
            (() => true, null, 200), (() => false, null, 403), (() => true, target, 200),
            (() => throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable), null, 503), (() => throw new InvalidOperationException("boom"), null, 403),
        })
        {
            var world = await World.StartAsync(Member("t"), new Decides(decide));
            Assert.Equal(status, (await world.SignedAsync(world.Guards.Permission(edit, on))).Status);
        }
        Field("decider", () => scoped.Guards.Permission(ZitadelAction.From("read")));
    }

    [Fact]
    public async Task ARoleGuardNeedsATeam()
    {
        foreach (var (team, admin, status) in new (string?, bool, int)[] { ("t", true, 200), ("other", true, 200), (null, false, 403), (null, true, 403) })
        {
            var world = await World.StartAsync(Member(team, admin, null));
            var got = (await world.SignedAsync(world.Guards.Role(Admin))).Status;
            Assert.True(got == (team == "other" ? 403 : status), $"{team}: {got}");
        }
        var named = await World.StartAsync(Member("t"));
        Assert.Equal(403, (await named.SignedAsync(named.Guards.Role(Admin, team: ZitadelTeamId.From("other")))).Status);
    }

    // An application of the hosted mode. The server answers each probe with the status, and with a user of the project on 200.
    private sealed class Hosted
    {
        public ZitadelAuth Auth;

        public Hosted(int status, ZitadelSignInOptions? signIn = null) => Auth = new(
            new() { Issuer = "https://id.example.com", ProjectId = "abc", ProjectSecret = ZitadelSecret.From("x"), SignIn = signIn },
            new() { Http = new Stub(_ => Task.FromResult(Stub.Json("""{"session_id":"s","project_id":"abc","user_id":"ada"}""", status))) });

        public ZitadelGuards Guards => Auth.Guards;
        public Task<Seen> DecideAsync(IZitadelGuard guard, string target, HttpMethod? method = null, params (string, string)[] headers) =>
            ServeAsync(guard, Request(target, method, [("cookie", "__Host-zitadel_session_abc=tok"), .. headers]));
    }

    [Fact]
    public async Task AHostedUserPassesTheLoginGuard()
    {
        var hosted = new Hosted(200);
        Assert.Equal("ada", (await hosted.DecideAsync(hosted.Guards.Login(), "/a")).Body);
    }

    [Fact]
    public async Task AHostedGuardSendsToTheLoginPage()
    {
        var hosted = new Hosted(401, new(TeamId: "acme"));
        var response = await hosted.DecideAsync(hosted.Guards.Login(), "/reports?tab=open", null, Page);
        Assert.Equal((302, "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme"), (response.Status, response.Header("location")));
        Assert.Single(response.Response.SetCookies());
        Assert.Equal("private, no-store", response.Header("cache-control"));
    }

    [Fact]
    public async Task AGuardCanHaveItsOwnSignInOptions()
    {
        var hosted = new Hosted(401);
        var response = await hosted.DecideAsync(hosted.Guards.Login(new(FlowPurpose: "reauth")), "/a", null, Page);
        Assert.Equal("/login?flow_purpose=reauth&next=%2Fa", response.Header("location"));
        Assert.Equal(500, (await hosted.DecideAsync(hosted.Guards.Login(new(FlowPurpose: "other")), "/a", null, Page)).Status);
    }

    [Fact]
    public async Task AHostedGuardRefusesAWrite()
    {
        var hosted = new Hosted(401);
        Assert.Equal(401, (await hosted.DecideAsync(hosted.Guards.Login(), "/a", HttpMethod.Post)).Status);
    }

    [Fact]
    public async Task AHostedApiCallerIsChallengedNotRedirected()
    {
        var hosted = new Hosted(401);
        var response = await hosted.DecideAsync(hosted.Guards.Login(), "/a", null, ("accept", "application/json"));
        Assert.Equal((401, "Bearer"), (response.Status, response.Header("www-authenticate")));
    }

    [Fact]
    public async Task ALoginPageBehindItsGuardIsAnError()
    {
        var hosted = new Hosted(401);
        Assert.Equal(500, (await hosted.DecideAsync(hosted.Guards.Login(), "/login/", null, Page)).Status);
    }

    [Fact]
    public async Task AHostedGuardAnswers503WithoutAVerdict()
    {
        var hosted = new Hosted(500);
        var response = await hosted.DecideAsync(hosted.Guards.Login(), "/a");
        Assert.Equal(503, response.Status);
        Assert.Empty(response.Response.SetCookies());
    }

    [Fact]
    public async Task SignedOutGuard()
    {
        foreach (var (status, target, want, location) in new[]
        {
            (200, "/login", 302, "/home"), (401, "/login", 200, ""), (500, "/login", 200, ""), (200, "/login?flow=1", 200, ""),
            (200, "/login?auth_request=1", 200, ""), (200, "/login?flow_purpose=reauth", 200, ""), (200, "/login?flow_purpose=login", 302, "/home"),
            (200, "/home/", 500, ""),
        })
        {
            var hosted = new Hosted(status);
            var response = await hosted.DecideAsync(hosted.Guards.SignedOut("/home"), target);
            Assert.True((want, location) == (response.Status, response.Header("location")), $"{status} {target}: {response.Status}");
        }
    }

    [Fact]
    public async Task AVisitorOfTheSignedOutPageHasNoCaller()
    {
        foreach (var status in new[] { 401, 500 })
        {
            var hosted = new Hosted(status);
            Assert.Equal("nobody", (await hosted.DecideAsync(hosted.Guards.SignedOut("/home"), "/login")).Body);
        }
    }

    [Fact]
    public void ASignedOutGuardNeedsALocalTarget() => Field("redirectTo", () => new Hosted(200).Guards.SignedOut("//evil.example"));

    private const string Api = "https://orders.example.com";

    private sealed class Verifier(Dictionary<string, object> claims) : IZitadelTokenVerifier
    {
        public Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default) =>
            Task.FromResult(new ZitadelV4Dialect().Principal(new ZitadelClaims(System.Text.Json.JsonSerializer.SerializeToElement(claims)), token));
    }

    [Fact]
    public async Task ARejectGuardChecksProofs()
    {
        var sender = new ZitadelDPoPSender(ZitadelFakes.Signer());
        var verifier = new Verifier(new() { ["sub"] = "ada", ["auth_time"] = 1_700_000_000, ["cnf"] = new Dictionary<string, string> { ["jkt"] = sender.Thumbprint } });
        var issuer = new ZitadelFakeIssuer();
        var guards = new ZitadelAuth(issuer.Config(), issuer.Options() with { TokenVerifier = verifier }).Guards;
        var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache()));
        var expectation = new ZitadelExpectation(ZitadelIssuer.From("https://id.example.com"), [ZitadelAudience.From(Api)]);
        var address = ZitadelResourceUrl.From(Api);
        ZitadelRejectOptions Proven() => new() { Expectation = expectation, ProofAddress = address, Proofs = [checker] };
        var proven = guards.Reject(Proven());
        var plain = guards.Reject(new() { Expectation = expectation });
        HttpRequestMessage Bearer() => Get($"{Api}/orders", ("authorization", "Bearer at"));
        async Task<HttpRequestMessage> Signed()
        {
            var request = Get($"{Api}/orders");
            await sender.ProveAsync(request, ZitadelAccessToken.From("at"), null, TestContext.Current.CancellationToken);
            return request;
        }
        foreach (var (guard, request, status, says) in new[]
        {
            (proven, await Signed(), 200, ""), (proven, Bearer(), 401, "DPoP error=\"invalid_token\""),
            (plain, Bearer(), 401, "Bearer error=\"invalid_token\""), (plain, await Signed(), 401, "Bearer error=\"invalid_token\""),
            (proven, Get($"{Api}/orders"), 401, "DPoP algs="),
        })
        {
            var response = await ServeAsync(guard, request);
            Assert.Equal(status, response.Status);
            Assert.StartsWith(says, response.Header("www-authenticate"), StringComparison.Ordinal);
        }
        foreach (var options in new[]
        {
            Proven() with { Expectation = null }, Proven() with { ProofAddress = ZitadelResourceUrl.From("http://localhost:1") } with { ProofAddress = null },
            Proven() with { Proofs = [] }, Proven() with { Proofs = [null!] },
        })
            Field("proofs", () => guards.Reject(options));
        var scope = guards.Scope(ZitadelScope.From("a"), Proven());
        Assert.Equal(401, (await ServeAsync(scope, Bearer())).Status);
    }

    [Fact]
    public async Task Answers429ToAUserWithTooManyUnexpiredProofs()
    {
        var sender = new ZitadelDPoPSender(ZitadelFakes.Signer());
        var verifier = new Verifier(new() { ["sub"] = "ada", ["auth_time"] = 1_700_000_000, ["cnf"] = new Dictionary<string, string> { ["jkt"] = sender.Thumbprint } });
        var issuer = new ZitadelFakeIssuer();
        var guards = new ZitadelAuth(issuer.Config(), issuer.Options() with { TokenVerifier = verifier }).Guards;
        var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache()), maxProofsPerUser: 1);
        var guard = guards.Reject(new()
        {
            Expectation = new ZitadelExpectation(ZitadelIssuer.From("https://id.example.com"), [ZitadelAudience.From(Api)]),
            ProofAddress = ZitadelResourceUrl.From(Api),
            Proofs = [checker],
        });
        async Task<HttpRequestMessage> Signed()
        {
            var request = Get($"{Api}/orders");
            await sender.ProveAsync(request, ZitadelAccessToken.From("at"), null, TestContext.Current.CancellationToken);
            return request;
        }
        await ServeAsync(guard, await Signed());
        var response = await ServeAsync(guard, await Signed());
        Assert.Equal(429, response.Status);
        Assert.Equal("5", response.Header("retry-after"));
        Assert.Equal("", response.Header("www-authenticate"));
    }

    [Fact]
    public async Task AllKeepsTheHeadersOfEveryGuard()
    {
        static Fixed Adding(string name, ZitadelPrincipal? principal = null) =>
            new(() => new ZitadelProceed(principal, null, new Dictionary<string, string> { [name] = "1" }));
        var both = await ServeAsync(new ZitadelAllGuards(Adding("dpop-nonce"), Adding("x-other")), Get(Url));
        Assert.Equal(("1", "1"), (both.Header("dpop-nonce"), both.Header("x-other")));
        var world = await World.StartAsync();
        var first = Adding("dpop-nonce", Caller("a"));
        var again = await ServeAsync(new ZitadelAllGuards(first, world.Guards.StepUp(new(Mfa: true), first)), Get(Url));
        Assert.Equal("1", again.Header("dpop-nonce"));
    }

    [Fact]
    public async Task GuardOptionsThatTheGuardDoesNotUseAreRefused()
    {
        var world = await World.StartAsync();
        var (guards, scope, team) = (world.Guards, ZitadelScope.From("orders:read"), ZitadelTeamId.From("t"));
        // The other options of the Node case have no parameter here, so the compiler refuses them.
        Field("signIn", () => guards.Login(new()));
        Field("problemDetails", () => guards.Role(Admin, new() { ProblemDetails = true }));
        Field("problemDetails", () => guards.Scope(scope, new() { ProblemDetails = true }));
        guards.Role(Admin, new() { Callers = [ZitadelPrincipalKind.User] }, team);
        guards.Reject(new() { ProblemDetails = true });
    }

    public class AGuardOnlyReusesACallerOfItsOwnInstance
    {
        private const string OtherSecret = "another-secret-with-more-than-32-bytes";

        [Fact]
        public async Task ACallerOfAnotherInstanceIsNotReused()
        {
            var issuer = new ZitadelFakeIssuer();
            var first = new ZitadelAuth(issuer.Config(), issuer.Options());
            var second = new ZitadelAuth(issuer.Config() with { Secrets = [ZitadelSecret.From(OtherSecret)] }, issuer.Options());
            var request = await ZitadelFakeUser.Named("ada").RequestAsync(HttpMethod.Get, "/orders", issuer.Clock);

            var answer = await new ZitadelAllGuards(first.Guards.Login(), second.Guards.Login()).DecideAsync(request, null, TestContext.Current.CancellationToken);

            Assert.IsNotType<ZitadelProceed>(answer);
        }

        [Fact]
        public async Task TheSameInstanceReusesItsCaller()
        {
            var issuer = new ZitadelFakeIssuer();
            var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
            var request = await ZitadelFakeUser.Named("ada").RequestAsync(HttpMethod.Get, "/orders", issuer.Clock);

            var answer = await new ZitadelAllGuards(auth.Guards.Login(), auth.Guards.Login()).DecideAsync(request, null, TestContext.Current.CancellationToken);

            Assert.IsType<ZitadelProceed>(answer);
        }

        [Fact]
        public async Task ARoleGuardOfAnotherInstanceIsNotRunOnTheCallerOfThisOne()
        {
            var world = await World.StartAsync(Member("t"));
            var other = new ZitadelAuth(world.Issuer.Config() with { Secrets = [ZitadelSecret.From(OtherSecret)] }, world.Issuer.Options());
            var all = new ZitadelAllGuards(world.Guards.Login(), other.Guards.Role(Admin));
            Assert.Equal(401, (await world.SignedAsync(all)).Status);
        }

        [Fact]
        public async Task ARejectGuardOfAnotherInstanceDoesNotReuseTheCallerOfThisOne()
        {
            var world = await World.StartAsync();
            var other = new ZitadelAuth(world.Issuer.Config() with { Secrets = [ZitadelSecret.From(OtherSecret)] }, world.Issuer.Options());
            var all = new ZitadelAllGuards(world.Guards.Reject(), other.Guards.Reject());
            Assert.Equal(401, (await world.SignedAsync(all)).Status);
        }
    }
}
