using System.IO.Pipelines;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace Zitadel.Auth.Mcp;

internal sealed record Entry(Func<string, bool> Match, JsonObject? Meta, string? Address, IReadOnlyList<string> Names);

internal sealed record Rules(List<Entry> Tools, List<Entry> Prompts, List<Entry> Resources)
{
    public List<Entry> List(string name) => name switch { "tools" => Tools, "prompts" => Prompts, _ => Resources };
}

internal sealed record RpcContext(string Session, string? Version);

internal sealed record Asked(Listing? Listing, ZitadelPrincipal? Principal, string? Token, RpcContext? Context, JsonNode? Id);

internal interface IListSource
{
    IZitadelCoazEvaluator? Coaz { get; }
    bool VisibleToEveryone { get; }
    void Changed();
    Task<Rules> LoadAsync(Asked asked, CancellationToken cancellationToken);
    Task<JsonObject> CallAsync(string method, JsonObject parameters, Asked asked, CancellationToken cancellationToken);
    bool MayCall(JsonObject? meta, ZitadelPrincipal? principal, string list);
    IReadOnlyList<ZitadelEvaluation>? QuestionsOf(ZitadelPrincipal principal, JsonObject message, IReadOnlyList<JsonNode> mappings);
    void Warn(Exception error);
}

/// <summary>Removes from lists what the caller may not use.</summary>
internal sealed partial class ListFilter(IListSource endpoint)
{
    public const int MaxPages = 100;

    [GeneratedRegex(@"^notifications/(tools|prompts|resources)/list_changed\z")]
    private static partial Regex ListChanged();

    public async Task<HttpResponseMessage> FilteredAsync(HttpResponseMessage response, Asked asked, CancellationToken cancellationToken)
    {
        if (!response.IsSuccessStatusCode || response.Content is null) return response;
        var type = response.Content.Headers.ContentType?.MediaType?.Trim().ToLowerInvariant();
        if (type == "text/event-stream")
        {
            var source = await response.Content.ReadAsStreamAsync(cancellationToken).ConfigureAwait(false);
            return Replace(response, new EventContent(source, text => EventAsync(text, asked, cancellationToken)), "text/event-stream");
        }
        if (type != "application/json")
            return asked.Listing is null ? response : ZitadelCoaz.Error(asked.Id, -32603);
        var body = await response.Content.ReadAsStringAsync(cancellationToken).ConfigureAwait(false);
        var filtered = await MessageAsync(body, asked, body, cancellationToken).ConfigureAwait(false) ?? body;
        return Replace(response, new ByteArrayContent(Encoding.UTF8.GetBytes(filtered)), "application/json");
    }

    private static HttpResponseMessage Replace(HttpResponseMessage response, HttpContent content, string type)
    {
        var next = new HttpResponseMessage(response.StatusCode) { Content = content };
        foreach (var header in response.Headers.NonValidated) next.Headers.TryAddWithoutValidation(header.Key, header.Value);
        content.Headers.TryAddWithoutValidation("content-type", type);
        return next;
    }

    private async Task<string> EventAsync(string text, Asked asked, CancellationToken cancellationToken)
    {
        static bool IsData(string line) => line == "data" || line.StartsWith("data:", StringComparison.Ordinal);
        var lines = text.Split('\n');
        var data = string.Join('\n', lines.Where(IsData).Select(l => l.Length > 5 ? (l[5] == ' ' ? l[6..] : l[5..]) : ""));
        if (data.Trim().Length == 0) return text;
        var result = await MessageAsync(data, asked, null, cancellationToken).ConfigureAwait(false);
        if (result == data) return text;
        var kept = lines.Where(l => !IsData(l));
        return string.Join('\n', result is null ? kept : kept.Append($"data: {result}"));
    }

    private async Task<string?> MessageAsync(string json, Asked asked, string? unreadable, CancellationToken cancellationToken)
    {
        var id = asked.Id;
        try
        {
            JsonNode? parsed;
            try { parsed = JsonNode.Parse(json); }
            catch (JsonException) when (asked.Listing is null) { return unreadable; }
            if (parsed is JsonArray) throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
            var message = Json.Object(parsed);
            var method = Json.Text(message["method"]);
            if (method is not null && ListChanged().IsMatch(method)) endpoint.Changed();
            if (!message.ContainsKey("result") && (method is not null || message.ContainsKey("error"))) return json;
            id = message["id"] ?? id;
            var result = Json.Object(message["result"]);
            if (asked.Listing is { } wanted && result[wanted.Field] is not JsonArray) throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
            var found = Protocol.Listings.Where(l => result[l.Value.Field] is JsonArray).ToList();
            if (found.Count == 0) return json;
            var output = result.DeepClone().AsObject();
            output.Remove("nextCursor");
            if (output.ContainsKey("cacheScope")) output["cacheScope"] = "private";
            foreach (var (listMethod, listing) in found)
            {
                var rules = listing.Field == "resources" ? await endpoint.LoadAsync(asked, cancellationToken).ConfigureAwait(false) : null;
                var items = result[listing.Field]!.AsArray().ToList();
                if (found.Count == 1)
                    items.AddRange(await RestAsync(listMethod, asked, listing.Field, result["nextCursor"], cancellationToken).ConfigureAwait(false));
                var kept = new JsonArray();
                foreach (var item in items)
                {
                    var entry = Json.Object(item);
                    var name = Json.Text(entry[listing.Key]) ?? "";
                    List<JsonObject?> metas = rules is null
                        ? [entry["_meta"] as JsonObject]
                        : [.. rules.List(listing.List).Where(e => e.Match(name)).Select(e => e.Meta)];
                    var visible = IsForEveryone(metas)
                        || (metas.Count > 0
                            && metas.All(m => endpoint.MayCall(m, asked.Principal, listing.List) || IsUnguarded(m, asked.Principal))
                            && (asked.Principal is null || listing.Method is null
                                || await AllowsAsync(asked.Principal, listing.Method, name, metas, cancellationToken).ConfigureAwait(false)));
                    if (visible) kept.Add(item?.DeepClone());
                }
                output[listing.Field] = kept;
            }
            var next = message.DeepClone().AsObject();
            next["result"] = output;
            return next.ToJsonString();
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            endpoint.Warn(error);
            return await ZitadelCoaz.Error(id, -32603).Content.ReadAsStringAsync(cancellationToken).ConfigureAwait(false);
        }
    }

