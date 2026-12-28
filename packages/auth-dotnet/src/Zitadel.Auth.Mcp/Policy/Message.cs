using System.Numerics;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Mcp;

internal static class Json
{
    public static JsonObject Object(JsonNode? value) => value as JsonObject ?? [];
    public static string? Text(JsonNode? value) => value is JsonValue v && v.GetValueKind() == JsonValueKind.String ? v.GetValue<string>() : null;

    public static HttpResponseMessage Response(JsonNode body) =>
        new() { Content = new StringContent(body.ToJsonString(), null, "application/json") };
}

internal sealed record Listing(string Field, string List, string Key, string? Method);

/// <summary>Reads JSON-RPC bodies so that the server cannot read them another way.</summary>
internal static class Protocol
{
    public static readonly IReadOnlySet<string> Open = new HashSet<string>(StringComparer.Ordinal)
        { "initialize", "ping", "server/discover", "tools/list", "prompts/list", "resources/list", "resources/templates/list" };

    public static readonly IReadOnlyDictionary<string, Listing> Listings = new Dictionary<string, Listing>(StringComparer.Ordinal)
    {
        ["tools/list"] = new("tools", "tools", "name", "tools/call"),
        ["prompts/list"] = new("prompts", "prompts", "name", "prompts/get"),
        ["resources/list"] = new("resources", "resources", "uri", "resources/read"),
        ["resources/templates/list"] = new("resourceTemplates", "resources", "uriTemplate", null),
    };

    private static readonly string[] ProtocolKeys = ["jsonrpc", "id", "method", "params", "name", "uri", "arguments", "ref", "type", "result", "error"];
    private const int MaxDepth = 64;
    private static readonly BigInteger Exact = BigInteger.Pow(2, 53);

    public static string Fold(string key) => key.ToUpperInvariant().ToLowerInvariant();

    private sealed class Level(bool isObject)
    {
        public readonly HashSet<string>? Keys = isObject ? new(StringComparer.Ordinal) : null;
        public string Key = "";
    }

    /// <summary>Throws <see cref="JsonException"/> for repeated or re-cased keys and for numbers that lose digits.</summary>
    public static JsonNode? ParseStrict(byte[] body)
    {
        var text = new UTF8Encoding(false, true).GetString(body);
        var bytes = Encoding.UTF8.GetBytes(text.TrimStart('\uFEFF'));
        var reader = new Utf8JsonReader(bytes, new JsonReaderOptions { MaxDepth = MaxDepth });
        var stack = new List<Level>();
        while (reader.Read())
        {
            switch (reader.TokenType)
            {
                case JsonTokenType.StartObject or JsonTokenType.StartArray:
                    stack.Add(new(reader.TokenType == JsonTokenType.StartObject));
                    break;
                case JsonTokenType.EndObject or JsonTokenType.EndArray:
                    stack.RemoveAt(stack.Count - 1);
                    break;
                case JsonTokenType.Number:
                    var number = Encoding.UTF8.GetString(reader.ValueSpan);
                    if (stack.Any(l => l.Key == "arguments") && BigInteger.TryParse(number, out var whole) && BigInteger.Abs(whole) > Exact)
                        throw new JsonException("number that loses digits");
                    break;
                case JsonTokenType.PropertyName:
                    var key = reader.GetString()!;
                    var folded = Fold(key);
                    var level = stack[^1];
                    if (!level.Keys!.Add(folded) || key.Contains('\u017f') || key.Contains('\u212a')) throw new JsonException("repeated key");
                    level.Key = key;
                    if (stack.Take(stack.Count - 1).All(l => l.Key != "arguments") && ProtocolKeys.Any(k => k != key && k == folded))
                        throw new JsonException("key in another case");
                    break;
            }
        }
        var value = JsonNode.Parse(bytes, documentOptions: new JsonDocumentOptions { MaxDepth = MaxDepth });
        CheckTypes(value);
        return value;
    }

    private static void CheckTypes(JsonNode? message)
    {
        static JsonObject Members(JsonNode? value, params string[] strings)
        {
            if (value is null) return [];
            if (value is not JsonObject o) throw new JsonException("not an object");
            foreach (var key in strings)
                if (o[key] is { } item && Json.Text(item) is null) throw new JsonException($"{key} is not a text");
            return o;
        }
        if (message is null) throw new JsonException("not a message");
        // A batch is refused by the endpoint itself.
        if (message is JsonArray) return;
        var top = Members(message, "method");
        var read = Members(top["params"], "name", "uri");
        Members(read["arguments"]);
        var named = Json.Text(top["method"]) == "completion/complete" ? Members(read["ref"], "type", "name", "uri") : read;
        var both = (Json.Text(named["name"]) ?? "") + (Json.Text(named["uri"]) ?? "");
        for (var i = 0; i < both.Length; i++)
        {
            if (both[i] == '\uFFFD') throw new JsonException("broken text");
            if (!char.IsSurrogate(both[i])) continue;
            if (!char.IsSurrogatePair(both, i)) throw new JsonException("broken text");
            i++;
        }
    }
}
