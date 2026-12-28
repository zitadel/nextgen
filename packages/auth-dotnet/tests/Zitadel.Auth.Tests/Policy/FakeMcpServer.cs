using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

/// <summary>Answers the MCP methods that the endpoint needs, from a table of entries with their _meta.</summary>
internal sealed class FakeMcpServer
{
    public List<(string Name, JsonNode? Meta)> Tools { get; } = [];
    public List<(string Name, JsonNode? Meta)> Prompts { get; } = [];
    public List<(string Name, JsonNode? Meta)> Resources { get; } = [];
    public List<(string Name, JsonNode? Meta)> Templates { get; } = [];
    public bool Sessions { get; set; }

    private static JsonArray List(IEnumerable<(string Name, JsonNode? Meta)> entries, string key) => new([.. entries.Select(e =>
    {
        var one = new JsonObject { ["name"] = e.Name, [key] = e.Name };
        if (key == "name") one["inputSchema"] = new JsonObject { ["type"] = "object" };
        if (e.Meta is not null) one["_meta"] = e.Meta.DeepClone();
        return (JsonNode)one;
    })]);

    public async Task<HttpResponseMessage> HandleAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        HttpResponseMessage response;
        if (request.Method == HttpMethod.Get)
            response = new() { Content = new StringContent("", null, "text/event-stream") };
        else if (request.Method == HttpMethod.Delete)
            response = new(System.Net.HttpStatusCode.NoContent);
        else
        {
            var message = JsonNode.Parse(await request.Content!.ReadAsStringAsync(cancellationToken))!.AsObject();
            var result = message["method"]?.GetValue<string>() switch
            {
                "tools/list" => new JsonObject { ["tools"] = List(Tools, "name") },
                "prompts/list" => new JsonObject { ["prompts"] = List(Prompts, "name") },
                "resources/list" => new JsonObject { ["resources"] = List(Resources, "uri") },
                "resources/templates/list" => new JsonObject { ["resourceTemplates"] = List(Templates, "uriTemplate") },
                "initialize" => new JsonObject { ["protocolVersion"] = "2025-11-25", ["capabilities"] = new JsonObject() },
                _ => new JsonObject(),
            };
            response = Stub.Json(new JsonObject { ["jsonrpc"] = "2.0", ["id"] = message["id"]?.DeepClone(), ["result"] = result }.ToJsonString());
        }
        if (Sessions && !request.Headers.Contains("mcp-session-id")) response.Headers.TryAddWithoutValidation("mcp-session-id", "s1");
        return response;
    }
}
