using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

/// <summary>Reads the vectors that all libraries share.</summary>
internal static class Vectors
{
    public static readonly string Folder = Find();

    private static string Find()
    {
        for (var at = new DirectoryInfo(AppContext.BaseDirectory); at is not null; at = at.Parent)
        {
            var found = Path.Combine(at.FullName, "auth-testdata", "vectors");
            if (Directory.Exists(found)) return found;
        }
        throw new InvalidOperationException("auth-testdata/vectors not found");
    }

    public static JsonObject Load(string name) => JsonNode.Parse(File.ReadAllText(Path.Combine(Folder, $"{name}.json")))!.AsObject();

    /// <summary>One theory row for each entry of a list.</summary>
    public static TheoryData<int, string> Rows(string file, params string[] path)
    {
        var data = new TheoryData<int, string>();
        var list = List(file, path);
        for (var index = 0; index < list.Count; index++)
            data.Add(index, list[index] is JsonObject o && o["name"] is JsonValue name ? name.ToString() : $"case {index}");
        return data;
    }

    public static JsonArray List(string file, params string[] path)
    {
        JsonNode node = Load(file);
        foreach (var part in path) node = node[part]!;
        return node.AsArray();
    }

    public static string Text(this JsonNode? node) => node!.GetValue<string>();

    public static List<string> Texts(this JsonNode? node) => [.. node!.AsArray().Select(v => v.Text())];

    public static JsonElement Element(this JsonNode? node)
    {
        using var document = JsonDocument.Parse(node?.ToJsonString() ?? "null");
        return document.RootElement.Clone();
    }

    public static ZitadelFixedClock Clock(long seconds) => new(DateTimeOffset.FromUnixTimeSeconds(seconds));
}

/// <summary>A handler that answers with a function.</summary>
internal sealed class Stub(Func<HttpRequestMessage, Task<HttpResponseMessage>> answer) : HttpMessageHandler
{
    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken) => answer(request);

    public static HttpResponseMessage Json(string body, int status = 200) => new((System.Net.HttpStatusCode)status)
    {
        Content = new StringContent(body, System.Text.Encoding.UTF8, "application/json"),
    };
}

/// <summary>Records each shared case that passed, for the parity check.</summary>
internal static class Ran
{
    private static readonly Lock Gate = new();
    private static readonly string Record = Path.Combine(Path.GetDirectoryName(Path.GetDirectoryName(Vectors.Folder))!,
        "auth-dotnet", "test-output", "vectors.txt");

    public static void Case(string file, string section, int index)
    {
        var list = Vectors.List(file, section.Split('.'));
        var id = list[index] is JsonObject o && o["name"] is JsonValue name ? name.ToString() : index.ToString(System.Globalization.CultureInfo.InvariantCulture);
        lock (Gate)
        {
            Directory.CreateDirectory(Path.GetDirectoryName(Record)!);
            File.AppendAllText(Record, $"{file}.json#{section}/{id}\n");
        }
    }

    /// <summary>Every case of a list, after one assertion run over the whole list.</summary>
    public static void All(string file, string section)
    {
        for (var index = 0; index < Vectors.List(file, section.Split('.')).Count; index++) Case(file, section, index);
    }
}
