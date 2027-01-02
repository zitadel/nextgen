using System.Net;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Mcp;

public sealed record ZitadelServerCard(string Name, string Version, string Description)
{
    public string? Title { get; init; }
    public Uri? WebsiteUrl { get; init; }
    public IReadOnlyDictionary<string, string>? Repository { get; init; }
    public IReadOnlyList<IReadOnlyDictionary<string, string>>? Icons { get; init; }
}

/// <summary>The discovery documents of an MCP server.</summary>
public static class ZitadelServerCards
{
    public static readonly IReadOnlyList<string> ProtocolVersions = ["2026-07-28", "2025-11-25", "2025-06-18"];

    private static Func<HttpRequestMessage, HttpResponseMessage> Document(JsonNode value, string type)
    {
        var body = value.ToJsonString();
        return request =>
        {
            if (request.Method != HttpMethod.Get && request.Method != HttpMethod.Head)
            {
                var refused = new HttpResponseMessage(HttpStatusCode.MethodNotAllowed) { Content = new ByteArrayContent([]) };
                refused.Content.Headers.TryAddWithoutValidation("allow", "GET, HEAD");
                return refused;
            }
            var response = new HttpResponseMessage { Content = new ByteArrayContent(request.Method == HttpMethod.Head ? [] : System.Text.Encoding.UTF8.GetBytes(body)) };
            response.Content.Headers.TryAddWithoutValidation("content-type", type);
            response.Headers.TryAddWithoutValidation("access-control-allow-origin", "*");
            response.Headers.TryAddWithoutValidation("cache-control", "public, max-age=3600");
            return response;
        };
    }

    public static Func<HttpRequestMessage, HttpResponseMessage> ServerCard(string url, ZitadelServerCard card)
    {
        if (string.IsNullOrEmpty(card.Name) || string.IsNullOrEmpty(card.Version) || string.IsNullOrEmpty(card.Description))
            throw ZitadelAuthException.Config("serverCard");
        static JsonObject Map(IReadOnlyDictionary<string, string> values) => new(values.Select(v => KeyValuePair.Create(v.Key, (JsonNode?)v.Value)));
        var value = new JsonObject { ["name"] = card.Name, ["version"] = card.Version, ["description"] = card.Description };
        if (card.Title is not null) value["title"] = card.Title;
        if (card.WebsiteUrl is not null) value["websiteUrl"] = card.WebsiteUrl.AbsoluteUri;
        if (card.Repository is not null) value["repository"] = Map(card.Repository);
        if (card.Icons is not null) value["icons"] = new JsonArray([.. card.Icons.Select(i => (JsonNode)Map(i))]);
        value["remotes"] = new JsonArray(new JsonObject
        {
            ["type"] = "streamable-http",
            ["url"] = url,
            ["supportedProtocolVersions"] = new JsonArray([.. ProtocolVersions.Select(v => (JsonNode)v)]),
        });
        return Document(value, "application/json");
    }

    public static Func<HttpRequestMessage, HttpResponseMessage> AiCatalog(IReadOnlyList<Uri> cards) => Document(new JsonObject
    {
        ["specVersion"] = "1.0",
        ["entries"] = new JsonArray([.. cards.Select(c => (JsonNode)new JsonObject
        {
            ["identifier"] = c.AbsoluteUri,
            ["mediaType"] = "application/mcp-server-card+json",
            ["url"] = c.AbsoluteUri,
        })]),
    }, "application/ai-catalog+json");
}
