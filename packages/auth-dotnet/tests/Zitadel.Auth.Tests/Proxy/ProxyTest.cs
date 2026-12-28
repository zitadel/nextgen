namespace Zitadel.Auth.Tests;

public class ProxyTest
{
    private static (ZitadelHostedProxy Proxy, List<HttpRequestMessage> Got) World(bool trust = false, string? peer = null)
    {
        var got = new List<HttpRequestMessage>();
        var services = new ZitadelServices(new Stub(r =>
        {
            got.Add(r);
            return Task.FromResult(Stub.Json("{}"));
        }));
        var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("secret"), services, trustForwardedHeaders: trust)
            .ForServer("https://zitadel.example.com", false);
        return (new ZitadelHostedProxy(hosted, services, "https://zitadel.example.com", "https://app.example.com", clientAddress: _ => peer), got);
    }

    private static HttpRequestMessage Get(string path) => new(HttpMethod.Get, $"https://app.example.com{path}");

    [Fact]
    public async Task ProxyPathVectors()
    {
        var file = Vectors.Load("hosted")["proxyPaths"]!;
        foreach (var path in file["forwarded"].Texts())
        {
            var (proxy, got) = World();
            using var response = await proxy.HandleAsync(Get(path));
            Assert.True((int)response.StatusCode == 200 && got.Count == 1, $"{path}: {(int)response.StatusCode}");
        }
        foreach (var path in file["refused"].Texts())
        {
            var (proxy, got) = World();
            using var response = await proxy.HandleAsync(Get(path));
            Assert.True((int)response.StatusCode == 404 && got.Count == 0, $"{path}: {(int)response.StatusCode}");
        }
        Ran.All("hosted", "proxyPaths.forwarded");
        Ran.All("hosted", "proxyPaths.refused");
    }

    [Fact]
    public async Task ForwardedForVectors()
    {
        foreach (var one in Vectors.List("hosted", "forwardedFor"))
        {
            var (proxy, got) = World(one!["trust"]!.GetValue<bool>(), one["peer"].Text());
            var request = Get("/__nextgen/api/v1/projects/abc/sessions/me");
            if (one["sent"].Text() is { Length: > 0 } sent) request.Headers.TryAddWithoutValidation("x-forwarded-for", sent);
            using var response = await proxy.HandleAsync(request);
            var found = got.Single().Headers.NonValidated.TryGetValues("x-forwarded-for", out var values) ? string.Join(", ", values.ToArray()) : "";
            Assert.Equal(one["forwarded"].Text(), found);
        }
        Ran.All("hosted", "forwardedFor");
    }
}
