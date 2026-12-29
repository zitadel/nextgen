using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class MetadataTest
{
    private static JsonObject MetadataData => JsonNode.Parse("""
    {
      "cases": [
        {
          "name": "v4",
          "issuer": "https://zitadel.example.com",
          "document": {
            "issuer": "https://zitadel.example.com",
            "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
            "token_endpoint": "https://zitadel.example.com/oauth/v2/token",
            "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
            "introspection_endpoint": "https://zitadel.example.com/oauth/v2/introspect",
            "end_session_endpoint": "https://zitadel.example.com/oidc/v1/end_session"
          },
          "error": null
        },
        {
          "name": "v5",
          "issuer": "https://zitadel.example.com/project",
          "document": {
            "issuer": "https://zitadel.example.com/project",
            "authorization_endpoint": "https://zitadel.example.com/project/oauth/v2/authorize",
            "token_endpoint": "https://zitadel.example.com/project/oauth/v2/token",
            "jwks_uri": "https://zitadel.example.com/project/oauth/v2/keys",
            "authorization_response_iss_parameter_supported": true,
            "client_id_metadata_document_supported": true,
            "code_challenge_methods_supported": [
              "S256"
            ]
          },
          "error": null
        },
        {
          "name": "loopback",
          "issuer": "http://localhost:8080",
          "document": {
            "issuer": "http://localhost:8080",
            "authorization_endpoint": "http://localhost:8080/oauth/v2/authorize",
            "token_endpoint": "http://localhost:8080/oauth/v2/token",
            "jwks_uri": "http://localhost:8080/oauth/v2/keys"
          },
          "error": null
        },
        {
          "name": "other issuer",
          "issuer": "https://zitadel.example.com",
          "document": {
            "issuer": "https://zitadel.example.com/",
            "authorization_endpoint": "https://zitadel.example.com//oauth/v2/authorize",
            "token_endpoint": "https://zitadel.example.com//oauth/v2/token",
            "jwks_uri": "https://zitadel.example.com//oauth/v2/keys"
          },
          "error": "config_invalid"
        },
        {
          "name": "plain endpoint",
          "issuer": "https://zitadel.example.com",
          "document": {
            "issuer": "https://zitadel.example.com",
            "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
            "token_endpoint": "http://zitadel.example.com/token",
            "jwks_uri": "https://zitadel.example.com/oauth/v2/keys"
          },
          "error": "server_refused"
        },
        {
          "name": "not an object",
          "issuer": "https://zitadel.example.com",
          "document": [
            1
          ],
          "error": "server_refused"
        }
      ]
    }
    """)!.AsObject();

    public static TheoryData<int, string> Cases => Support.Rows(MetadataData["cases"]!.AsArray());

    [Theory, MemberData(nameof(Cases))]
    public void MetadataVectors(int index, string name)
    {
        var one = MetadataData["cases"]!.AsArray()[index]!;
        string? code = null;
        try { ZitadelServerMetadata.Parse(one["document"].Element(), one["issuer"].Text()); }
        catch (ZitadelAuthException error) { code = error.Code; }
        Assert.True(one["error"]?.GetValue<string>() == code, $"{name}: {code}");
    }

    private static ZitadelDiscovery Discovery(Func<HttpRequestMessage, HttpResponseMessage> answer) =>
        new(new ZitadelServices(new Stub(r => Task.FromResult(answer(r)))));

    private static System.Text.Json.JsonElement Document(string text) => System.Text.Json.Nodes.JsonNode.Parse(text).Element();

    [Fact]
    public async Task DiscoverCachesAndFallsBack()
    {
        var issuer = new ZitadelFakeIssuer();
        var discovery = new ZitadelDiscovery(new ZitadelServices(issuer));
        await discovery.DiscoverAsync(issuer.Issuer, TestContext.Current.CancellationToken);
        Assert.Equal(issuer.Issuer, (await discovery.DiscoverAsync(issuer.Issuer, TestContext.Current.CancellationToken)).Issuer);
        Assert.Single(issuer.Requests);
        var fallback = Discovery(r => r.RequestUri!.AbsolutePath.Contains("openid", StringComparison.Ordinal)
            ? new(System.Net.HttpStatusCode.NotFound)
            : Stub.Json("""{"issuer":"https://a.example","token_endpoint":"https://a.example/token"}"""));
        Assert.NotNull(await fallback.DiscoverAsync("https://a.example", TestContext.Current.CancellationToken));
    }

    [Fact]
    public void ParseRefusals()
    {
        var found = ZitadelServerMetadata.Parse(Document("""{"issuer":"i","token_endpoint":"https://a/t","jwks_uri":"http://evil.example/k"}"""), "i");
        Assert.Equal(("https://a/t", null), (found.TokenEndpoint, found.KeysUrl));
        Support.Code("config_invalid", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"x"}"""), "i"));
        Support.Code("server_refused", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"i"}"""), "i"));
        Assert.True(ZitadelServerMetadata.IsSecureUrl("http://localhost:1"));
        Assert.False(ZitadelServerMetadata.IsSecureUrl("http://a.example"));
        const string issuer = "https://id.example.com";
        Support.Code("config_invalid", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"https://id.example.com/"}"""), issuer));
        Support.Code("server_refused", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}"""), issuer));
        Support.Code("server_refused", () => ZitadelServerMetadata.Parse(Document("\"nope\""), issuer));
    }

    [Fact]
    public void HttpIsTakenOnlyOnTheLoopbackHostsOfTheSet()
    {
        foreach (var (host, accepted) in new[] { ("127.0.0.1", true), ("[::1]", true), ("127.0.0.2", false), ("app.localhost", false) })
            Assert.Equal(accepted, ZitadelServerMetadata.IsSecureUrl($"http://{host}/"));
    }

    [Fact]
    public void AConfiguredIssuerWithATrailingSlashIsAConfigError() =>
        Support.Field("issuer", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"https://id.example.com"}"""), "https://id.example.com/"));

    [Fact]
    public async Task DocumentRoundTrip()
    {
        const string document = """{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys"}""";
        var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(document))));
        var read = await new ZitadelDiscovery(services).DiscoverAsync("https://id.example.com", TestContext.Current.CancellationToken);
        var stored = await services.Cache.GetAsync("zitadel:metadata:https://id.example.com", TestContext.Current.CancellationToken);
        var kept = Document(stored!).GetProperty("document");
        Assert.Equal(document, kept.GetRawText());
        Assert.Equal(read, ZitadelServerMetadata.Parse(kept, "https://id.example.com"));
    }

    [Fact]
    public async Task AServerThatIsDownIsNotARefusal()
    {
        foreach (var (status, code) in new[] { (500, "server_unavailable"), (404, "server_refused") })
            await Support.CodeAsync(code, () => Discovery(_ => new((System.Net.HttpStatusCode)status)).DiscoverAsync("https://a.example"));
        await Support.CodeAsync("server_unavailable", () => Discovery(r => new((System.Net.HttpStatusCode)
            (r.RequestUri!.AbsolutePath.Contains("openid", StringComparison.Ordinal) ? 503 : 404))).DiscoverAsync("https://a.example"));
        await Support.CodeAsync("server_unavailable", () => Discovery(_ => throw new HttpRequestException("offline")).DiscoverAsync("https://a.example"));
    }

    private const string OldIssuer = "https://a.example";

    private sealed class Server
    {
        public ZitadelFixedClock Clock { get; } = new();
        public int Requests { get; private set; }
        public Func<Task<HttpResponseMessage>> Answer { get; set; } = Good;
        public ZitadelDiscovery Discovery { get; }

        public Server() =>
            Discovery = new ZitadelDiscovery(new ZitadelServices(new Stub(_ =>
            {
                Requests++;
                return Answer();
            }), Clock));

        public static Task<HttpResponseMessage> Good() =>
            Task.FromResult(Stub.Json($$"""{"issuer":"{{OldIssuer}}","token_endpoint":"{{OldIssuer}}/token"}"""));

        public Task<ZitadelServerMetadata> Discover() => Discovery.DiscoverAsync(OldIssuer, TestContext.Current.CancellationToken);
    }

    private static Func<Task<HttpResponseMessage>> Status(int status) =>
        () => Task.FromResult(new HttpResponseMessage((System.Net.HttpStatusCode)status));

    private static async Task<Server> Expired()
    {
        var server = new Server();
        await server.Discover();
        server.Clock.Advance(TimeSpan.FromSeconds(3601));
        return server;
    }

    [Theory]
    [InlineData(503)]
    [InlineData(429)]
    [InlineData(null)]
    public async Task OldCopyOnATemporaryFailure(int? status)
    {
        var server = await Expired();
        server.Answer = status is { } code ? Status(code) : () => throw new HttpRequestException("offline");
        Assert.Equal(OldIssuer, (await server.Discover()).Issuer);
        var asked = server.Requests;
        server.Clock.Advance(TimeSpan.FromSeconds(29));
        Assert.Equal(OldIssuer, (await server.Discover()).Issuer);
        Assert.Equal(asked, server.Requests);
        server.Clock.Advance(TimeSpan.FromSeconds(1));
        server.Answer = Server.Good;
        await server.Discover();
        Assert.Equal(asked + 1, server.Requests);
    }

    [Fact]
    public async Task OldCopyIsNotWaitedFor()
    {
        var server = await Expired();
        var release = new TaskCompletionSource<HttpResponseMessage>(TaskCreationOptions.RunContinuationsAsynchronously);
        server.Answer = () => release.Task;
        var first = server.Discover();
        Assert.Equal(OldIssuer, (await server.Discover()).Issuer);
        release.SetResult(await Server.Good());
        await first;
        Assert.Equal(2, server.Requests);
    }

    [Theory]
    [InlineData(200, """{"issuer":"x"}""", "config_invalid")]
    [InlineData(200, """{"issuer":"https://a.example"}""", "server_refused")]
    [InlineData(200, "<html>", "server_unavailable")]
    [InlineData(404, "", "server_refused")]
    public async Task OldCopyIsDroppedOnAnInvalidAnswer(int status, string body, string code)
    {
        var server = await Expired();
        server.Answer = () => Task.FromResult(new HttpResponseMessage((System.Net.HttpStatusCode)status) { Content = new StringContent(body) });
        await Support.CodeAsync(code, server.Discover);
        server.Answer = Status(503);
        await Support.CodeAsync("server_unavailable", server.Discover);
    }

    [Fact]
    public async Task NoOldCopyAfterADayOrAtTheFirstLoad()
    {
        var late = await Expired();
        late.Clock.Advance(TimeSpan.FromSeconds(86_400 - 3601));
        foreach (var server in new[] { late, new Server() })
        {
            server.Answer = Status(503);
            await Support.CodeAsync("server_unavailable", server.Discover);
        }
    }

    private sealed class FailingCache : IZitadelCache
    {
        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
            throw new InvalidOperationException("down");
    }

    [Fact]
    public async Task AFailingCacheCountsAsEmptyAndTakesNothing()
    {
        var requests = 0;
        var discovery = new ZitadelDiscovery(new ZitadelServices(new Stub(_ =>
        {
            requests++;
            return Server.Good();
        }), cache: new FailingCache()));
        await discovery.DiscoverAsync(OldIssuer, TestContext.Current.CancellationToken);
        Assert.Equal(OldIssuer, (await discovery.DiscoverAsync(OldIssuer, TestContext.Current.CancellationToken)).Issuer);
        Assert.Equal(2, requests);
    }

    [Theory]
    [InlineData("not JSON")]
    [InlineData("""{"until":9999999999,"document":{"issuer":"x"}}""")]
    public async Task AnUnreadableCacheEntryIsReadAgain(string entry)
    {
        var requests = 0;
        var services = new ZitadelServices(new Stub(_ =>
        {
            requests++;
            return Server.Good();
        }));
        await services.Cache.PutAsync($"zitadel:metadata:{OldIssuer}", entry, TimeSpan.FromMinutes(1), TestContext.Current.CancellationToken);
        Assert.Equal(OldIssuer, (await new ZitadelDiscovery(services).DiscoverAsync(OldIssuer, TestContext.Current.CancellationToken)).Issuer);
        Assert.Equal(1, requests);
    }
}
