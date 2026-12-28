using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class ClientTest
{
    private sealed class Unused : IZitadelTokenStore
    {
        public Task<string?> GetAsync(string key, CancellationToken cancellationToken = default) => Task.FromResult<string?>(null);
        public Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => Task.CompletedTask;
        public Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default) => Task.FromResult<string?>(null);
    }

    private static ZitadelMcpClient ClientFor(IReadOnlyList<string> listed, string server)
    {
        var issuer = new ZitadelFakeIssuer();
        var target = new Uri(server);
        var http = new Stub(async request =>
        {
            var url = request.RequestUri!;
            if (url.AbsolutePath.StartsWith("/.well-known/oauth-protected-resource", StringComparison.Ordinal))
                return Stub.Json(new JsonObject { ["resource"] = server, ["authorization_servers"] = new JsonArray(issuer.Issuer) }.ToJsonString());
            if (url.GetLeftPart(UriPartial.Authority) == target.GetLeftPart(UriPartial.Authority))
                return new HttpResponseMessage(System.Net.HttpStatusCode.Unauthorized);
            using var invoker = new HttpMessageInvoker(issuer, disposeHandler: false);
            return await invoker.SendAsync(request, CancellationToken.None);
        });
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Http = http, AllowedPrivateHosts = [target.Host, "issuer.example.com"] });
        return new ZitadelMcpClient(auth, new() { Store = new ZitadelMemoryTokenStore(issuer.Clock), AppClientServers = listed });
    }

    [Fact]
    public async Task AppClientServerVectors()
    {
        var cases = Vectors.List("app_client", "cases");
        for (var index = 0; index < cases.Count; index++)
        {
            var one = cases[index]!;
            var (server, used) = (one["server"].Text(), one["used"]!.GetValue<bool>());
            var client = ClientFor(one["listed"].Texts(), server);
            var error = await Assert.ThrowsAsync<ZitadelAuthException>(() =>
                client.ConnectAsync(ZitadelResourceUrl.From(server), "ada", TestContext.Current.CancellationToken));
            Assert.True(error.Code == (used ? "login_required" : "server_refused"), $"{one["name"]}: {error.Code}");
            if (used) Assert.Contains("client_id=client-1", error.LoginUrl!.Query, StringComparison.Ordinal);
            Ran.Case("app_client", "cases", index);
        }
        var refused = Vectors.List("app_client", "refused").Texts();
        for (var index = 0; index < refused.Count; index++)
        {
            var error = Assert.Throws<ZitadelAuthException>(() => ClientFor([refused[index]], "https://mcp.example.com/mcp"));
            Assert.Equal(("config_invalid", "appClientServers"), (error.Code, error.Field));
            Ran.Case("app_client", "refused", index);
        }
        // A store of its own needs secrets; the memory store does not.
        var issuer = new ZitadelFakeIssuer();
        var open = new ZitadelAuth(issuer.Config() with { Secrets = null, RedirectUrl = null, Lifetime = null }, issuer.Options());
        var own = Assert.Throws<ZitadelAuthException>(() => new ZitadelMcpClient(open,
            new() { Store = new Unused(), RedirectUrl = "https://app.example.com/cb" }));
        Assert.Equal(("config_invalid", "secrets"), (own.Code, own.Field));
    }
}
