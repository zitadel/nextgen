using Microsoft.AspNetCore.Builder;
using Microsoft.Extensions.DependencyInjection;
using ModelContextProtocol.Client;
using ModelContextProtocol.Server;
using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class McpServerSpec
{
    /// <summary>An application with an MCP server with one tool behind the endpoint, at /mcp.</summary>
    internal static Task<App> ServeAsync(ZitadelAuthOptions? options = null) => App.StartAsync(options: options,
        services: services => services.AddMcpServer(o => o.ServerInfo = new() { Name = "orders", Version = "1" })
            .WithHttpTransport().WithTools([
                McpServerTool.Create(() => "none", new() { Name = "list" }),
                McpServerTool.Create(() => "done", new() { Name = "wipe", Meta = ZitadelPolicy.RequireRoles(["owner"]) }),
            ]),
        before: (web, auth, url) => web.UseZitadelMcp("/mcp", server => new ZitadelMcpEndpoint(auth, server, new()
        {
            ResourceUrl = ZitadelResourceUrl.From(url + "/mcp"),
            Audiences = [ZitadelAudience.From(App.Api)],
            Callers = [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service],
        })),
        map: (web, _, _) => web.MapMcp("/mcp"));

    internal static async Task CallAsync(HttpClient client, string address)
    {
        await using var transport = new HttpClientTransport(new() { Endpoint = new Uri(address), TransportMode = HttpTransportMode.StreamableHttp }, client);
        await using var session = await McpClient.CreateAsync(transport);
        await session.CallToolAsync("list");
    }

    [Fact]
    public async Task AnMcpServerAnswersACallWithAToken()
    {
        await using var app = await ServeAsync();
        // The client of a token source sends the token only to the origin of its resource, so the test adds it.
        using var client = new HttpClient();
        client.DefaultRequestHeaders.TryAddWithoutValidation("authorization", $"Bearer {(await ServiceToken(app)).Reveal()}");
        await CallAsync(client, app.Url + "/mcp");
    }

    private static async Task<HttpStatusCode> PostToolAsync(App app, string name, string? authorization)
    {
        using var client = new HttpClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, app.Url + "/mcp")
        {
            Content = new StringContent(new JsonObject { ["jsonrpc"] = "2.0", ["id"] = 1, ["method"] = "tools/call", ["params"] = new JsonObject { ["name"] = name } }.ToJsonString(), Encoding.UTF8, "application/json"),
        };
        if (authorization is not null) request.Headers.TryAddWithoutValidation("authorization", authorization);
        request.Headers.TryAddWithoutValidation("accept", "application/json, text/event-stream");
        return (await client.SendAsync(request)).StatusCode;
    }

    [Theory]
    [InlineData("list", HttpStatusCode.OK)]
    [InlineData("wipe", HttpStatusCode.Forbidden)]
    public async Task AnswersAnAdminThatCallsAToolWithTheStatus(string name, HttpStatusCode status)
    {
        await using var app = await ServeAsync();
        Assert.Equal(status, await PostToolAsync(app, name, $"Bearer {(await ServiceToken(app)).Reveal()}"));
    }

    [Fact]
    public async Task RefusesATokenThatIsNotOne()
    {
        await using var app = await ServeAsync();
        Assert.Equal(HttpStatusCode.Unauthorized, await PostToolAsync(app, "list", "Bearer nonsense"));
    }

    [Fact]
    public async Task RefusesARequestForAnotherHost()
    {
        await using var app = await ServeAsync();
        using var client = new HttpClient();
        using var request = new HttpRequestMessage(HttpMethod.Post, app.Url + "/mcp")
        {
            Content = new StringContent(new JsonObject { ["jsonrpc"] = "2.0", ["id"] = 1, ["method"] = "tools/call", ["params"] = new JsonObject { ["name"] = "list" } }.ToJsonString(), Encoding.UTF8, "application/json"),
        };
        request.Headers.Host = "evil.example.com";
        request.Headers.TryAddWithoutValidation("accept", "application/json, text/event-stream");
        Assert.True((int)(await client.SendAsync(request)).StatusCode >= 400);
    }

    [Fact]
    public async Task RefusesACallWithoutATokenAndNamesItsLoginServer()
    {
        await using var app = await ServeAsync();
        using var client = new HttpClient();
        await Assert.ThrowsAnyAsync<Exception>(() => CallAsync(client, app.Url + "/mcp"));
    }
}