    private async Task<List<JsonNode?>> RestAsync(string method, Asked asked, string field, JsonNode? cursor, CancellationToken cancellationToken)
    {
        var items = new List<JsonNode?>();
        for (var page = 0; cursor is not null; page++)
        {
            if (page == MaxPages) throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
            var result = await endpoint.CallAsync(method, new JsonObject { ["cursor"] = cursor.DeepClone() }, asked, cancellationToken).ConfigureAwait(false);
            if (result[field] is not JsonArray more) throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
            items.AddRange(more);
            cursor = result["nextCursor"];
        }
        return items;
    }

    private async Task<bool> AllowsAsync(ZitadelPrincipal principal, string method, string name, List<JsonObject?> metas, CancellationToken cancellationToken)
    {
        var mappings = metas.Select(m => m?[ZitadelPolicy.CoazKey]).OfType<JsonNode>().ToList();
        if (endpoint.Coaz is not { } coaz || mappings.Any(m => m.ToJsonString().Contains("params.arguments", StringComparison.Ordinal))) return true;
        IReadOnlyList<ZitadelEvaluation>? questions;
        try
        {
            var parameters = new JsonObject { [method == "resources/read" ? "uri" : "name"] = name };
            questions = endpoint.QuestionsOf(principal, new JsonObject { ["method"] = method, ["params"] = parameters }, mappings);
        }
        catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.ConfigInvalid)
        {
            return false;
        }
        if (questions is null) return false;
        var answers = await coaz.EvaluateAsync(questions, cancellationToken).ConfigureAwait(false);
        return answers.Count == questions.Count && answers.All(a => a.Allowed);
    }

    private bool IsForEveryone(List<JsonObject?> metas)
    {
        var everyone = endpoint.VisibleToEveryone;
        if (endpoint.Coaz is null && metas.Any(m => m?.ContainsKey(ZitadelPolicy.CoazKey) == true)) return false;
        try
        {
            var rules = metas.Where(m => m?.ContainsKey(ZitadelPolicy.AccessKey) == true)
                .Select(m => ZitadelPolicy.Parse(m![ZitadelPolicy.AccessKey])).ToList();
            return rules.Count == 0 ? everyone : rules.All(r => r.VisibleToEveryone ?? everyone);
        }
        catch (ZitadelAuthException)
        {
            return false;
        }
    }

    private static bool IsUnguarded(JsonObject? meta, ZitadelPrincipal? principal) =>
        principal is null && meta?.ContainsKey(ZitadelPolicy.CoazKey) != true && meta?.ContainsKey(ZitadelPolicy.AccessKey) != true;
}

/// <summary>Server-sent events, rewritten one event at a time.</summary>
internal sealed class EventContent(Stream source, Func<string, Task<string>> rewrite) : HttpContent
{
    protected override async Task SerializeToStreamAsync(Stream stream, System.Net.TransportContext? context)
    {
        var decoder = Encoding.UTF8.GetDecoder();
        var bytes = new byte[8192];
        var chars = new char[8192 + 4];
        var buffer = "";
        async Task WriteAsync(string text)
        {
            await stream.WriteAsync(Encoding.UTF8.GetBytes(text)).ConfigureAwait(false);
            await stream.FlushAsync().ConfigureAwait(false);
        }
        static string Newlines(string text) => text.Replace("\r\n", "\n").Replace('\r', '\n');
        int read;
        while ((read = await source.ReadAsync(bytes).ConfigureAwait(false)) > 0)
        {
            buffer += new string(chars, 0, decoder.GetChars(bytes, 0, read, chars, 0));
            var held = buffer.EndsWith('\r') ? "\r" : "";
            var parts = Newlines(buffer[..^held.Length]).Split("\n\n");
            buffer = parts[^1] + held;
            foreach (var part in parts[..^1]) await WriteAsync(await rewrite(part).ConfigureAwait(false) + "\n\n").ConfigureAwait(false);
        }
        if (buffer.Length > 0) await WriteAsync(await rewrite(Newlines(buffer)).ConfigureAwait(false)).ConfigureAwait(false);
    }

    // Without this, reading the content waits for the end of a stream that stays open.
    protected override Task<Stream> CreateContentReadStreamAsync()
    {
        var pipe = new Pipe();
        _ = PumpAsync(pipe.Writer);
        return Task.FromResult(pipe.Reader.AsStream());
    }

    private async Task PumpAsync(PipeWriter writer)
    {
        try
        {
            await SerializeToStreamAsync(writer.AsStream(leaveOpen: true), null).ConfigureAwait(false);
            await writer.CompleteAsync().ConfigureAwait(false);
        }
        catch (Exception error)
        {
            // The reader gets the error.
            await writer.CompleteAsync(error).ConfigureAwait(false);
        }
    }

    protected override bool TryComputeLength(out long length)
    {
        length = 0;
        return false;
    }

    protected override void Dispose(bool disposing)
    {
        if (disposing) source.Dispose();
        base.Dispose(disposing);
    }
}
