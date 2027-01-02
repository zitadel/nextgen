using System.Net;
using Microsoft.AspNetCore.Authentication;
using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Diagnostics;
using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.Http;
using Microsoft.Extensions.DependencyInjection;
using ModelContextProtocol.Client;
using ModelContextProtocol.Protocol;
using ModelContextProtocol.Server;
using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class AspNetCoreTest
{
    private static async Task<(WebApplication App, HttpClient Client)> StartAsync(Action<WebApplicationBuilder> services, Action<WebApplication> routes)
    {
        var builder = WebApplication.CreateBuilder();
        builder.WebHost.UseUrls("http://127.0.0.1:0");
        services(builder);
        var app = builder.Build();
        routes(app);
        await app.StartAsync();
        return (app, new HttpClient(new HttpClientHandler { AllowAutoRedirect = false }) { BaseAddress = new Uri(app.Urls.First()) });
    }

    [Fact]
    public async Task TheSchemeProtectsAnApi()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var resource = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"));
        var (app, client) = await StartAsync(b =>
        {
            b.Services.AddAuthentication(ZitadelAuthenticationHandler.Scheme).AddZitadel(resource);
            b.Services.AddAuthorization();
        }, a =>
        {
            a.UseAuthentication();
            a.UseAuthorization();
            a.MapGet("/orders", (HttpContext c) => c.User.Identity!.Name).RequireAuthorization();
        });
        await using var _ = app;
        using var refused = await client.GetAsync("/orders");
        Assert.Equal(HttpStatusCode.Unauthorized, refused.StatusCode);
        Assert.Contains("resource_metadata", refused.Headers.WwwAuthenticate.ToString());
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("authorization",
            $"Bearer {await issuer.TokenAsync(new() { ["aud"] = "https://api.example.com" })}");
        using var allowed = await client.SendAsync(request);
        Assert.Equal("user-1", await allowed.Content.ReadAsStringAsync());
    }

    [Fact]
    public async Task DoesNotExposeTheFirstSessionToAnotherInstance()
    {
        var issuer = new ZitadelFakeIssuer();
        var first = new ZitadelAuth(issuer.Config(), issuer.Options());
        var second = new ZitadelAuth(issuer.Config() with { Secrets = [ZitadelSecret.From(new string('z', 32))] }, issuer.Options());
        var resource = first.Resource(ZitadelResourceUrl.From("https://api.example.com"));
        var (app, client) = await StartAsync(b =>
        {
            b.Services.AddZitadelAuth(second);
            b.Services.AddAuthentication(ZitadelAuthenticationHandler.Scheme).AddZitadel(resource);
        }, a =>
        {
            a.UseAuthentication();
            a.UseZitadel();
            a.MapGet("/orders", (HttpContext c) => c.GetZitadelPrincipal()?.Id.Value ?? "none");
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("authorization",
            $"Bearer {await issuer.TokenAsync(new() { ["sub"] = "bob", ["aud"] = "https://api.example.com" })}");
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal("none", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task ALoginGuardNextToATokenDoesNotUseTheCookie()
    {
        var (status, _) = await TokenNextToSessionAsync(stacked: true);
        Assert.Equal(HttpStatusCode.Unauthorized, status);
    }

    [Fact]
    public async Task TheTokenCallerPassesAResourceGuardNextToACookieOfAnotherUser()
    {
        var (status, body) = await TokenNextToSessionAsync(stacked: false);
        Assert.Equal((HttpStatusCode.OK, "bob"), (status, body));
    }

    [Fact]
    public Task TheLoginGuardOfAStackDoesNotUseTheCookieNextToAToken() => OneCallerAsync(async (first, second, client, request) =>
    {
        using var response = await client.SendAsync(request("/guards"), TestContext.Current.CancellationToken);
        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
    });

    [Fact]
    public Task TheSessionMiddlewareOfAnotherInstanceDoesNotRefuseTheTokenCaller() => OneCallerAsync(async (first, second, client, request) =>
    {
        using var response = await client.SendAsync(request("/token"), TestContext.Current.CancellationToken);
        Assert.Equal((HttpStatusCode.OK, "ran"), (response.StatusCode, await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken)));
    });

    [Fact]
    public async Task LetsASignedOutVisitorThroughToTheHandler()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(auth), a =>
        {
            a.UseZitadel();
            a.MapGet("/", () => "open").RequireZitadel(auth.Guards.SignedOut());
        });
        await using var _ = app;
        using var response = await client.GetAsync("/", TestContext.Current.CancellationToken);
        Assert.Equal("open", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task GivesNoCallerToAWriteThatAnotherSiteSent()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var saved = await auth.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(auth), a =>
        {
            a.UseZitadel();
            a.MapPost("/orders", (HttpContext c) => c.GetZitadelPrincipal()?.Id.Value ?? "none");
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Post, "/orders");
        request.Headers.TryAddWithoutValidation("cookie", Support.CookieHeader(saved));
        request.Headers.TryAddWithoutValidation("sec-fetch-site", "cross-site");
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal("none", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task ABadTokenIsRefusedNextToAGoodCookieAndTheHandlerDoesNotRun()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var saved = await auth.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var ran = false;
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(auth), a =>
        {
            a.UseZitadel();
            a.MapGet("/orders", () => { ran = true; return "ran"; }).RequireZitadel(auth.Guards.Reject());
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", saved.Select(c => c.Split(';')[0])));
        request.Headers.TryAddWithoutValidation("authorization", "Bearer nonsense");
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
        Assert.False(ran);
    }

    [Fact]
    public async Task DoesNotExposeTheFirstSessionToAnotherInstanceBehindAllGuards()
    {
        var issuer = new ZitadelFakeIssuer();
        var first = new ZitadelAuth(issuer.Config(), issuer.Options());
        var second = new ZitadelAuth(issuer.Config() with { Secrets = [ZitadelSecret.From(new string('z', 32))] }, issuer.Options());
        var saved = await first.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(second), a =>
        {
            var branch = ((IApplicationBuilder)a).New();
            branch.UseZitadel();
            branch.Run(c => c.Response.WriteAsync(c.GetZitadelPrincipal()?.Id.Value ?? "none"));
            var inner = branch.Build();
            a.MapGet("/orders", async (HttpContext c) =>
            {
                await inner(c);
                return Results.Empty;
            }).RequireZitadel(new ZitadelAllGuards(second.Guards.SignedOut("/home"), first.Guards.Login()));
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", saved.Select(c => c.Split(';')[0])));
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal("none", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Theory]
    [InlineData("api.example.com/other?")]
    [InlineData("api.example.com#")]
    [InlineData("user@api.example.com")]
    public async Task RefusesAHostWithAPathQueryFragmentOrUser(string host)
    {
        var (app, client) = await StartAsync(b => { }, a => a.MapGet("/orders", () => "ran"));
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("host", host);
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal(HttpStatusCode.BadRequest, response.StatusCode);
    }

    [Fact]
    public async Task AFailingHandlerAnswers500WithoutTheReason()
    {
        var (app, client) = await StartAsync(b => { }, a => a.MapGet("/broken", () => Task.FromException<string>(new InvalidOperationException("secret"))));
        await using var _ = app;
        using var response = await client.GetAsync("/broken", TestContext.Current.CancellationToken);
        Assert.Equal(HttpStatusCode.InternalServerError, response.StatusCode);
        Assert.DoesNotContain("secret", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task DoesNotExposeTheFirstSessionToAnotherInstanceBehindALoginGuard()
    {
        var issuer = new ZitadelFakeIssuer();
        var first = new ZitadelAuth(issuer.Config(), issuer.Options());
        var second = new ZitadelAuth(issuer.Config() with { Secrets = [ZitadelSecret.From(new string('z', 32))] }, issuer.Options());
        var saved = await first.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(second), a =>
        {
            var branch = ((IApplicationBuilder)a).New();
            branch.UseZitadel();
            branch.Run(c => c.Response.WriteAsync(c.GetZitadelPrincipal()?.Id.Value ?? "none"));
            var inner = branch.Build();
            a.MapGet("/orders", async (HttpContext c) =>
            {
                await inner(c);
                return Results.Empty;
            }).RequireZitadel(first.Guards.Login());
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("cookie", Support.CookieHeader(saved));
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal("none", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task GivesTheSessionToTheHandlerBehindTheMiddlewareAndALoginGuard()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var saved = await auth.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(auth), a =>
        {
            a.UseZitadel();
            a.MapGet("/orders", (HttpContext c) => c.GetZitadelPrincipal()?.Id.Value ?? "none").RequireZitadel(auth.Guards.Login());
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("cookie", Support.CookieHeader(saved));
        using var response = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal("user-1", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task TheApiGuardLeavesTheBodyToTheHandler()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var resource = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"));
        var (app, client) = await StartAsync(b =>
        {
            b.Services.AddAuthentication(ZitadelAuthenticationHandler.Scheme).AddZitadel(resource);
            b.Services.AddAuthorization();
        }, a =>
        {
            a.UseAuthentication();
            a.UseAuthorization();
            a.MapPost("/orders", async (HttpContext c) =>
            {
                using var reader = new StreamReader(c.Request.Body);
                return await reader.ReadToEndAsync(c.RequestAborted);
            }).RequireAuthorization();
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Post, "/orders")
        {
            Content = new StringContent("{\"a\":1}", System.Text.Encoding.UTF8, "application/json"),
        };
        request.Headers.TryAddWithoutValidation("authorization",
            $"Bearer {await issuer.TokenAsync(new() { ["aud"] = "https://api.example.com" })}");
        using var answer = await client.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal("{\"a\":1}", await answer.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task AnExceptionReachesTheErrorHandler()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(auth), a =>
        {
            a.UseExceptionHandler(errors => errors.Run(c =>
                c.Response.WriteAsync($"caught {c.Features.Get<IExceptionHandlerFeature>()!.Error.Message}")));
            a.UseZitadel();
            a.MapGet("/broken", () => Task.FromException<string>(new InvalidOperationException("secret")));
        });
        await using var _ = app;
        using var response = await client.GetAsync("/broken", TestContext.Current.CancellationToken);
        Assert.Equal("caught secret", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    private static async Task OneCallerAsync(Func<ZitadelAuth, ZitadelAuth, HttpClient, Func<string, HttpRequestMessage>, Task> check)
    {
        var issuer = new ZitadelFakeIssuer();
        var first = new ZitadelAuth(issuer.Config(), issuer.Options());
        var second = new ZitadelAuth(issuer.Config() with { Secrets = [ZitadelSecret.From(new string('z', 32))] }, issuer.Options());
        var api = ZitadelResourceUrl.From("https://api.example.com");
        var saved = await first.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var token = await issuer.TokenAsync(new() { ["sub"] = "bob", ["aud"] = "https://api.example.com" });
        var (app, client) = await StartAsync(b => b.Services.AddZitadelAuth(first), a =>
        {
            a.MapGet("/guards", () => "ran").RequireZitadel(first.Resource(api).Guard())
                .RequireZitadel(second.Resource(api).Guard()).RequireZitadel(first.Guards.Login());
            a.UseWhen(c => c.Request.Path == "/token", branch => branch.UseZitadel());
            a.MapGet("/token", () => "ran").RequireZitadel(second.Resource(api).Guard());
        });
        await using var _ = app;
        await check(first, second, client, path =>
        {
            var request = new HttpRequestMessage(HttpMethod.Get, path);
            request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", saved.Select(c => c.Split(';')[0])));
            request.Headers.TryAddWithoutValidation("authorization", $"Bearer {token}");
            return request;
        });
    }

    private static async Task<(HttpStatusCode Status, string Body)> TokenNextToSessionAsync(bool stacked)
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var resource = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"));
        var saved = await auth.Sessions.SaveAsync(ZitadelFakes.User(issuer.Clock), TestContext.Current.CancellationToken);
        var (app, client) = await StartAsync(b =>
        {
            b.Services.AddZitadelAuth(auth);
            b.Services.AddAuthentication(ZitadelAuthenticationHandler.Scheme).AddZitadel(resource);
            b.Services.AddAuthorization();
        }, a =>
        {
            a.UseAuthentication();
            a.UseZitadel();
            a.UseAuthorization();
            var route = a.MapGet("/orders", (HttpContext c) => c.GetZitadelPrincipal()!.Id.Value).RequireAuthorization();
            if (stacked) route.RequireZitadel(auth.Guards.Login());
        });
        await using var _ = app;
        var request = new HttpRequestMessage(HttpMethod.Get, "/orders");
        request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", saved.Select(c => c.Split(';')[0])));
        request.Headers.TryAddWithoutValidation("authorization",
            $"Bearer {await issuer.TokenAsync(new() { ["sub"] = "bob", ["aud"] = "https://api.example.com" })}");
        using var response = await client.SendAsync(request);
        return (response.StatusCode, await response.Content.ReadAsStringAsync());
    }

    [Fact]
    public async Task TheMcpEndpointStandsInFrontOfARoute()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var server = new FakeMcpServer();
        server.Tools.Add(("open", new System.Text.Json.Nodes.JsonObject { ["com.zitadel/access"] = new System.Text.Json.Nodes.JsonObject { ["public"] = true } }));
        string? url = null;
        var builder = WebApplication.CreateBuilder();
        var port = Free();
        builder.WebHost.UseUrls($"http://127.0.0.1:{port}");
        url = $"http://127.0.0.1:{port}/mcp";
        await using var app = builder.Build();
        app.UseZitadelMcp("/mcp", handler => new ZitadelMcpEndpoint(auth, handler, new() { ResourceUrl = ZitadelResourceUrl.From(url) }));
        app.MapPost("/mcp", async (HttpContext context) =>
        {
            var request = new HttpRequestMessage(HttpMethod.Post, url)
            {
                Content = new StringContent(await new StreamReader(context.Request.Body).ReadToEndAsync()),
            };
            using var answer = await server.HandleAsync(request, context.RequestAborted);
            context.Response.ContentType = "application/json";
            await context.Response.WriteAsync(await answer.Content.ReadAsStringAsync());
        });
        await app.StartAsync();
        using var client = new HttpClient();
        using var listed = await client.PostAsync(url, new StringContent("""{"jsonrpc":"2.0","id":1,"method":"tools/list"}""", null, "application/json"));
        Assert.Equal(HttpStatusCode.OK, listed.StatusCode);
        Assert.Contains("open", await listed.Content.ReadAsStringAsync());
        using var refused = await client.PostAsync(url, new StringContent("""{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"other"}}""", null, "application/json"));
        Assert.Equal(HttpStatusCode.Unauthorized, refused.StatusCode);
        foreach (var other in new[] { $"{url}/", url.Replace("/mcp", "/MCP/", StringComparison.Ordinal), $"{url}/message" })
        {
            using var same = await client.PostAsync(other, new StringContent("""{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"other"}}""", null, "application/json"));
            Assert.Equal(HttpStatusCode.Unauthorized, same.StatusCode);
        }
    }

    [Fact]
    public async Task TheClientAndTheServerOfTheMcpSdkWorkThroughTheEndpoint()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Warn = e => Console.WriteLine($"WARN {e}") });
        var url = $"http://127.0.0.1:{Free()}/mcp";
        var builder = WebApplication.CreateBuilder();
        builder.WebHost.UseUrls(url[..^4]);
        builder.Services.AddMcpServer().WithHttpTransport().WithTools(
        [
            McpServerTool.Create((System.Security.Claims.ClaimsPrincipal user) => user.FindFirst("sub")!.Value, new() { Name = "whoami" }),
        ]);
        await using var app = builder.Build();
        app.UseZitadelMcp("/mcp", handler => new ZitadelMcpEndpoint(auth, handler, new() { ResourceUrl = ZitadelResourceUrl.From(url) }));
        app.MapMcp("/mcp");
        await app.StartAsync(TestContext.Current.CancellationToken);

        using var http = new HttpClient();
        http.DefaultRequestHeaders.Add("authorization", $"Bearer {await issuer.TokenAsync(new() { ["aud"] = url })}");
        await using var client = await McpClient.CreateAsync(
            new HttpClientTransport(new() { Endpoint = new Uri(url), TransportMode = HttpTransportMode.StreamableHttp }, http),
            cancellationToken: TestContext.Current.CancellationToken);
        var result = await client.CallToolAsync("whoami", cancellationToken: TestContext.Current.CancellationToken);
        Assert.Equal("user-1", Assert.IsType<TextContentBlock>(Assert.Single(result.Content)).Text);
    }

    [Fact]
    public void ARoleComesOnlyFromTheActiveTeam()
    {
        var roles = new Dictionary<string, IReadOnlyList<ZitadelTeamId>>
        {
            ["admin"] = [ZitadelTeamId.From("other")],
            ["viewer"] = [ZitadelTeamId.From("active")],
        };
        var principal = new ZitadelPrincipal(ZitadelPrincipalKind.User, ZitadelUserId.From("user-1"), ZitadelTeamId.From("active"), roles: roles);

        var user = principal.ToClaimsPrincipal();

        Assert.False(user.IsInRole("admin"));
        Assert.True(user.IsInRole("viewer"));
    }

    [Fact]
    public void ANoTeamHasNoRoles()
    {
        var roles = new Dictionary<string, IReadOnlyList<ZitadelTeamId>> { ["admin"] = [ZitadelTeamId.From("other")] };
        var principal = new ZitadelPrincipal(ZitadelPrincipalKind.User, ZitadelUserId.From("user-1"), roles: roles);

        var user = principal.ToClaimsPrincipal();

        Assert.Empty(user.FindAll(System.Security.Claims.ClaimTypes.Role));
    }

    private static int Free()
    {
        using var listener = new System.Net.Sockets.TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        return ((IPEndPoint)listener.LocalEndpoint).Port;
    }
}
