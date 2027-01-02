using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class GrantTest
{
    private static JsonObject RefreshData => JsonNode.Parse("""
    {
      "cases": [
        {
          "name": "renewed",
          "status": 200,
          "body": {
            "access_token": "new",
            "token_type": "Bearer",
            "expires_in": 3600,
            "refresh_token": "r2"
          },
          "error": null
        },
        {
          "name": "invalid grant",
          "status": 400,
          "body": {
            "error": "invalid_grant"
          },
          "error": "renewal_refused"
        },
        {
          "name": "invalid request",
          "status": 400,
          "body": {
            "error": "invalid_request"
          },
          "error": "renewal_refused"
        },
        {
          "name": "invalid client",
          "status": 401,
          "body": {
            "error": "invalid_client"
          },
          "error": "server_refused"
        },
        {
          "name": "server error",
          "status": 500,
          "body": {},
          "error": "server_unavailable"
        },
        {
          "name": "too many requests",
          "status": 429,
          "body": {},
          "error": "server_unavailable"
        }
      ]
    }
    """)!.AsObject();

    private sealed record Setup(ZitadelFakeIssuer Issuer, ZitadelTokenClient Client, ZitadelTokenRenewer Renewer,
        ZitadelTokenSet Set, ZitadelSealer Sealer);

    private static async Task<Setup> SetupAsync(IZitadelCache? cache = null)
    {
        var issuer = new ZitadelFakeIssuer();
        var services = new ZitadelServices(issuer, issuer.Clock, cache: cache);
        var metadata = new ZitadelServerMetadata(issuer.Issuer, $"{issuer.Issuer}/token")
        {
            IntrospectionEndpoint = $"{issuer.Issuer}/introspect",
            RevocationEndpoint = $"{issuer.Issuer}/revoke",
        };
        var client = new ZitadelTokenClient(_ => Task.FromResult(metadata), new ZitadelPublicCredential(ZitadelClientId.From("c")), services);
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var set = await client.RequestAsync(new ZitadelServiceGrant());
        issuer.Requests.Clear();
        return new(issuer, client, new(client, sealer, services), set, sealer);
    }

    private static async Task<string> TextAsync(IZitadelGrant grant) => Query.Format(await grant.ParametersAsync());

    private static void Answer(ZitadelFakeIssuer issuer, string json, int status = 200) =>
        issuer.Answers["/token"] = () => Stub.Json(json, status);

    public class Send
    {
        [Fact]
        public async Task ReturnsATokenSetWithItsExpiry()
        {
            var s = await SetupAsync();
            Assert.Equal(s.Issuer.Clock.Now().AddSeconds(300), s.Set.ExpiresAt);
            Assert.Equal("refresh-1", s.Set.RefreshToken!.Reveal());
        }

        [Fact]
        public async Task RoundTripTheSealedForm()
        {
            var s = await SetupAsync();
            var wire = s.Set.ToWire();
            using var document = System.Text.Json.JsonDocument.Parse(wire.ToJsonString());
            Assert.True(JsonNode.DeepEquals(wire, ZitadelTokenSet.FromWire(document.RootElement).ToWire()));
        }

        [Fact]
        public async Task SendsTheClientIdTheGrantAndTheScopes()
        {
            var s = await SetupAsync();
            Answer(s.Issuer, """{"access_token":"at","token_type":"bearer","expires_in":60,"scope":"a b"}""");
            var sent = await s.Client.RequestAsync(new ZitadelServiceGrant([ZitadelScope.From("a"), ZitadelScope.From("b")]));
            var form = s.Issuer.Requests[^1];
            Assert.Equal(("c", "client_credentials", "a b"), (form.Form("client_id"), form.Form("grant_type"), form.Form("scope")));
            Assert.Equal("at", sent.AccessToken.Reveal());
            Assert.Equal(2, sent.Scopes.Count);
        }
    }

    public class SendRefusals
    {
        [Theory]
        [InlineData(400, """{"error":"invalid_client","error_description":"secret"}""", "server_refused")]
        [InlineData(500, "{}", "server_unavailable")]
        [InlineData(200, "{}", "token_invalid")]
        public async Task MapsTheAnswer(int status, string body, string code)
        {
            var s = await SetupAsync();
            Answer(s.Issuer, body, status);
            await CodeAsync(code, () => s.Client.RequestAsync(new ZitadelServiceGrant()));
        }

        [Theory]
        [InlineData("""{"access_token":"at","token_type":"DPoP"}""")]
        [InlineData("""{"token_type":"Bearer"}""")]
        public async Task RefusesTheTokens(string body)
        {
            var s = await SetupAsync();
            Answer(s.Issuer, body);
            await CodeAsync("token_invalid", () => s.Client.RequestAsync(new ZitadelServiceGrant()));
        }

        [Fact]
        public async Task KeepsTheConsentLinkAndCauseOfAConsentRequiredAnswer()
        {
            var s = await SetupAsync();
            Answer(s.Issuer, """{"error":"consent_required","consent_url":"https://login.example/consent","cause":"scope"}""", 400);
            var error = await CodeAsync("server_refused", () => s.Client.RequestAsync(new ZitadelServiceGrant()));
            Assert.Equal(new Uri("https://login.example/consent"), error.ConsentUrl);
            Assert.Equal("scope", error.ConsentCause);
        }

        [Fact]
        public async Task RefusesAnAnswerOfMoreThan1MiB()
        {
            var s = await SetupAsync();
            Answer(s.Issuer, $$"""{"access_token":"{{new string('a', 1 << 20)}}","token_type":"Bearer"}""");
            await CodeAsync("server_unavailable", () => s.Client.RequestAsync(new ZitadelServiceGrant()));
        }
    }

    public class Revoke
    {
        [Fact]
        public async Task IntrospectsAndRevokesWithTheRightHint()
        {
            var s = await SetupAsync();
            Assert.Equal(System.Text.Json.JsonValueKind.True, (await s.Client.IntrospectAsync(s.Set.AccessToken)).Get("active")!.Value.ValueKind);
            await s.Client.RevokeAsync(s.Set.RefreshToken!);
            Assert.Equal("refresh_token", s.Issuer.Requests[^1].Form("token_type_hint"));
        }

        [Fact]
        public async Task RevokesThroughTheClient()
        {
            var s = await SetupAsync();
            await new ZitadelRevocation(s.Client).RevokeAsync(s.Set.AccessToken);
            Assert.Equal("access_token", s.Issuer.Requests[^1].Form("token_type_hint"));
        }
    }

    public class RenewOnceForParallelCallers
    {
        [Fact]
        public async Task RenewsOnceForParallelCallsAndKeepsTheResultForLateOnes()
        {
            var s = await SetupAsync();
            var both = await Task.WhenAll(s.Renewer.RenewAsync(s.Set), s.Renewer.RenewAsync(s.Set));
            var late = await s.Renewer.RenewAsync(s.Set);
            Assert.Single(s.Issuer.Requests);
            Assert.Equal(both[0].AccessToken.Reveal(), both[1].AccessToken.Reveal());
            Assert.Equal(both[0].AccessToken.Reveal(), late.AccessToken.Reveal());
        }

        [Fact]
        public async Task RenewsOnceForTwentyParallelCallers()
        {
            var s = await SetupAsync();
            var all = await Task.WhenAll(Enumerable.Range(0, 20).Select(_ => Task.Run(() => s.Renewer.RenewAsync(s.Set))));
            Assert.Single(s.Issuer.Requests);
            Assert.Single(all.Select(one => one.AccessToken.Reveal()).Distinct());
        }

        [Fact]
        public async Task KeepsTheNewTokensWhenTheCacheFails()
        {
            var s = await SetupAsync(new RecordingCache { Full = true });
            Assert.NotNull((await s.Renewer.RenewAsync(s.Set)).IdToken);
        }

        [Fact]
        public async Task KeepsTheScopesWhenTheAnswerNamesNone()
        {
            var s = await SetupAsync();
            ZitadelScope[] scopes = [ZitadelScope.From("openid"), ZitadelScope.From("orders")];
            Assert.Equal(scopes, (await s.Renewer.RenewAsync(s.Set with { Scopes = scopes })).Scopes);
        }

        [Fact]
        public async Task HasTheFormAndTheKeyThatAllLibrariesShare()
        {
            var cache = new RecordingCache();
            var s = await SetupAsync(cache);
            var next = await s.Renewer.RenewAsync(s.Set);
            var (key, value) = cache.Puts[0];
            Assert.Matches(@"^zitadel:renewal:[\w-]{43}\z", key);
            var want = new JsonObject
            {
                ["RefreshToken"] = next.RefreshToken!.Reveal(),
                ["Sets"] = new JsonObject
                {
                    [""] = new JsonObject
                    {
                        ["AccessToken"] = next.AccessToken.Reveal(),
                        ["ExpiresAt"] = next.ExpiresAt!.Value.UtcDateTime.ToString("yyyy-MM-dd'T'HH:mm:ss.fff'Z'", System.Globalization.CultureInfo.InvariantCulture),
                        ["IDToken"] = next.IdToken?.Reveal() ?? "",
                        ["Scopes"] = next.Scopes.Count > 0 ? new JsonArray([.. next.Scopes.Select(x => (JsonNode)x.Value)]) : null,
                    },
                },
            };
            var stored = s.Sealer.Open("renewal", value)!;
            Assert.True(JsonNode.DeepEquals(want, JsonNode.Parse(stored)), stored);
        }
    }

    public class RenewRefused
    {
        [Theory]
        [InlineData("invalid_grant")]
        [InlineData("invalid_request")]
        public async Task TreatsAsARefusedRenewal(string error)
        {
            var s = await SetupAsync();
            Answer(s.Issuer, $$"""{"error":"{{error}}"}""", 400);
            await CodeAsync("renewal_refused", () => s.Renewer.RenewAsync(s.Set));
        }

        [Fact]
        public async Task RefusesASetWithoutARefreshToken()
        {
            var s = await SetupAsync();
            await CodeAsync("renewal_refused", () => s.Renewer.RenewAsync(s.Set with { RefreshToken = null }));
        }

        [Fact]
        public async Task IsUnavailableNotRefusedWhenTheServerIsDown()
        {
            var s = await SetupAsync();
            Answer(s.Issuer, "", 503);
            await CodeAsync("server_unavailable", () => s.Renewer.RenewAsync(s.Set));
        }
    }

    public class Parameters
    {
        [Fact]
        public async Task WriteTheirParameters()
        {
            Assert.Equal("grant_type=authorization_code&code=c&code_verifier=v&redirect_uri=r", await TextAsync(new ZitadelCodeGrant("c", "v", "r")));
            Assert.Equal("grant_type=client_credentials&resource=https%3A%2F%2Fa",
                await TextAsync(new ZitadelServiceGrant(resources: [ZitadelResourceUrl.From("https://a")])));
            Assert.Contains("jwt-bearer&assertion=ey", await TextAsync(new ZitadelAssertionGrant(ZitadelFakes.Signer(), "s", "a")));
        }

        [Fact]
        public async Task AsksForTheGivenScopes()
        {
            var s = await SetupAsync();
            Assert.Contains("refresh_token=refresh-1&scope=a", await TextAsync(new ZitadelRefreshGrant(s.Set.RefreshToken!, [ZitadelScope.From("a")])));
        }

        [Fact]
        public async Task NeedsALoginWithoutARefreshToken() =>
            await CodeAsync("login_required", async () => await new ZitadelRefreshGrant(null!).ParametersAsync());

        [Fact]
        public async Task NeedsASignerAndASubjectForAnAssertion() =>
            await CodeAsync("config_invalid", async () => await new ZitadelAssertionGrant(null!, null!, null!).ParametersAsync());

        [Fact]
        public async Task SignsTheSubjectAndTheAudienceIntoTheAssertion()
        {
            var form = await new ZitadelAssertionGrant(ZitadelFakes.Signer(), "u", "https://id").ParametersAsync();
            var claims = ZitadelJwt.Peek(form.Single(p => p.Key == "assertion").Value);
            Assert.Equal(("u", "https://id"), (claims.String("sub"), claims.String("aud")));
        }
    }

    public class RenewTwoAPIsWithOneUseRefreshTokens
    {
        private static ZitadelResourceUrl A => ZitadelResourceUrl.From("https://a.example");
        private static ZitadelResourceUrl B => ZitadelResourceUrl.From("https://b.example");

        [Fact]
        public async Task UsesTheSuccessorOfASpentTokenForAnotherResource()
        {
            var s = await SetupAsync();
            await s.Renewer.RenewAsync(s.Set, A);
            await s.Renewer.RenewAsync(s.Set, B);
            Assert.Equal(["refresh-1", "refresh-2"], s.Issuer.Requests.Select(one => one.Form("refresh_token")!));
            // The session of the first call holds refresh-2, which the second call spent.
            await s.Renewer.RenewAsync(s.Set with { RefreshToken = ZitadelRefreshToken.From("refresh-2") }, A);
            Assert.Equal(2, s.Issuer.Requests.Count);
        }

        [Fact]
        public async Task RenewsEachOfTwoApisOnceForTwentyCallers()
        {
            var s = await SetupAsync();
            var valid = "refresh-1";
            var calls = 0;
            s.Issuer.Answers["/token"] = () =>
            {
                var form = s.Issuer.Requests[^1];
                if (form.Form("refresh_token") != valid) return Stub.Json("""{"error":"invalid_grant"}""", 400);
                valid = $"next-{++calls}";
                return Stub.Json(new JsonObject
                {
                    ["access_token"] = form.Form("resource"),
                    ["token_type"] = "Bearer",
                    ["refresh_token"] = valid,
                }.ToJsonString());
            };
            await Task.WhenAll(Enumerable.Range(0, 20).Select(at => Task.Run(async () =>
            {
                var resource = at % 2 == 1 ? B : A;
                Assert.Equal(resource.Value, (await s.Renewer.RenewAsync(s.Set, resource)).AccessToken.Reveal());
            })));
            Assert.Equal(2, calls);
        }
    }

    public class RefreshVectors
    {
        public static TheoryData<int, string> Cases => Support.Rows(RefreshData["cases"]!.AsArray());

        [Theory, MemberData(nameof(Cases))]
        public async Task RunsTheCase(int index, string name)
        {
            var one = RefreshData["cases"]!.AsArray()[index]!;
            var s = await SetupAsync();
            Answer(s.Issuer, one["body"]!.ToJsonString(), one["status"]!.GetValue<int>());
            string? code = null;
            try { await s.Renewer.RenewAsync(s.Set); }
            catch (ZitadelAuthException error) { code = error.Code; }
            Assert.True(one["error"]?.GetValue<string>() == code, $"{name}: {code}");
        }
    }

    public class ADPoPTokenRequest
    {
        [Fact]
        public async Task SendsAProofTakesTheNonceAndKeepsItAlsoWithAnotherCredential()
        {
            var (client, calls) = DpopClient(request => ClaimsOf(request.Proof).String("nonce") == "n-1"
                    ? Stub.Json("""{"access_token":"at","token_type":"dpop"}""")
                    : Nonced("""{"error":"use_dpop_nonce"}""", "n-1"));
            await client.RequestAsync(OfAService);
            Assert.Equal(2, calls.Count);
            var claims = ClaimsOf(calls[1].Proof);
            Assert.Equal(("POST", "https://id.example/token"), (claims.String("htm"), claims.String("htu")));
            Assert.Null(claims.Get("ath"));
            await client.RequestAsync(OfAService);
            await client.WithCredential(new ZitadelPublicCredential(ZitadelClientId.From("app"))).RequestAsync(OfAService);
            Assert.Equal(4, calls.Count);
        }
    }

    public class ADPoPIntrospectionAndRevocation
    {
        private static Task CallAsync(ZitadelTokenClient client, string path) => path == "introspect"
            ? client.IntrospectAsync(ZitadelAccessToken.From("at"))
            : client.RevokeAsync(ZitadelAccessToken.From("at"));

        private static HttpResponseMessage Active() => Stub.Json("""{"active":true}""");

        private static (ZitadelTokenClient, List<(string Url, string? Proof, string? Assertion)>) SignedClient(
            Func<(string Url, string? Proof, string? Assertion), HttpResponseMessage> answer, string[]? algorithms = null)
        {
            var (client, calls) = DpopClient(answer, algorithms);
            return (client.WithCredential(new ZitadelSignedCredential(ZitadelFakes.Signer())), calls);
        }

        [Theory]
        [InlineData("introspect")]
        [InlineData("revoke")]
        public async Task SendsAProofOnThePath(string path)
        {
            var (client, calls) = SignedClient(_ => Active());
            await CallAsync(client, path);
            var claims = ClaimsOf(Assert.Single(calls).Proof);
            Assert.Equal(("POST", $"https://id.example/{path}"), (claims.String("htm"), claims.String("htu")));
            Assert.Null(claims.Get("ath"));
            Assert.Null(claims.Get("nonce"));
        }

        [Theory]
        [InlineData("introspect")]
        [InlineData("revoke")]
        public async Task TriesOnceMoreWithTheNonceAndAFreshClientAssertion(string path)
        {
            var (client, calls) = SignedClient(request => ClaimsOf(request.Proof).String("nonce") == "n-1"
                ? Active()
                : Nonced("""{"error":"use_dpop_nonce"}""", "n-1"));
            await CallAsync(client, path);
            Assert.Equal(2, calls.Count);
            Assert.Equal("n-1", ClaimsOf(calls[1].Proof).String("nonce"));
            Assert.NotEqual(calls[0].Assertion, calls[1].Assertion);
            await CallAsync(client, path);
            Assert.Equal(3, calls.Count);
        }

        [Theory]
        [InlineData("introspect")]
        [InlineData("revoke")]
        public async Task TriesOnlyOnceMore(string path)
        {
            var (client, calls) = SignedClient(_ => Nonced("""{"error":"use_dpop_nonce"}""", Guid.NewGuid().ToString()));
            var error = await CodeAsync("server_refused", () => CallAsync(client, path));
            Assert.Equal("use_dpop_nonce", error.ServerError);
            Assert.Equal(2, calls.Count);
        }

        [Theory]
        [InlineData("introspect")]
        [InlineData("revoke")]
        public async Task AsksOnThePathAServerThatListsNoAlgorithm(string path)
        {
            var (client, calls) = SignedClient(_ => Active(), []);
            await CallAsync(client, path);
            Assert.NotNull(Assert.Single(calls).Proof);
        }

        [Theory]
        [InlineData("introspect")]
        [InlineData("revoke")]
        public async Task SendsNoProofOnThePathWithoutDPoP(string path)
        {
            var s = await SetupAsync();
            await CallAsync(s.Client, path);
            Assert.DoesNotContain(Assert.Single(s.Issuer.Requests).Headers.Keys,
                name => name.Equals("dpop", StringComparison.OrdinalIgnoreCase));
        }
    }

    public class ADPoPClientNeverTakesABearerToken
    {
        private static HttpResponseMessage Bearer() => Stub.Json("""{"access_token":"at","token_type":"Bearer"}""");

        [Fact]
        public async Task RefusesABearerAnswer()
        {
            var (client, _) = DpopClient(_ => Bearer());
            var error = await CodeAsync("proof_invalid", () => client.RequestAsync(OfAService));
            Assert.Equal("RFC 9449", error.Standard);
        }

        [Theory]
        [InlineData(null)]
        [InlineData("EdDSA")]
        public async Task AsksNoServerThatLists(string? algorithm)
        {
            var (client, calls) = DpopClient(_ => Bearer(), algorithm is null ? [] : [algorithm]);
            await CodeAsync("server_refused", () => client.RequestAsync(OfAService));
            Assert.Empty(calls);
        }

        [Fact]
        public async Task TriesAServerThatKeepsAskingForANonceOnlyOnceMore()
        {
            var (client, calls) = DpopClient(_ => Nonced("""{"error":"use_dpop_nonce"}""", "n"));
            var error = await CodeAsync("server_refused", () => client.RequestAsync(OfAService));
            Assert.Equal("use_dpop_nonce", error.ServerError);
            Assert.Equal(2, calls.Count);
        }
    }

    private static readonly IZitadelGrant OfAService = new ZitadelServiceGrant();

    private static ZitadelClaims ClaimsOf(string? proof) => ZitadelJwt.Peek(proof!);

    private static HttpResponseMessage Nonced(string body, string nonce)
    {
        var response = Stub.Json(body, 400);
        response.Headers.Add("dpop-nonce", nonce);
        return response;
    }

    private static (ZitadelTokenClient, List<(string Url, string? Proof, string? Assertion)>) DpopClient(
        Func<(string Url, string? Proof, string? Assertion), HttpResponseMessage> answer, string[]? algorithms = null)
    {
        var calls = new List<(string Url, string? Proof, string? Assertion)>();
        var http = new Stub(async request =>
        {
            var body = await request.Content!.ReadAsStringAsync();
            var call = (request.RequestUri!.AbsoluteUri,
                request.Headers.TryGetValues("dpop", out var proof) ? proof.Single() : null,
                body.Split('&').FirstOrDefault(p => p.StartsWith("client_assertion=", StringComparison.Ordinal)));
            calls.Add(call);
            return answer(call);
        });
        var metadata = new ZitadelServerMetadata("https://id.example", "https://id.example/token")
        {
            IntrospectionEndpoint = "https://id.example/introspect",
            RevocationEndpoint = "https://id.example/revoke",
            DpopSigningAlgValuesSupported = algorithms ?? ["ES256"],
        };
        var client = new ZitadelTokenClient(_ => Task.FromResult(metadata), new ZitadelPublicCredential(ZitadelClientId.From("app")),
            new ZitadelServices(http), ZitadelClientId.From("app")).WithDpop(new ZitadelDPoPSender(ZitadelFakes.Signer()));
        return (client, calls);
    }
}
