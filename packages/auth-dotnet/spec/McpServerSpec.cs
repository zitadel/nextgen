using Microsoft.AspNetCore.Builder;
using Microsoft.Extensions.DependencyInjection;
using ModelContextProtocol.Client;
using ModelContextProtocol.Server;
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
                McpServerTool.Create(() => "done", new() { Name = "add" }),
                McpServerTool.Create(() => "done", new() { Name = "wipe", Meta = ZitadelPolicy.RequireRoles(["owner"]) }),
            ]),
        before: (web, auth, url) => web.UseZitadelMcp("/mcp", server => new ZitadelMcpEndpoint(auth, server, new()
        {
            ResourceUrl = ZitadelResourceUrl.From(url + "/mcp"),
            Audiences = [ZitadelAudience.From(App.Api)],
            Callers = [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service],
        })),
        map: (web, _, _) => web.MapMcp("/mcp"));

    internal static async Task CallAsync(HttpClient client, string address, string tool = "list")
    {
        await using var transport = new HttpClientTransport(new() { Endpoint = new Uri(address), TransportMode = HttpTransportMode.StreamableHttp }, client);
        await using var session = await McpClient.CreateAsync(transport);
        await session.CallToolAsync(tool);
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

    [Fact]
    public async Task AServiceCallsAToolThatNeedsNoRole()
    {
        await using var app = await ServeAsync();
        using var client = new HttpClient();
        client.DefaultRequestHeaders.TryAddWithoutValidation("authorization", $"Bearer {(await ServiceToken(app)).Reveal()}");
        await CallAsync(client, app.Url + "/mcp", "add");
    }

    [Fact]
    public async Task AServiceIsRefusedAToolThatNeedsARoleItLacks()
    {
        await using var app = await ServeAsync();
        using var client = new HttpClient();
        client.DefaultRequestHeaders.TryAddWithoutValidation("authorization", $"Bearer {(await ServiceToken(app)).Reveal()}");
        await Assert.ThrowsAnyAsync<Exception>(() => CallAsync(client, app.Url + "/mcp", "wipe"));
    }

    [Fact]
    public async Task AnMcpServerRefusesACallWithoutAToken()
    {
        await using var app = await ServeAsync();
        using var client = new HttpClient();
        await Assert.ThrowsAnyAsync<Exception>(() => CallAsync(client, app.Url + "/mcp"));
    }
}
