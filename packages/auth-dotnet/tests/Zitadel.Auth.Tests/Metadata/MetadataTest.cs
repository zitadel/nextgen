namespace Zitadel.Auth.Tests;

public class MetadataTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("metadata", "cases");

    [Theory, MemberData(nameof(Cases))]
    public void MetadataVectors(int index, string name)
    {
        var one = Vectors.List("metadata", "cases")[index]!;
        string? code = null;
        try { ZitadelServerMetadata.Parse(one["document"].Element(), one["issuer"].Text()); }
        catch (ZitadelAuthException error) { code = error.Code; }
        Assert.True(one["error"]?.GetValue<string>() == code, $"{name}: {code}");
        Ran.Case("metadata", "cases", index);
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
        Support.Code("issuer_mismatch", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"x"}"""), "i"));
        Support.Code("server_refused", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"i"}"""), "i"));
        Assert.True(ZitadelServerMetadata.IsSecureUrl("http://localhost:1"));
        Assert.False(ZitadelServerMetadata.IsSecureUrl("http://a.example"));
        const string issuer = "https://id.example.com";
        Support.Code("issuer_mismatch", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"https://id.example.com/"}"""), issuer));
        Support.Code("server_refused", () => ZitadelServerMetadata.Parse(Document("""{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}"""), issuer));
        Support.Code("server_refused", () => ZitadelServerMetadata.Parse(Document("\"nope\""), issuer));
    }

    [Fact]
    public async Task DocumentRoundTrip()
    {
        const string document = """{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys"}""";
        var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(document))));
        var read = await new ZitadelDiscovery(services).DiscoverAsync("https://id.example.com", TestContext.Current.CancellationToken);
        var stored = await services.Cache.GetAsync("zitadel:metadata:https://id.example.com", TestContext.Current.CancellationToken);
        Assert.Equal(document, stored);
        Assert.Equal(read, ZitadelServerMetadata.Parse(Document(stored!), "https://id.example.com"));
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
}
