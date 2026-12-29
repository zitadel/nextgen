using System.Net;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class ClientTest
{
    private static JsonObject AddressesData => JsonNode.Parse("""
    {
      "private": [
        "0.0.0.0", "0.1.2.3", "10.0.0.1", "100.64.0.1", "100.100.100.200", "127.0.0.1", "169.254.169.254",
        "172.16.0.1", "192.0.0.192", "192.0.2.1", "192.88.99.1", "192.168.1.1", "198.18.0.1", "198.19.255.1",
        "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
        "::", "::1", "::127.0.0.1", "::ffff:127.0.0.1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a00:1", "100::1",
        "2001::1", "2001:db8::1", "2002:7f00:1::", "3fff::1", "fc00::1", "fd00::1", "fe80::1", "fec0::1", "ff02::1"
      ],
      "public": ["1.1.1.1", "8.8.8.8", "100.128.0.1", "193.0.0.1", "2001:4860:4860::8888", "2606:4700:4700::1111"]
    }
    """)!.AsObject();

    private static JsonObject AppClientData => JsonNode.Parse("""
    {
      "cases": [
        { "name": "the listed origin", "listed": ["https://mcp.example.com"], "server": "https://mcp.example.com/mcp", "used": true },
        { "name": "a trailing slash", "listed": ["https://mcp.example.com/"], "server": "https://mcp.example.com/mcp", "used": true },
        { "name": "the default port", "listed": ["https://mcp.example.com:443"], "server": "https://mcp.example.com/mcp", "used": true },
        { "name": "another letter case", "listed": ["https://MCP.example.com"], "server": "https://mcp.example.com/mcp", "used": true },
        { "name": "a local server", "listed": ["http://localhost:3000"], "server": "http://localhost:3000/mcp", "used": true },
        { "name": "an empty list", "listed": [], "server": "https://mcp.example.com/mcp", "used": false },
        { "name": "another host", "listed": ["https://mcp.example.com"], "server": "https://other.example.com/mcp", "used": false },
        { "name": "a subdomain", "listed": ["https://example.com"], "server": "https://mcp.example.com/mcp", "used": false },
        { "name": "a longer host", "listed": ["https://mcp.example.com"], "server": "https://mcp.example.com.other.test/mcp", "used": false },
        { "name": "another port", "listed": ["https://mcp.example.com"], "server": "https://mcp.example.com:8443/mcp", "used": false },
        { "name": "another scheme", "listed": ["https://localhost:3000"], "server": "http://localhost:3000/mcp", "used": false }
      ],
      "refused": [
        "",
        "mcp.example.com",
        "http://mcp.example.com",
        "ftp://mcp.example.com",
        "https://mcp.example.com/mcp",
        "https://mcp.example.com?a=1",
        "https://mcp.example.com#a",
        "https://user@mcp.example.com",
        "https://*.example.com"
      ]
    }
    """)!.AsObject();

    private const string Server = "https://mcp.example.com/mcp";
    private const string MetadataUrl = "https://mcp.example.com/.well-known/oauth-protected-resource/mcp";

    private static HttpResponseMessage Challenged(int status, string header)
    {
        var response = new HttpResponseMessage((HttpStatusCode)status);
        response.Headers.TryAddWithoutValidation("www-authenticate", header);
        return response;
    }

    private sealed class Recording(IZitadelTokenStore inner) : IZitadelTokenStore
    {
        public List<(string Key, string Value)> Puts { get; } = [];
        public Task<string?> GetAsync(string key, CancellationToken cancellationToken = default) => inner.GetAsync(key, cancellationToken);
        public Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
        {
            lock (Puts) Puts.Add((key, value));
            return inner.PutAsync(key, value, life, cancellationToken);
        }
        public Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default) => inner.TakeAsync(key, cancellationToken);
    }

    /// <summary>An MCP server, its authorization server and a client of them.</summary>
    private sealed class World
    {
        public ZitadelFakeIssuer Issuer { get; } = new();
        public Queue<Func<Task<HttpResponseMessage>>> Answers { get; } = [];
        public List<HttpRequestMessage> Sent { get; } = [];
        public ZitadelAuth Auth { get; }
        public Recording Store { get; }
        public ZitadelMcpClient Client { get; }

        public World(ZitadelMcpClientOptions? options = null, JsonObject? extra = null, string published = Server,
            IReadOnlyList<JsonNode>? offered = null, IReadOnlyList<string>? privateHosts = null)
        {
            var http = new Stub(async request =>
            {
                var url = request.RequestUri!;
                if (url.AbsoluteUri == MetadataUrl)
                    return Stub.Json(new JsonObject
                    {
                        ["resource"] = published,
                        ["authorization_servers"] = new JsonArray(Issuer.Issuer),
                        ["scopes_supported"] = new JsonArray([.. (offered ?? ["a"]).Select(one => one.DeepClone())]),
                    }.ToJsonString());
                if (url.GetLeftPart(UriPartial.Authority) == "https://mcp.example.com")
                {
                    lock (Sent) Sent.Add(request);
                    if (!request.Headers.Contains("authorization")) return Challenged(401, $"Bearer resource_metadata=\"{MetadataUrl}\"");
                    return Answers.TryDequeue(out var next) ? await next() : new HttpResponseMessage { Content = new StringContent("ok") };
                }
                if (url.AbsolutePath == "/.well-known/oauth-authorization-server")
                {
                    var document = new JsonObject
                    {
                        ["issuer"] = Issuer.Issuer,
                        ["authorization_endpoint"] = $"{Issuer.Issuer}/authorize",
                        ["token_endpoint"] = $"{Issuer.Issuer}/token",
                        ["code_challenge_methods_supported"] = new JsonArray("S256"),
                        ["scopes_supported"] = new JsonArray("offline_access"),
                    };
                    foreach (var (name, value) in extra ?? []) document[name] = value?.DeepClone();
                    return Stub.Json(document.ToJsonString());
                }
                using var invoker = new HttpMessageInvoker(Issuer, disposeHandler: false);
                return await invoker.SendAsync(request, CancellationToken.None);
            });
            // The test hosts have no address, so they are named as allowed.
            Auth = new(Issuer.Config(), Issuer.Options() with { Http = http, AllowedPrivateHosts = [.. privateHosts ?? ["mcp.example.com", "issuer.example.com"]] });
            Store = new(new ZitadelMemoryTokenStore(Issuer.Clock));
            options ??= new();
            Client = new(Auth, options with { Store = Store, AppClientServers = options.AppClientServers ?? ["https://mcp.example.com"] });
        }

        public Task<HttpClient> ConnectAsync(string owner = "ada") =>
            Client.ConnectAsync(ZitadelResourceUrl.From(Server), owner, TestContext.Current.CancellationToken);

        public Task<HttpClient> ServiceAsync() => Client.ConnectServiceAsync(ZitadelResourceUrl.From(Server), TestContext.Current.CancellationToken);

        public static HttpRequestMessage Callback(Uri login, string query = "code=c") =>
            new(HttpMethod.Get, $"https://app.example.com/auth/callback?{query}&state={Query.Parse(login.Query).Get("state")}");

        public async Task<HttpClient> LogInAsync()
        {
            var login = await LoginUrlAsync(() => ConnectAsync());
            await Client.FinishAsync(Callback(login), "ada", TestContext.Current.CancellationToken);
            return await ConnectAsync();
        }

        public IEnumerable<ZitadelFakeRequest> Grants(string type) => Issuer.Requests.Where(one => one.Form("grant_type") == type);

        public void Answer(int status, string header) => Answers.Enqueue(() => Task.FromResult(Challenged(status, header)));
    }

    private static async Task<Uri> LoginUrlAsync(Func<Task> work)
    {
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(work);
        Assert.Equal("login_required", error.Code);
        return error.LoginUrl!;
    }

    private static Task<HttpResponseMessage> Get(HttpClient client, string url = Server) => client.GetAsync(url, TestContext.Current.CancellationToken);

    private static Task<ZitadelAuthException> RefusedAsync(string code, Func<Task> work) => Support.CodeAsync(code, work);

    public class ConnectLogsInAndCallsTheServer
    {
        [Fact]
        public async Task AsksForALoginWithPkceResourceAndTheScopesOfTheServer()
        {
            var world = new World();
            var query = Query.Parse((await LoginUrlAsync(() => world.ConnectAsync())).Query);
            Assert.Equal((Server, "S256", "a offline_access", "client-1"),
                (query.Get("resource"), query.Get("code_challenge_method"), query.Get("scope"), query.Get("client_id")));
        }

        [Fact]
        public async Task SendsTheTokenOfTheOwnerAfterTheLogin()
        {
            var world = new World();
            using var client = await world.LogInAsync();
            using var response = await Get(client);
            Assert.Equal("ok", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
            Assert.Equal("Bearer", world.Sent[^1].Headers.Authorization!.Scheme);
            Assert.Equal(Server, world.Grants("authorization_code").Single().Form("resource"));
        }

        [Fact]
        public async Task CompletesALoginOnceAndOnlyForItsOwner()
        {
            var world = new World();
            var login = await LoginUrlAsync(() => world.ConnectAsync());
            await RefusedAsync("callback_invalid", () => world.Client.FinishAsync(World.Callback(login), "eve"));
            await RefusedAsync("callback_invalid", () => world.Client.FinishAsync(World.Callback(login), "ada"));
        }

        [Fact]
        public async Task RefusesAnAnswerOfAnotherIssuer()
        {
            var world = new World();
            var login = await LoginUrlAsync(() => world.ConnectAsync());
            await RefusedAsync("issuer_mismatch", () => world.Client.FinishAsync(World.Callback(login, "code=c&iss=https://evil.example"), "ada"));
        }

        [Fact]
        public async Task HaveTheFormAndTheKeysThatAllLibrariesShare()
        {
            var world = new World();
            using var client = await world.LogInAsync();
            var sealer = new ZitadelSealer(world.Auth.Config.Secrets!);
            var records = world.Store.Puts.Select(put =>
            {
                Assert.Matches("^zitadel:mcp:[0-9a-f]{64}$", put.Key);
                return JsonNode.Parse(sealer.Open("mcp-client", put.Value)!)!.AsObject();
            }).ToList();
            foreach (var record in records.Take(2))
                Assert.Equal(("ada", Server, world.Auth.Config.Issuer), (record["owner"].Text(), record["server"].Text(), record["issuer"].Text()));
            Assert.NotEmpty(records[0]["verifier"].Text()!);
            Assert.Equal(world.Auth.Config.ClientId, records[1]["clientId"].Text());
            Assert.NotEmpty(records[1]["access"].Text()!);
            Assert.True(records[1]["expires"]!.GetValue<long>() > 0);
            Assert.False(records[1].ContainsKey("verifier"));
        }

        [Fact]
        public async Task SendsATokenOfTheClientCredentialsGrant()
        {
            var world = new World();
            using var client = await world.ServiceAsync();
            Assert.Equal(200, (int)(await Get(client)).StatusCode);
            Assert.Single(world.Grants("client_credentials"));
            Assert.Equal("Bearer", world.Sent[^1].Headers.Authorization!.Scheme);
        }

        [Theory]
        [InlineData("no reserved scope by default", null, "a b c")]
        [InlineData("only the listed server scopes", "b team:t", "b team:t")]
        [InlineData("no server scope for an empty list", "", "")]
        public async Task Takes(string what, string? listed, string expected)
        {
            var options = new ZitadelMcpClientOptions
            {
                ServerScopes = listed?.Split(' ', StringSplitOptions.RemoveEmptyEntries).Select(ZitadelScope.From).ToList(),
            };
            var world = new World(options, offered: ["a b", "urn:zitadel:iam:org:project:id:x:aud", "URN:Zitadel:x", "team:t", "c IdP:g", 7]);
            var query = Query.Parse((await LoginUrlAsync(() => world.ConnectAsync())).Query);
            Assert.True(query.Get("scope") == $"{expected} offline_access".Trim(), $"{what}: {query.Get("scope")}");
            using var client = await world.ServiceAsync();
            using var response = await Get(client);
            Assert.Equal(expected, world.Grants("client_credentials").First().Form("scope") ?? "");
        }
    }

    public class TheTokenStaysBelowTheServerAddress
    {
        [Fact]
        public async Task NeverSendsTheTokenElsewhere()
        {
            using var client = await new World().LogInAsync();
            await RefusedAsync("config_invalid", () => Get(client, "https://evil.example/mcp"));
            await RefusedAsync("config_invalid", () => Get(client, "https://mcp.example.com/mcpx"));
        }

        [Theory]
        [InlineData("..%2fadmin")]
        [InlineData("%2e%2e%2fadmin")]
        [InlineData("..%5Cadmin")]
        [InlineData("a%2Fb")]
        public async Task NeverSendsTheTokenToTheEncodedPath(string path)
        {
            using var client = await new World().LogInAsync();
            await RefusedAsync("config_invalid", () => Get(client, $"{Server}/{path}"));
        }

        [Fact]
        public async Task TakesAServerThatPublishesItsAddressWithTheDefaultPort()
        {
            var world = new World(published: "https://mcp.example.com:443/mcp");
            await LoginUrlAsync(() => world.ConnectAsync());
        }

        [Theory]
        [InlineData("https://mcp.example.com:8443/mcp")]
        [InlineData("not an address")]
        public async Task RefusesAServerThatPublishesTheAddress(string published)
        {
            var world = new World(published: published);
            await RefusedAsync("server_refused", () => world.ConnectAsync());
        }

        [Fact]
        public async Task SendsTheTokenToNoOtherAddress()
        {
            using var client = await new World().ServiceAsync();
            await RefusedAsync("config_invalid", () => Get(client, "https://other.example.com/"));
        }
    }

    public class RenewalAndStepUps
    {
        [Fact]
        public async Task RenewsBeforeExpiryAndAfterInvalidToken()
        {
            var world = new World();
            using var client = await world.LogInAsync();
            world.Issuer.Clock.Advance(TimeSpan.FromSeconds(280));
            await Get(client);
            world.Answer(401, "Bearer error=\"invalid_token\"");
            using var response = await Get(client);
            Assert.Equal("ok", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
            Assert.Equal(2, world.Grants("refresh_token").Count());
        }

        [Fact]
        public async Task StartsANewLoginWithTheLargerScopeAtMostTwice()
        {
            var world = new World();
            using var client = await world.LogInAsync();
            for (var i = 0; i < 3; i++) world.Answer(403, "Bearer error=\"insufficient_scope\", scope=\"a b\"");
            var login = await LoginUrlAsync(() => Get(client));
            Assert.Equal("a offline_access b", Query.Parse(login.Query).Get("scope"));
            await LoginUrlAsync(() => Get(client));
            await RefusedAsync("permission_missing", () => Get(client));
        }

        [Fact]
        public async Task KeepsATokenThatWasRenewedWhileACallWasRunning()
        {
            var world = new World();
            using var client = await world.LogInAsync();
            world.Answer(403, "Bearer error=\"insufficient_scope\", scope=\"a b\"");
            await LoginUrlAsync(() => Get(client));
            var slow = new TaskCompletionSource<HttpResponseMessage>();
            var reached = new TaskCompletionSource();
            world.Answers.Enqueue(() =>
            {
                reached.SetResult();
                return slow.Task;
            });
            var pending = Get(client);
            await reached.Task;
            world.Issuer.Clock.Advance(TimeSpan.FromHours(1));
            await Get(client);
            slow.SetResult(new HttpResponseMessage { Content = new StringContent("ok") });
            await pending;
            var sealer = new ZitadelSealer(world.Auth.Config.Secrets!);
            var saved = JsonNode.Parse(sealer.Open("mcp-client", world.Store.Puts[^1].Value)!)!.AsObject();
            var refreshed = world.Grants("refresh_token").Single();
            Assert.False(saved.ContainsKey("stepUps"));
            Assert.NotEqual(refreshed.Form("refresh_token"), saved["refresh"].Text());
        }

        [Fact]
        public async Task GetsANewTokenOnceForInvalidToken()
        {
            var world = new World();
            using var client = await world.ServiceAsync();
            world.Answer(401, "Bearer error=\"invalid_token\"");
            Assert.Equal(200, (int)(await Get(client)).StatusCode);
            Assert.Equal(2, world.Grants("client_credentials").Count());
        }

        [Fact]
        public async Task GivesPermissionMissingBecauseAJobCannotLogInAgain()
        {
            var world = new World();
            using var client = await world.ServiceAsync();
            world.Answer(403, "Bearer error=\"insufficient_scope\"");
            await RefusedAsync("permission_missing", () => Get(client));
        }

        [Fact]
        public async Task DropsAReservedScopeOfAChallenge()
        {
            var world = new World();
            using var client = await world.LogInAsync();
            world.Answer(403, "Bearer error=\"insufficient_scope\", scope=\"a urn:zitadel:x b\"");
            var login = await LoginUrlAsync(() => Get(client));
            Assert.Equal("a offline_access b", Query.Parse(login.Query).Get("scope"));
        }
    }

    public class ConnectRefusesPrivateAndPlainAddresses
    {
        [Theory]
        [InlineData("no allowed issuer", "issuer_not_allowed")]
        [InlineData("no PKCE", "server_refused")]
        [InlineData("a private address", "server_refused")]
        public async Task FailsWithOptionsAndExtraByCode(string what, string code)
        {
            var world = new World(
                new() { AllowedIssuers = what == "no allowed issuer" ? [] : null },
                what == "no PKCE" ? new JsonObject { ["code_challenge_methods_supported"] = new JsonArray() } : null,
                privateHosts: what == "a private address" ? [] : null);
            var address = what == "a private address" ? "https://127.0.0.1/mcp" : Server;
            await RefusedAsync(code, () => world.Client.ConnectAsync(ZitadelResourceUrl.From(address), "ada"));
        }

        [Fact]
        public async Task RefusesANameThatDoesNotResolve()
        {
            var world = new World(privateHosts: []);
            await RefusedAsync("server_refused", () => world.Client.ConnectAsync(ZitadelResourceUrl.From("https://nowhere.invalid/mcp"), "ada"));
        }

        [Theory]
        [InlineData("registrations", null)]
        [InlineData("redirectUrl", "http://app.example.com/cb")]
        public void RefusesToStartWith(string field, string? redirectUrl)
        {
            var options = new ZitadelMcpClientOptions
            {
                Registrations = field == "registrations" ? [] : null,
                RedirectUrl = redirectUrl,
            };
            var error = Assert.Throws<ZitadelAuthException>(() => new World(options));
            Assert.Equal(("config_invalid", field), (error.Code, error.Field));
        }

        [Fact]
        public void NeedsSecretsForAStoreOfTheApplication()
        {
            var issuer = new ZitadelFakeIssuer();
            var plain = new ZitadelAuth(issuer.Config() with { Secrets = null, RedirectUrl = null, Lifetime = null }, issuer.Options());
            const string redirect = "https://app.example.com/auth/callback";
            var own = Assert.Throws<ZitadelAuthException>(() => new ZitadelMcpClient(plain, new() { Store = new Unused(), RedirectUrl = redirect }));
            Assert.Equal(("config_invalid", "secrets"), (own.Code, own.Field));
            Assert.NotNull(new ZitadelMcpClient(plain, new() { Store = new ZitadelMemoryTokenStore(), RedirectUrl = redirect }));
        }

        [Fact]
        public void RefusesARedirectAddressWithAFragment()
        {
            var issuer = new ZitadelFakeIssuer();
            var error = Assert.Throws<ZitadelAuthException>(() => new ZitadelMcpClient(new ZitadelAuth(issuer.Config(), issuer.Options()),
                new() { RedirectUrl = "https://app.example.com/auth/callback#part" }));
            Assert.Equal(("config_invalid", "redirectUrl"), (error.Code, error.Field));
        }
    }

    public class OnlyPublicAddressesAreDialed
    {
        [Theory]
        [InlineData("127.0.0.1")]
        [InlineData("::1")]
        [InlineData("169.254.169.254")]
        [InlineData("10.0.0.1")]
        [InlineData("100.100.100.200")]
        [InlineData("0.0.0.0")]
        [InlineData("::ffff:127.0.0.1")]
        [InlineData("64:ff9b::a9fe:a9fe")]
        [InlineData("64:ff9b:1::a00:1")]
        [InlineData("2002:7f00:1::")]
        [InlineData("::127.0.0.1")]
        [InlineData("198.18.0.1")]
        [InlineData("198.19.255.1")]
        [InlineData("192.0.0.192")]
        [InlineData("240.0.0.1")]
        [InlineData("2001::1")]
        public async Task RefusesAPrivateAddress(string address)
        {
            Assert.True(ZitadelAddresses.IsPrivate(address), address);
            var issuer = new ZitadelFakeIssuer();
            var client = new ZitadelMcpClient(new ZitadelAuth(issuer.Config(), new() { Clock = issuer.Clock }),
                new() { Store = new ZitadelMemoryTokenStore() });
            var host = address.Contains(':') ? $"[{address}]" : address;
            await RefusedAsync("server_refused", () => client.ConnectAsync(ZitadelResourceUrl.From($"https://{host}/mcp"), "ada"));
        }

        [Fact]
        public async Task ChecksTheAddressesOfANameWhileItConnects()
        {
            using var invoker = new HttpMessageInvoker(ZitadelAddresses.CheckedHandler());
            using var request = new HttpRequestMessage(HttpMethod.Get, "https://localhost/mcp");
            var error = await Record.ExceptionAsync(() => invoker.SendAsync(request, TestContext.Current.CancellationToken));
            Assert.Equal("server_refused", ((error as ZitadelAuthException ?? error?.InnerException as ZitadelAuthException)!).Code);
        }

        [Fact]
        public void AddressVectors()
        {
            var file = AddressesData;
            foreach (var (section, expected) in new[] { ("private", true), ("public", false) })
            {
                var cases = file[section].Texts();
                for (var index = 0; index < cases.Count; index++)
                {
                    Assert.True(ZitadelAddresses.IsPrivate(cases[index]) == expected, cases[index]);
                }
            }
        }
    }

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
    public async Task TheHandlerOfTheApplicationGetsTheCheckedAddress()
    {
        System.Net.IPAddress? seen = null;
        var issuer = new ZitadelFakeIssuer();
        var http = new Stub(request =>
        {
            request.Options.TryGetValue(ZitadelPinnedAddress.Option, out seen);
            return Task.FromResult(new HttpResponseMessage(System.Net.HttpStatusCode.NotFound));
        });
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Http = http });
        var client = new ZitadelMcpClient(auth, new() { Store = new ZitadelMemoryTokenStore(issuer.Clock) });
        await Assert.ThrowsAsync<ZitadelAuthException>(() =>
            client.ConnectAsync(ZitadelResourceUrl.From("https://93.184.216.34/mcp"), "ada", TestContext.Current.CancellationToken));
        Assert.Equal(System.Net.IPAddress.Parse("93.184.216.34"), seen);
    }

    [Fact]
    public async Task AppClientServerVectors()
    {
        var cases = AppClientData["cases"]!.AsArray();
        for (var index = 0; index < cases.Count; index++)
        {
            var one = cases[index]!;
            var (server, used) = (one["server"].Text(), one["used"]!.GetValue<bool>());
            var client = ClientFor(one["listed"].Texts(), server);
            var error = await Assert.ThrowsAsync<ZitadelAuthException>(() =>
                client.ConnectAsync(ZitadelResourceUrl.From(server), "ada", TestContext.Current.CancellationToken));
            Assert.True(error.Code == (used ? "login_required" : "server_refused"), $"{one["name"]}: {error.Code}");
            if (used) Assert.Contains("client_id=client-1", error.LoginUrl!.Query, StringComparison.Ordinal);
        }
    }

    public static TheoryData<string> RefusedAppClientEntries()
    {
        var data = new TheoryData<string>();
        foreach (var entry in AppClientData["refused"]!.AsArray().Texts()) data.Add(entry);
        return data;
    }

    [Theory]
    [MemberData(nameof(RefusedAppClientEntries))]
    public void RefusesTheEntry(string entry)
    {
        var error = Assert.Throws<ZitadelAuthException>(() => ClientFor([entry], "https://mcp.example.com/mcp"));
        Assert.Equal(("config_invalid", "appClientServers"), (error.Code, error.Field));
    }
}
