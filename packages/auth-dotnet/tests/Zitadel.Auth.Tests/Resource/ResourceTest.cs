using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class ResourceTest
{
    private const string Address = "https://orders.example.com";
    private const string Orders = "https://orders.example.com/orders";
    private const string Algorithms = "RS256 PS256 ES256 ES384";

    // .NET has no built-in Ed25519, so EdDSA is not in the list.
    private static readonly IReadOnlyList<IZitadelAlgorithm> All = [.. ZitadelStandardAlgorithms.All];

    private sealed class Checker(bool binds, Action? check = null) : IZitadelProofChecker
    {
        public int Calls { get; private set; }
        public bool BindsKey => binds;
        public Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims,
            CancellationToken cancellationToken = default)
        {
            Calls++;
            check?.Invoke();
            return Task.FromResult<IReadOnlyDictionary<string, string>>(new Dictionary<string, string>());
        }
    }

    private static async Task<HttpResponseMessage> HandleAsync(IZitadelGuard guard, HttpRequestMessage request,
        Func<ZitadelProceed, Task<string>>? body = null)
    {
        var result = await guard.DecideAsync(request);
        if (result is not ZitadelProceed proceed) return Guarding.Response(result, request);
        var response = new HttpResponseMessage { Content = new StringContent(body is null ? proceed.Principal!.Id.Value : await body(proceed)) };
        foreach (var (name, value) in proceed.Headers ?? new Dictionary<string, string>()) response.Headers.TryAddWithoutValidation(name, value);
        return response;
    }

    private sealed class Api
    {
        public ZitadelFakeIssuer Issuer { get; } = new();
        public ZitadelAuth Auth { get; }
        public ZitadelProtectedResource Resource { get; }

        public Api(IReadOnlyList<ZitadelScope>? scopes = null, IReadOnlyList<ZitadelRole>? roles = null,
            IReadOnlyList<ZitadelPrincipalKind>? callers = null, IReadOnlyList<IZitadelProofChecker>? proofs = null,
            IZitadelTokenVerifier? verifier = null, IZitadelDecider? decider = null)
        {
            Auth = new(Issuer.Config(), decider is null ? Issuer.Options() : Issuer.Options() with { Decider = decider });
            Resource = Auth.Resource(ZitadelResourceUrl.From(Address), verifier: verifier,
                audiences: [ZitadelAudience.From(Issuer.ClientId)], scopes: scopes, roles: roles, callers: callers, proofs: proofs);
        }

        public Task<HttpResponseMessage> CallAsync(string? authorization = null, string url = Address + "/") =>
            HandleAsync(Resource.Guard(), authorization is null ? Get(url) : Get(url, ("authorization", authorization)));

        public async Task<string> BearerAsync(JsonObject? claims = null, string type = "at+jwt") =>
            $"Bearer {await Issuer.TokenAsync(claims, type)}";
    }

    private static JsonObject Bound(string jkt = "x") => new() { ["cnf"] = new JsonObject { ["jkt"] = jkt } };

    public class ACustomDeciderAnswersTheRolesAndScopesOfAnApi
    {
        private sealed class Ruling(string kind, Func<ZitadelQuestion, ZitadelAnswer> answer) : IZitadelDecider
        {
            public IReadOnlyList<string> Answers => [kind];

            public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
                Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(answer)]);
        }

        private static JsonObject HoldingAdmin => new()
        {
            ["urn:zitadel:iam:org:project:roles"] = new JsonObject { ["admin"] = new JsonObject { ["team-1"] = "example.com" } },
            ["urn:zitadel:iam:user:resourceowner:id"] = "team-1",
        };

        [Fact]
        public async Task RefusesARoleTheDeciderDenies()
        {
            var api = new Api(roles: [ZitadelRole.From("admin")], decider: new Ruling("role", _ => new(false, "denied")));
            Assert.Equal(403, (int)(await api.CallAsync(await api.BearerAsync(HoldingAdmin))).StatusCode);
        }

        [Fact]
        public async Task RefusesAScopeTheDeciderDenies()
        {
            var api = new Api(scopes: [ZitadelScope.From("todos:delete")], decider: new Ruling("scope", _ => new(false, "denied")));
            Assert.Equal(403, (int)(await api.CallAsync(await api.BearerAsync(new() { ["scope"] = "todos:delete" }))).StatusCode);
        }

        [Fact]
        public async Task AnswersATemporaryErrorOfTheDeciderAsTheGuardsDo()
        {
            var api = new Api(roles: [ZitadelRole.From("admin")],
                decider: new Ruling("role", _ => throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable)));
            Assert.Equal(503, (int)(await api.CallAsync(await api.BearerAsync(HoldingAdmin))).StatusCode);
        }

        [Fact]
        public async Task RefusesAnErrorOfTheDeciderThatIsNotTemporary()
        {
            var api = new Api(roles: [ZitadelRole.From("admin")], decider: new Ruling("role", _ => throw new InvalidOperationException("broken")));
            Assert.Equal(403, (int)(await api.CallAsync(await api.BearerAsync(HoldingAdmin))).StatusCode);
        }
    }

    public class AResourceDenialKeepsTheErrorOfTheDecider
    {
        private sealed class Throws(Exception error) : IZitadelDecider
        {
            public IReadOnlyList<string> Answers => ["scope"];

            public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
                throw error;
        }

        [Fact]
        public async Task AttachesTheErrorAsTheCauseOfTheDenial()
        {
            var error = new InvalidOperationException("broken");
            var api = new Api(scopes: [ZitadelScope.From("todos:delete")], decider: new Throws(error));
            var authorization = await api.BearerAsync(new() { ["scope"] = "todos:delete" });
            var result = (ZitadelRefuse)await api.Resource.Guard().DecideAsync(Get(Address + "/", ("authorization", authorization)));
            Assert.Equal(403, result.Status);
            Assert.Same(error, result.Cause);
        }
    }

    public class ABoundTokenNeedsACheckOfItsKey
    {
        [Theory]
        [InlineData(false, 401)]
        [InlineData(true, 200)]
        public async Task AnswersABoundTokenWithAChecker(bool binds, int status)
        {
            var api = new Api(proofs: [new Checker(binds)]);
            Assert.Equal(status, (int)(await api.CallAsync(await api.BearerAsync(Bound()))).StatusCode);
        }

        [Fact]
        public async Task NeedsEveryCheckerThatBindsToAgree()
        {
            var ignores = new Checker(false);
            var binding = new Checker(true, () => throw new ZitadelAuthException(ZitadelErrorCode.ProofInvalid));
            foreach (var proofs in new IReadOnlyList<IZitadelProofChecker>[] { [ignores, binding], [binding, ignores] })
            {
                var api = new Api(proofs: proofs);
                Assert.Equal(401, (int)(await api.CallAsync(await api.BearerAsync(Bound()))).StatusCode);
            }
        }
    }

    public class ARoleNeedsAnActiveTeam
    {
        private static JsonObject Holding(params (string Role, string Team)[] grants)
        {
            var roles = new JsonObject();
            foreach (var (role, team) in grants) roles[role] = new JsonObject { [team] = "example.com" };
            return new() { ["urn:zitadel:iam:org:project:roles"] = roles, ["urn:zitadel:iam:user:resourceowner:id"] = "team-1" };
        }

        private sealed class Teamless : IZitadelTokenVerifier
        {
            public Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default) =>
                Task.FromResult(new ZitadelV5Dialect().Principal(
                    new ZitadelClaims(new JsonObject { ["sub"] = "u", ["sid"] = "s", ["roles"] = new JsonArray("admin") }.Element()), token));
        }

        [Fact]
        public async Task RefusesARoleOfACallerWithoutAnActiveTeam()
        {
            var api = new Api(roles: [ZitadelRole.From("admin")], verifier: new Teamless());
            Assert.Equal(403, (int)(await api.CallAsync("Bearer t")).StatusCode);
        }

        [Fact]
        public async Task NeedsEveryListedRoleInOneTeam()
        {
            var api = new Api(roles: [ZitadelRole.From("a"), ZitadelRole.From("b")]);
            Assert.Equal(403, (int)(await api.CallAsync(await api.BearerAsync(Holding(("a", "team-1"))))).StatusCode);
            Assert.Equal(403, (int)(await api.CallAsync(await api.BearerAsync(Holding(("a", "team-1"), ("b", "team-2"))))).StatusCode);
            Assert.Equal(200, (int)(await api.CallAsync(await api.BearerAsync(Holding(("a", "team-1"), ("b", "team-1"))))).StatusCode);
        }

        [Fact]
        public async Task NeedsARoleInTheOwnTeamAndAUser()
        {
            var api = new Api(roles: [ZitadelRole.From("r")]);
            Assert.Equal(403, (int)(await api.CallAsync(await api.BearerAsync())).StatusCode);
            var service = await api.BearerAsync(new() { ["sub"] = "s", ["client_id"] = "s", ["auth_time"] = null, ["sid"] = null });
            Assert.Equal(403, (int)(await api.CallAsync(service)).StatusCode);
        }
    }

    public class DocumentAndConfiguration
    {
        [Fact]
        public void PublishesItsMetadata()
        {
            var document = JsonNode.Parse(new Api(scopes: [ZitadelScope.From("a")]).Resource.Document.ToJson())!;
            Assert.Equal(Address, document["resource"].Text());
            Assert.Equal(["a"], document["scopes_supported"].Texts());
        }

        [Fact]
        public async Task TakesATokenForThePortlessFormOfAnAddressWithTheDefaultPort()
        {
            var api = new Api();
            var resource = api.Auth.Resource(ZitadelResourceUrl.From(Address + ":443"));
            var authorization = await api.BearerAsync(new() { ["aud"] = Address });
            var response = await HandleAsync(resource.Guard(), Get(Address, ("authorization", authorization)));
            Assert.Equal(200, (int)response.StatusCode);
        }

        [Theory]
        [InlineData("http://orders.example.com")]
        [InlineData("nonsense")]
        [InlineData(Address + "?a=1")]
        public void RefusesAnAddressThatIsNoResource(string address) =>
            Code("config_invalid", () => ZitadelResourceUrl.From(address));
    }

    public class ACustomListOfAudiencesReplacesTheAddress
    {
        [Theory]
        [InlineData("client", Address, 401)]
        [InlineData("client", "client", 200)]
        [InlineData(null, Address, 200)]
        public async Task AcceptsOnlyTheConfiguredAudiences(string? listed, string audience, int status)
        {
            var api = new Api();
            var resource = api.Auth.Resource(ZitadelResourceUrl.From(Address),
                audiences: listed is null ? [] : [ZitadelAudience.From(listed)]);
            var authorization = await api.BearerAsync(new() { ["aud"] = audience });
            var response = await HandleAsync(resource.Guard(), Get(Address, ("authorization", authorization)));
            Assert.Equal(status, (int)response.StatusCode);
        }
    }

    public class EveryChallengeNamesTheScopes
    {
        [Theory]
        [InlineData(null)]
        [InlineData("x")]
        public async Task NamesTheScopesInThe401(string? audience)
        {
            var api = new Api(scopes: [ZitadelScope.From("orders:read")]);
            var response = await api.CallAsync(audience is null ? null : await api.BearerAsync(new() { ["aud"] = audience }));
            Assert.Contains("scope=\"orders:read\"", response.Head("www-authenticate"));
        }
    }

    public class ExpiredAndBoundAndForgedTokens
    {
        [Theory]
        [InlineData("""{"aud":"x"}""", "at+jwt")]
        [InlineData("""{"exp":1}""", "at+jwt")]
        [InlineData("{}", "JWT")]
        [InlineData("""{"cnf":{"jkt":"x"}}""", "at+jwt")]
        public async Task RefusesWithInvalidToken(string claims, string type)
        {
            var api = new Api();
            var response = await api.CallAsync(await api.BearerAsync(JsonNode.Parse(claims)!.AsObject(), type));
            Assert.Equal(401, (int)response.StatusCode);
            Assert.Contains("error=\"invalid_token\"", response.Head("www-authenticate"));
        }

        [Theory]
        [InlineData("""{"jti":"1","sid":null,"auth_time":null}""", 200)]
        [InlineData("""{"jti":"1"}""", 401)]
        [InlineData("""{"sid":null}""", 401)]
        public async Task AcceptsTheJwtAccessTokenOfZitadelV4ByItsClaims(string claims, int status)
        {
            var api = new Api(callers: [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service]);
            var token = await api.BearerAsync(JsonNode.Parse(claims)!.AsObject(), "JWT");
            Assert.Equal(status, (int)(await api.CallAsync(token)).StatusCode);
        }

        [Fact]
        public async Task DoesNotTakeAV4JwtWithoutALoginTraceForAUser()
        {
            var api = new Api();
            var token = await api.BearerAsync(new() { ["jti"] = "1", ["sid"] = null, ["auth_time"] = null }, "JWT");
            Assert.Equal(403, (int)(await api.CallAsync(token)).StatusCode);
        }

        [Fact]
        public async Task DoesNotTakeAServiceTokenWithItsOwnUserIdForAUser()
        {
            var api = new Api();
            var token = await api.BearerAsync(new() { ["sub"] = "123", ["client_id"] = "robot", ["sid"] = null, ["auth_time"] = null });
            Assert.Equal(403, (int)(await api.CallAsync(token)).StatusCode);
        }

        [Fact]
        public async Task RunsEveryProofChecker()
        {
            var checker = new Checker(false);
            var api = new Api(proofs: [checker]);
            await api.CallAsync(await api.BearerAsync());
            Assert.Equal(1, checker.Calls);
        }
    }

    public class Guard
    {
        [Fact]
        public async Task AcceptsASignedToken()
        {
            var api = new Api();
            var response = await api.CallAsync(await api.BearerAsync());
            Assert.Equal("user-1", await response.Content.ReadAsStringAsync());
        }

        [Fact]
        public async Task ChallengesARequestWithoutAToken()
        {
            var response = await new Api().CallAsync();
            Assert.Equal(401, (int)response.StatusCode);
            Assert.Equal($"Bearer resource_metadata=\"{Address}/.well-known/oauth-protected-resource\"", response.Head("www-authenticate"));
        }

        [Theory]
        [InlineData("Bearer a, Bearer b")]
        [InlineData("Bearer a b")]
        [InlineData("DPoP")]
        public async Task AnswersWith400(string authorization) =>
            Assert.Equal(400, (int)(await new Api().CallAsync(authorization)).StatusCode);

        [Fact]
        public async Task TakesAnotherSchemeForNoToken()
        {
            var response = await new Api().CallAsync("Basic abc");
            Assert.Equal(401, (int)response.StatusCode);
            Assert.DoesNotContain("error", response.Head("www-authenticate"));
        }

        [Fact]
        public async Task RefusesATokenInTheQuery()
        {
            var api = new Api();
            Assert.Equal(400, (int)(await api.CallAsync(await api.BearerAsync(), Address + "/?access_token=x")).StatusCode);
        }

        [Fact]
        public async Task AsksForAMissingScope()
        {
            var api = new Api(scopes: [ZitadelScope.From("orders:read")]);
            var response = await api.CallAsync(await api.BearerAsync());
            Assert.Equal(403, (int)response.StatusCode);
            Assert.Contains("error=\"insufficient_scope\", scope=\"orders:read\"", response.Head("www-authenticate"));
            Assert.Equal(200, (int)(await api.CallAsync(await api.BearerAsync(new() { ["scope"] = "orders:read" }))).StatusCode);
        }

        [Fact]
        public async Task AsksTheServerAboutAnOpaqueToken()
        {
            var api = new Api();
            api.Issuer.Answers["/introspect"] = () => Stub.Json(Active(api.Issuer).ToJsonString());
            Assert.Equal(200, (int)(await api.CallAsync("Bearer opaque")).StatusCode);
            Assert.Equal("/introspect", api.Issuer.Requests[^1].Url.AbsolutePath);
        }

        [Fact]
        public async Task ChecksAProofOnceWhenAllUsesTheGuardTwice()
        {
            var checker = new Checker(true);
            var api = new Api(proofs: [checker]);
            var all = new ZitadelAllGuards(api.Resource.Guard(), api.Auth.Guards.StepUp(new(), api.Resource.Guard()));
            await all.DecideAsync(Get(Address, ("authorization", await api.BearerAsync(Bound()))));
            Assert.Equal(1, checker.Calls);
        }
    }

    private static JsonObject Active(ZitadelFakeIssuer issuer) => new()
    {
        ["active"] = true,
        ["iss"] = issuer.Issuer,
        ["aud"] = new JsonArray(issuer.ClientId),
        ["sub"] = "u",
        ["amr"] = new JsonArray("pwd"),
        ["exp"] = issuer.Clock.Now().ToUnixTimeSeconds() + 600,
    };

    // An API with a DPoP checker, and a client with its key and bound token.
    private sealed class DpopApi
    {
        private readonly ZitadelDPoPSender _sender;
        public ZitadelFakeIssuer Issuer { get; } = new();
        public ZitadelProtectedResource Resource { get; }
        public string Token { get; private set; } = "";
        public string Unbound { get; private set; } = "";

        private DpopApi(bool allowBearer, IReadOnlyList<ZitadelScope>? scopes, bool checks, ZitadelSealer? nonce, IZitadelCache? cache, int maxProofsPerUser)
        {
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache ?? new ZitadelMemoryCache(clock: Issuer.Clock)), All,
                nonce: nonce, allowBearer: allowBearer, clock: Issuer.Clock,
                maxProofsPerUser: maxProofsPerUser);
            var auth = new ZitadelAuth(Issuer.Config(), Issuer.Options());
            Resource = auth.Resource(ZitadelResourceUrl.From(Address), audiences: [ZitadelAudience.From(Issuer.ClientId)],
                scopes: scopes, proofs: checks ? [checker] : null);
            _sender = new(ZitadelFakes.Signer(), Issuer.Clock);
        }

        public static async Task<DpopApi> CreateAsync(bool allowBearer = false, IReadOnlyList<ZitadelScope>? scopes = null,
            bool checks = true, ZitadelSealer? nonce = null, IZitadelCache? cache = null, int maxProofsPerUser = 5000)
        {
            var api = new DpopApi(allowBearer, scopes, checks, nonce, cache, maxProofsPerUser);
            api.Token = await api.Issuer.TokenAsync(Bound(api._sender.Thumbprint));
            api.Unbound = await api.Issuer.TokenAsync();
            return api;
        }

        // What the server sees: an internal address, and a proof for the given one.
        public async Task<HttpResponseMessage> SendAsync(string scheme, string value, string? signedFor = null, string? nonce = null)
        {
            var request = Get("http://10.0.0.1:8080/orders");
            if (scheme.Length > 0) request.Headers.TryAddWithoutValidation("authorization", $"{scheme} {value}");
            if (signedFor is not null)
            {
                var proven = Get(signedFor);
                await _sender.ProveAsync(proven, ZitadelAccessToken.From(value), nonce);
                request.Headers.TryAddWithoutValidation("dpop", proven.Headers.NonValidated["dpop"].ToString());
            }
            return await HandleAsync(Resource.Guard(), request);
        }
    }

    public class DPoP
    {
        [Theory]
        [InlineData("a proven token", false, "DPoP", "token", Orders, 200, "")]
        [InlineData("the htu of another host", false, "DPoP", "token", "https://evil.example.com/orders", 401, "DPoP error=\"invalid_dpop_proof\"")]
        [InlineData("no proof", false, "DPoP", "token", null, 401, "DPoP error=\"invalid_dpop_proof\"")]
        [InlineData("no token", false, "", "", null, 401, "DPoP resource_metadata=|algs=\"" + Algorithms + "\"")]
        [InlineData("a stolen token as bearer", false, "Bearer", "token", null, 401, "DPoP error=\"invalid_token\"")]
        [InlineData("a stolen token, bearer allowed", true, "Bearer", "token", null, 401, "Bearer error=\"invalid_token\"")]
        [InlineData("a bound bearer token with proof", true, "Bearer", "token", Orders, 401, "Bearer error=\"invalid_token\"")]
        [InlineData("an unbound token", false, "Bearer", "unbound", null, 401, "DPoP error=\"invalid_token\"")]
        [InlineData("an unbound token, bearer allowed", true, "Bearer", "unbound", null, 200, "")]
        [InlineData("an unbound token as DPoP", true, "DPoP", "unbound", Orders, 401, "DPoP error=\"invalid_token\"|Bearer resource_metadata")]
        [InlineData("no token, bearer allowed", true, "", "", null, 401, "Bearer resource_metadata|DPoP resource_metadata")]
        public async Task Answers(string name, bool allowBearer, string scheme, string which, string? signedFor, int status, string says)
        {
            var api = await DpopApi.CreateAsync(allowBearer);
            var value = which == "token" ? api.Token : which == "unbound" ? api.Unbound : "";
            var response = await api.SendAsync(scheme, value, signedFor);
            Assert.True(status == (int)response.StatusCode, $"{name}: {response.StatusCode}");
            foreach (var text in says.Split('|', StringSplitOptions.RemoveEmptyEntries))
                Assert.Contains(text, response.Head("www-authenticate"));
        }

        [Theory]
        [InlineData(true)]
        [InlineData(false)]
        public async Task RefusesTheDPoPSchemeOnAnApiWithoutAChecker(bool bound)
        {
            var api = await DpopApi.CreateAsync(checks: false);
            var response = await api.SendAsync("DPoP", bound ? api.Token : api.Unbound, Orders);
            Assert.Equal(401, (int)response.StatusCode);
            Assert.StartsWith("Bearer error=\"invalid_token\"", response.Head("www-authenticate"));
        }

        [Fact]
        public async Task NamesAMissingScope()
        {
            var api = await DpopApi.CreateAsync(scopes: [ZitadelScope.From("x")]);
            var response = await api.SendAsync("DPoP", api.Token, Orders);
            Assert.Equal(403, (int)response.StatusCode);
            Assert.Contains("DPoP error=\"insufficient_scope\", scope=\"x\"", response.Head("www-authenticate"));
        }

        [Fact]
        public async Task Answers429ToAUserWithTooManyUnexpiredProofs()
        {
            var api = await DpopApi.CreateAsync(maxProofsPerUser: 1);
            await api.SendAsync("DPoP", api.Token, Orders);
            var response = await api.SendAsync("DPoP", api.Token, Orders);
            Assert.Equal(429, (int)response.StatusCode);
            Assert.Equal("5", response.Head("retry-after"));
            Assert.Equal("", response.Head("www-authenticate"));
        }

        private sealed class Down : IZitadelCache
        {
            public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
            public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
            public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
                throw new InvalidOperationException("down");

            public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
                throw new InvalidOperationException("down");
        }

        [Fact]
        public async Task Answers503WhenTheCheckCannotBeDone()
        {
            var api = await DpopApi.CreateAsync(cache: new Down());
            var response = await api.SendAsync("DPoP", api.Token, Orders);
            Assert.Equal(503, (int)response.StatusCode);
            Assert.Equal("", response.Head("www-authenticate"));
        }
    }

    public class ADPoPNonceReachesTheClient
    {
        [Fact]
        public async Task AsksForANonceTakesItAndSendsTheNextOne()
        {
            var api = await DpopApi.CreateAsync(nonce: new ZitadelSealer([ZitadelSecret.From(ZitadelFakeUser.TestSecret)]));
            var first = await api.SendAsync("DPoP", api.Token, Orders);
            Assert.Equal(401, (int)first.StatusCode);
            Assert.Contains("error=\"use_dpop_nonce\"", first.Head("www-authenticate"));
            var asked = first.Head("dpop-nonce");
            Assert.Equal(200, (int)(await api.SendAsync("DPoP", api.Token, Orders, asked)).StatusCode);
            api.Issuer.Clock.Advance(TimeSpan.FromSeconds(180));
            var old = await api.SendAsync("DPoP", api.Token, Orders, asked);
            Assert.Equal(200, (int)old.StatusCode);
            Assert.NotEqual("", old.Head("dpop-nonce"));
        }
    }

    public class TheDocumentOfADPoPAPI
    {
        [Theory]
        [InlineData("a bearer API", false, false, false, false)]
        [InlineData("a DPoP API", false, true, true, true)]
        [InlineData("an API with both", true, true, true, false)]
        public async Task Describes(string name, bool allowBearer, bool checks, bool algorithms, bool required)
        {
            var api = await DpopApi.CreateAsync(allowBearer, checks: checks);
            var document = JsonNode.Parse(api.Resource.Document.ToJson())!.AsObject();
            Assert.True(algorithms == document.ContainsKey("dpop_signing_alg_values_supported"), name);
            if (algorithms) Assert.Equal(Algorithms.Split(' '), document["dpop_signing_alg_values_supported"].Texts());
            Assert.Equal(required, document["dpop_bound_access_tokens_required"]?.GetValue<bool>() ?? false);
        }
    }

    public class ABodyStaysReadableAfterACheck
    {
        [Fact]
        public async Task LeavesTheSignedBodyToTheHandlerBehindAPublicAddress()
        {
            var signer = ZitadelFakes.Signer();
            var issuer = new ZitadelFakeIssuer();
            var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
            var resource = auth.Resource(ZitadelResourceUrl.From(Address), audiences: [ZitadelAudience.From(issuer.ClientId)],
                proofs: [new ZitadelHttpSignatureChecker([signer.PublicKey()], issuer.Clock)]);
            var signed = Request(Orders, HttpMethod.Post);
            signed.Content = new StringContent("order");
            await new ZitadelHttpSignatureSender(signer, clock: issuer.Clock)
                .ProveAsync(signed, ZitadelAccessToken.From(await issuer.TokenAsync()), null);
            // The signature covers the public address, the server sees its own.
            var seen = Request("http://10.0.0.1:8080/orders", HttpMethod.Post);
            seen.Content = new StringContent("order");
            foreach (var header in signed.Headers.NonValidated) seen.Headers.TryAddWithoutValidation(header.Key, header.Value);
            seen.Content.Headers.TryAddWithoutValidation("content-digest", Messages.Header(signed, "content-digest"));
            var response = await HandleAsync(resource.Guard(), seen, _ => seen.Content.ReadAsStringAsync());
            Assert.Equal(200, (int)response.StatusCode);
            Assert.Equal("order", await response.Content.ReadAsStringAsync());
        }
    }

    [Fact]
    public async Task AnApiVerifiesTokensWithoutAClientId()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config() with { ClientId = null, RedirectUrl = null, Secrets = null, Lifetime = null }, issuer.Options());
        var resource = auth.Resource(ZitadelResourceUrl.From(Address), audiences: [ZitadelAudience.From(issuer.ClientId)]);

        var principal = await resource.VerifyAsync(ZitadelAccessToken.From(await issuer.TokenAsync()));

        Assert.Equal("user-1", principal.Id.Value);
    }

    [Fact]
    public async Task AResourceOfAnotherIssuerReadsTheKeysOfThatIssuer()
    {
        var named = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(named.Config() with { Issuer = "https://app.example.net" }, named.Options());
        var resource = auth.Resource(ZitadelResourceUrl.From(Address), issuer: ZitadelIssuer.From(named.Issuer));
        var token = await named.TokenAsync(new JsonObject { ["aud"] = new JsonArray(Address) });

        var principal = await resource.VerifyAsync(ZitadelAccessToken.From(token));

        Assert.Equal("user-1", principal.Id.Value);
        await Assert.ThrowsAsync<ZitadelAuthException>(() => resource.VerifyAsync(ZitadelAccessToken.From("opaque-token")));
        Assert.All(named.Requests, request => Assert.Equal(new Uri(named.Issuer).Host, request.Url.Host));
    }
}
