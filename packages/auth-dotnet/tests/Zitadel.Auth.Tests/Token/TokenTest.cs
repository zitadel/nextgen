using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class TokenTest
{
    private static JsonObject ResourcesData => JsonNode.Parse("""
    {
      "audience": [
        {
          "accepted": true,
          "aud": [
            "287456"
          ],
          "dialect": "v4",
          "name": "v4 with a project",
          "project": "287456",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "https://payroll.example.com"
          ],
          "dialect": "v4",
          "name": "v4 with a project, only the resource",
          "project": "287456",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": true,
          "aud": [
            "https://payroll.example.com"
          ],
          "dialect": "v4",
          "name": "v4 without a project",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "287456"
          ],
          "dialect": "v4",
          "name": "v4 without a project, another audience",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "287456"
          ],
          "dialect": "v5",
          "name": "v5 ignores the project",
          "project": "287456",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "https://payroll.example.com/"
          ],
          "dialect": "v5",
          "name": "a slash is another address",
          "resource": "https://payroll.example.com"
        }
      ],
      "payloads": [
        {
          "json": {
            "id": "s1",
            "user_id": "ada",
            "tokens": {
              "access_token": "access-1",
              "expires_at": 1700003600,
              "refresh_token": "refresh-1"
            },
            "resources": {
              "https://api.example.com": {
                "access_token": "access-2",
                "expires_at": 1700003600
              },
              "https://calendar.example.com": {},
              "https://payroll.example.com": {
                "project": "287456"
              }
            },
            "created_at": 1700000000,
            "last_used": 1700000000
          },
          "name": "session",
          "now": 1700000000,
          "purpose": "session",
          "sealed": "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ"
        },
        {
          "json": [
            {
              "state": "state-1",
              "nonce": "nonce-1",
              "verifier": "verifier-1",
              "return_to": "/home",
              "created_at": 1700000000,
              "resources": [
                "https://calendar.example.com",
                "https://payroll.example.com"
              ],
              "projects": {
                "https://payroll.example.com": "287456"
              }
            }
          ],
          "name": "login attempts",
          "now": 1700000000,
          "purpose": "attempt",
          "sealed": "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o"
        }
      ],
      "secret": "0123456789abcdef0123456789abcdef"
    }
    """)!.AsObject();

    private static readonly ZitadelResourceUrl Api = ZitadelResourceUrl.From("https://api.example");

    private static (ZitadelFakeIssuer Issuer, ZitadelAuth Auth) Setup(IZitadelDialect? dialect = null)
    {
        var issuer = new ZitadelFakeIssuer();
        return (issuer, new ZitadelAuth(issuer.Config(), issuer.Options() with { Dialect = dialect }));
    }

    private static int TokenCalls(ZitadelFakeIssuer issuer) => issuer.Requests.Count(one => one.Url.AbsolutePath == "/token");

    private static ZitadelUserSession LoggedIn(ZitadelFakeIssuer issuer, params (ZitadelResourceUrl Resource, string? Project)[] resources)
    {
        var fake = ZitadelFakes.User(issuer.Clock);
        return fake with
        {
            Tokens = fake.Tokens with { RefreshToken = ZitadelRefreshToken.From("old") },
            RequestedResources = resources.ToDictionary(r => r.Resource, r => r.Project is null ? (ZitadelProjectId?)null : ZitadelProjectId.From(r.Project)),
        };
    }

    private static void Answer(ZitadelFakeIssuer issuer, string access) => issuer.Answers["/token"] = () =>
        Stub.Json(new JsonObject { ["access_token"] = access, ["token_type"] = "Bearer", ["expires_in"] = 60 }.ToJsonString());

    private static void Refuse(ZitadelFakeIssuer issuer, string error) =>
        issuer.Answers["/token"] = () => Stub.Json($$"""{"error":"{{error}}"}""", 400);

    public class AResourceWithoutAGrantOnNextgenNeedsALogin
    {
        [Fact]
        public async Task AsksForALoginForAResourceWithoutItsOwnGrant()
        {
            var (issuer, auth) = Setup(new ZitadelV5Dialect());
            Refuse(issuer, "invalid_target");
            var error = await CodeAsync("login_required", () => auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, null)), Api));
            Assert.Equal("https://app.example.com/auth/login?resource=https%3A%2F%2Fapi.example", error.LoginUrl!.AbsoluteUri);
        }

        [Fact]
        public async Task KeepsTheRefusalOfTheTargetOnZitadelV4()
        {
            var (issuer, auth) = Setup();
            Refuse(issuer, "invalid_target");
            await CodeAsync("server_refused", () => auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, null)), Api));
        }

        [Fact]
        public async Task KeepsARefusalOfTheScope()
        {
            var (issuer, auth) = Setup(new ZitadelV5Dialect());
            Refuse(issuer, "invalid_scope");
            await CodeAsync("server_refused", () => auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, null)), Api));
        }
    }

    public class AccessTokenForAnotherAPI
    {
        [Fact]
        public async Task AddsATokenForAnotherApiAndKeepsTheRotatedRefreshToken()
        {
            var (issuer, auth) = Setup();
            var next = await auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, null)), Api);
            Assert.NotEmpty(next.AccessTokenFor(Api).Reveal());
            Assert.Equal("refresh-1", next.Tokens.RefreshToken!.Reveal());
            Assert.Equal("https://api.example", issuer.Requests.First(r => r.Url.AbsolutePath == "/token").Form("resource"));
            Assert.Same(next, await auth.Tokens.AccessTokenForAsync(next, Api));
        }

        [Fact]
        public async Task NeedsARefreshToken()
        {
            var (_, auth) = Setup();
            var session = ZitadelFakes.User() with
            {
                RequestedResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?> { [Api] = null },
            };
            await CodeAsync("login_required", () => auth.Tokens.AccessTokenForAsync(session, Api));
        }

        [Fact]
        public async Task GivesTheTokenOfASession()
        {
            var (_, auth) = Setup();
            Assert.Equal("fake-access-token", (await auth.Tokens.Session(ZitadelFakes.User()).TokenAsync()).Reveal());
        }
    }

    public class AccessTokenForChecksTheAudienceOfANewToken
    {
        // ZITADEL v4 ignores the resource, so the audience names the project.
        [Theory]
        [InlineData("287", "999")]
        [InlineData("287", "https://api.example")]
        public async Task RefusesANewV4Token(string project, string audience)
        {
            var (issuer, auth) = Setup();
            Answer(issuer, await issuer.TokenAsync(new() { ["aud"] = audience }));
            await Assert.ThrowsAsync<ZitadelResourceTokenException>(() => auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, project)), Api));
        }

        [Fact]
        public async Task AcceptsANewV4TokenWithTheProject()
        {
            var (issuer, auth) = Setup();
            var access = await issuer.TokenAsync(new() { ["aud"] = new JsonArray("287") });
            Answer(issuer, access);
            var next = await auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, "287")), Api);
            Assert.Equal(access, next.AccessTokenFor(Api).Reveal());
        }

        [Fact]
        public async Task RefusesANewTokenWithoutTheResourceOnOtherServers()
        {
            var (issuer, auth) = Setup(new ZitadelV5Dialect());
            Answer(issuer, await issuer.TokenAsync(new() { ["aud"] = "https://other.example" }));
            var error = await Assert.ThrowsAsync<ZitadelResourceTokenException>(() => auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, null)), Api));
            Assert.Equal("token_invalid", error.Code);
        }
    }

    public class AccessTokenForRefusesAResourceThatTheLoginDidNotAskFor
    {
        [Fact]
        public async Task RefusesAResourceThatTheLoginDidNotAskFor()
        {
            var (issuer, auth) = Setup();
            var error = await CodeAsync("config_invalid", () => auth.Tokens.AccessTokenForAsync(LoggedIn(issuer), Api));
            Assert.Equal("resource", error.Field);
            Assert.Equal(0, TokenCalls(issuer));
        }
    }

    public class AssertionAndRevoke
    {
        [Fact]
        public async Task AssertsAndRevokes()
        {
            var (issuer, auth) = Setup();
            await auth.Tokens.Assertion("robot", ZitadelFakes.Signer()).TokenAsync();
            Assert.Contains("jwt-bearer", issuer.Requests.First(r => r.Url.AbsolutePath == "/token").Form("grant_type"));
            Code("config_invalid", () => auth.Tokens.Assertion("", null!));
            await auth.Tokens.RevokeAsync(ZitadelRefreshToken.From("r"));
            Assert.Equal(["r"], issuer.Revoked);
        }
    }

    public class AnAssertionTokenBelongsToItsSigner
    {
        [Fact]
        public async Task AsksAgainForAnotherKeyUnderTheSameNames()
        {
            var (issuer, auth) = Setup();
            await auth.Tokens.Assertion("robot", ZitadelFakes.Signer()).TokenAsync();
            await auth.Tokens.Assertion("robot", ZitadelFakes.Signer()).TokenAsync();
            Assert.Equal(2, TokenCalls(issuer));
        }
    }

    public class OnlyZitadelV4NamesTheProjectAndReplacesTheAccessToken
    {
        [Fact]
        public async Task DoesNotNameAProjectOnOtherServers()
        {
            var (issuer, auth) = Setup(new ZitadelV5Dialect());
            var access = await issuer.TokenAsync(new() { ["aud"] = new JsonArray("https://api.example") });
            Answer(issuer, access);
            var next = await auth.Tokens.AccessTokenForAsync(LoggedIn(issuer, (Api, "287")), Api);
            Assert.Equal(access, next.AccessTokenFor(Api).Reveal());
            Assert.Equal("fake-access-token", next.AccessToken().Reveal());
        }
    }

    public class ResourceVectorAudiences
    {
        public static TheoryData<int, string> Audiences => Support.Rows(ResourcesData["audience"]!.AsArray());

        [Theory, MemberData(nameof(Audiences))]
        public async Task RunsTheCase(int index, string name)
        {
            var one = ResourcesData["audience"]!.AsArray()[index]!;
            var v4 = one["dialect"].Text() == "v4";
            var issuer = new ZitadelFakeIssuer();
            var auth = new ZitadelAuth(issuer.Config(), v4 ? issuer.Options() : issuer.Options() with { Dialect = new ZitadelV5Dialect() });
            var access = await issuer.TokenAsync(new() { ["aud"] = one["aud"]!.DeepClone() });
            issuer.Answers["/token"] = () => Stub.Json(new JsonObject
            {
                ["access_token"] = access,
                ["token_type"] = "Bearer",
                ["refresh_token"] = "rotated",
                ["expires_in"] = 60,
            }.ToJsonString());
            var resource = ZitadelResourceUrl.From(one["resource"].Text());
            var fake = ZitadelFakes.User(issuer.Clock);
            var session = fake with
            {
                Tokens = fake.Tokens with { RefreshToken = ZitadelRefreshToken.From("old") },
                RequestedResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?>
                {
                    [resource] = one["project"] is { } project ? ZitadelProjectId.From(project.Text()) : null,
                },
            };
            var accepted = true;
            ZitadelUserSession next;
            try { next = await auth.Tokens.AccessTokenForAsync(session, resource); }
            catch (ZitadelResourceTokenException error) { (accepted, next) = (false, error.Session); }
            Assert.True(one["accepted"]!.GetValue<bool>() == accepted, name);
            // The refused token is not kept, the rotated refresh token is.
            Assert.Equal(accepted, next.ResourceTokens.ContainsKey(resource));
            Assert.Equal("rotated", next.Tokens.RefreshToken!.Reveal());
            Assert.Equal(v4 ? access : "fake-access-token", next.AccessToken().Reveal());
        }
    }

    public class ServiceTokensAreCachedUntilTheyExpire
    {
        [Fact]
        public async Task FetchesOnceAndAgainShortlyBeforeExpiry()
        {
            var (issuer, auth) = Setup();
            var source = auth.Tokens.Service([ZitadelScope.From("a")]);
            await Task.WhenAll(source.TokenAsync().AsTask(), source.TokenAsync().AsTask());
            await source.TokenAsync();
            Assert.Equal(1, TokenCalls(issuer));
            issuer.Clock.Advance(TimeSpan.FromSeconds(271));
            await source.TokenAsync();
            Assert.Equal(2, TokenCalls(issuer));
        }

        [Fact]
        public void KeepsOneSourceForEachSetOfScopes()
        {
            var (_, auth) = Setup();
            Assert.Same(auth.Tokens.Service(), auth.Tokens.Service());
        }

        [Fact]
        public void KeepsAtMostOneHundredSourcesAndDropsTheOldest()
        {
            var (_, auth) = Setup();
            var first = auth.Tokens.Service([ZitadelScope.From("s0")]);
            for (var index = 1; index < 100; index++) auth.Tokens.Service([ZitadelScope.From($"s{index}")]);
            Assert.Same(first, auth.Tokens.Service([ZitadelScope.From("s0")]));
            auth.Tokens.Service([ZitadelScope.From("s100")]);
            Assert.NotSame(first, auth.Tokens.Service([ZitadelScope.From("s0")]));
        }

        [Fact]
        public async Task HasTheFormAndTheKeyThatAllLibrariesShare()
        {
            var issuer = new ZitadelFakeIssuer();
            var cache = new RecordingCache();
            var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Cache = cache });
            var token = await auth.Tokens.Service().TokenAsync();
            var (key, value) = cache.Puts.First(p => p.Key.StartsWith("zitadel:token:", StringComparison.Ordinal));
            Assert.Matches(@"^zitadel:token:[\w-]{43}\z", key);
            var stored = JsonNode.Parse(new ZitadelSealer(auth.Config.Secrets!).Open("service-token", value)!)!.AsObject();
            Assert.Equal(["Token", "Expires"], stored.Select(m => m.Key));
            Assert.Equal(token.Reveal(), stored["Token"]!.Text());
        }

        [Fact]
        public async Task AsksForTheAudienceOfEachProject()
        {
            var (issuer, auth) = Setup();
            await auth.Tokens.Service(projects: [ZitadelProjectId.From("287")]).TokenAsync();
            Assert.Contains("project:id:287:aud", issuer.Requests.First(r => r.Url.AbsolutePath == "/token").Form("scope"));
        }
    }

    public class BoundTokensAreNotSharedBetweenKeys
    {
        [Fact]
        public async Task CachesOneTokenPerKey()
        {
            var issuer = new ZitadelFakeIssuer();
            var cache = new ZitadelMemoryCache(clock: issuer.Clock);
            var count = 0;
            issuer.Answers["/token"] = () => Stub.Json(new JsonObject
            {
                ["access_token"] = $"at-{++count}",
                ["expires_in"] = 3600,
                ["token_type"] = count == 1 ? "Bearer" : "DPoP",
            }.ToJsonString());
            var metadata = new ZitadelServerMetadata(issuer.Issuer, $"{issuer.Issuer}/token")
            {
                KeysUrl = $"{issuer.Issuer}/keys",
                DpopSigningAlgValuesSupported = ["ES256"],
            };
            async Task<string> Token(IZitadelSigner? dpop = null)
            {
                var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Cache = cache, ServerMetadata = metadata, Dpop = dpop });
                return (await auth.Tokens.Service().TokenAsync()).Reveal();
            }
            var (first, second) = (ZitadelFakes.Signer(), ZitadelFakes.Signer());
            string[] made = [await Token(), await Token(first), await Token(second)];
            Assert.Equal(["at-1", "at-2", "at-3"], made);
            string[] again = [await Token(first), await Token()];
            Assert.Equal(["at-2", "at-1"], again);
        }

        [Fact]
        public async Task TwoIssuersDoNotShareAServiceToken()
        {
            var issuer = new ZitadelFakeIssuer();
            var cache = new ZitadelMemoryCache(clock: issuer.Clock);
            var count = 0;
            issuer.Answers["/token"] = () => Stub.Json(new JsonObject
            {
                ["access_token"] = $"at-{++count}",
                ["expires_in"] = 3600,
                ["token_type"] = "Bearer",
            }.ToJsonString());
            var other = "https://other.example.com";
            var first = new ZitadelAuth(issuer.Config(), issuer.Options() with
            {
                Cache = cache,
                ServerMetadata = new ZitadelServerMetadata(issuer.Issuer, $"{issuer.Issuer}/token") { KeysUrl = $"{issuer.Issuer}/keys" },
            });
            var second = new ZitadelAuth(issuer.Config() with { Issuer = other }, issuer.Options() with
            {
                Cache = cache,
                ServerMetadata = new ZitadelServerMetadata(other, $"{other}/token") { KeysUrl = $"{other}/keys" },
            });
            Assert.Equal("at-1", (await first.Tokens.Service().TokenAsync()).Reveal());
            Assert.Equal("at-2", (await second.Tokens.Service().TokenAsync()).Reveal());
        }
    }

    private sealed class HookedCache(IZitadelCache inner) : IZitadelCache
    {
        public bool Broken { get; set; }
        public Func<string, Task>? BeforePut { get; set; }

        private static bool OfToken(string key) => key.StartsWith("zitadel:token:", StringComparison.Ordinal);

        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) =>
            Broken && OfToken(key) ? throw new IOException("down") : inner.GetAsync(key, cancellationToken);

        public async ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
        {
            if (Broken && OfToken(key)) throw new IOException("down");
            if (BeforePut is { } hook && OfToken(key))
            {
                BeforePut = null;
                await hook(key);
            }
            await inner.PutAsync(key, value, life, cancellationToken);
        }

        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
            inner.AddIfAbsentAsync(key, life, cancellationToken);

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota,
            CancellationToken cancellationToken = default) => inner.AddWithinLimitAsync(key, life, quota, cancellationToken);
    }

    private static (ZitadelFakeIssuer Issuer, HookedCache Cache, Func<ZitadelAuth> Create) Hooked()
    {
        var issuer = new ZitadelFakeIssuer();
        var cache = new HookedCache(new ZitadelMemoryCache(clock: issuer.Clock));
        var count = 0;
        issuer.Answers["/token"] = () => Stub.Json(new JsonObject
        {
            ["access_token"] = $"at-{++count}",
            ["expires_in"] = 3600,
            ["token_type"] = "Bearer",
        }.ToJsonString());
        return (issuer, cache, () => new ZitadelAuth(issuer.Config(), issuer.Options() with { Cache = cache }));
    }

    [Fact]
    public async Task ARevokedTokenLeavesTheSourceAndTheCache()
    {
        var (_, _, create) = Hooked();
        var auth = create();
        var source = auth.Tokens.Service();
        var first = await source.TokenAsync();
        await auth.Tokens.RevokeAsync(ZitadelAccessToken.From("other"));
        Assert.Equal("at-1", (await create().Tokens.Service().TokenAsync()).Reveal());
        await auth.Tokens.RevokeAsync(first);
        Assert.Equal("at-2", (await create().Tokens.Service().TokenAsync()).Reveal());
        Assert.NotEqual("at-1", (await source.TokenAsync()).Reveal());
    }

    [Fact]
    public async Task ATokenIsRevokedAtTheServerThoughTheCacheFails()
    {
        var (issuer, cache, create) = Hooked();
        var auth = create();
        var first = await auth.Tokens.Service().TokenAsync();
        cache.Broken = true;
        await auth.Tokens.RevokeAsync(first);
        Assert.Equal(["at-1"], issuer.Revoked);
    }

    [Fact]
    public async Task ATokenRevokedWhileItIsCachedDoesNotStayThere()
    {
        var (_, cache, create) = Hooked();
        var auth = create();
        var stored = "";
        cache.BeforePut = async key =>
        {
            stored = key;
            await auth.Tokens.RevokeAsync(ZitadelAccessToken.From("at-1"));
        };
        await auth.Tokens.Service().TokenAsync();
        Assert.Equal("", await cache.GetAsync(stored));
    }
}
