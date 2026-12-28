using System.Text;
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
    /// <summary>The input schema of a tool, when it declares arguments.</summary>
    public Dictionary<string, string> Schemas { get; } = [];
    /// <summary>The methods and cursors that arrived, one line each.</summary>
    public List<string> Asked { get; } = [];

    private JsonArray List(IEnumerable<(string Name, JsonNode? Meta)> entries, string key) => new([.. entries.Select(e =>
    {
        var one = new JsonObject { ["name"] = e.Name, [key] = e.Name };
        if (key == "name") one["inputSchema"] = JsonNode.Parse(Schemas.GetValueOrDefault(e.Name, """{"type":"object"}"""));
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
            Asked.Add($"{message["method"]} {message["params"]?["cursor"]}".Trim());
            var result = message["method"]?.GetValue<string>() switch
            {
                "tools/list" => new JsonObject { ["tools"] = List(Tools, "name") },
                "prompts/list" => new JsonObject { ["prompts"] = List(Prompts, "name") },
                "resources/list" => new JsonObject { ["resources"] = List(Resources, "uri") },
                "resources/templates/list" => new JsonObject { ["resourceTemplates"] = List(Templates, "uriTemplate") },
                "initialize" => new JsonObject { ["protocolVersion"] = "2025-11-25", ["capabilities"] = new JsonObject() },
                "tools/call" => new JsonObject
                {
                    ["content"] = new JsonArray(new JsonObject
                    {
                        ["type"] = "text",
                        ["text"] = $"{message["params"]?["name"]} by {ZitadelMcpEndpoint.Caller(request)?.Id.Value ?? "nobody"}",
                    }),
                },
                "prompts/get" => new JsonObject { ["messages"] = new JsonArray() },
                _ => new JsonObject(),
            };
            response = Stub.Json(new JsonObject { ["jsonrpc"] = "2.0", ["id"] = message["id"]?.DeepClone(), ["result"] = result }.ToJsonString());
        }
        if (Sessions && !request.Headers.Contains("mcp-session-id")) response.Headers.TryAddWithoutValidation("mcp-session-id", "s1");
        return response;
    }
}

/// <summary>The servers of the Node tests.</summary>
internal static class McpServers
{
    public const string Mapping = """{"evaluation":{"subject":{"type":"identity","id":"$token.sub"},"action":{"name":"refund"},"resource":{"type":"invoice","id":"1"}}}""";

    public static JsonObject Rule(ZitadelPolicy policy) => ZitadelPolicy.Create(policy);

    public static JsonObject Access(string rule) => new() { ["com.zitadel/access"] = JsonNode.Parse(rule) };

    private static JsonObject Coaz(string value) => new() { ["net.openid.authzen/coaz-mcp"] = JsonNode.Parse(value) };

    public static FakeMcpServer Tools(params string[] names)
    {
        var server = new FakeMcpServer();
        foreach (var name in names) server.Tools.Add((name, null));
        return server;
    }

    public static FakeMcpServer Todos()
    {
        var server = new FakeMcpServer();
        const string questions = """
            {"subject":{"type":"identity","id":"$token.sub"},"evaluations":[
              {"action":{"name":"refund"},"resource":{"type":"invoice","id":"$params.arguments.team_id"},"context":{"by":{"agent":"$token.?missing","sub":"$token.sub"}}},
              {"action":{"name":"audit"},"resource":{"type":"invoice","id":"$params.arguments.team_id"},"context":{"by":{"agent":"$token.?missing","sub":"$token.sub"}}}]}
            """;
        foreach (var (name, meta) in new (string, JsonObject?)[]
        {
            ("open", Rule(new() { Public = true })),
            ("plain", null),
            ("admin", Rule(new() { Roles = ["admin"] })),
            ("scoped", Rule(new() { Scopes = ["todos:delete"] })),
            ("own_team", Rule(new() { Team = new(Argument: "team_id") })),
            ("strong", Rule(new() { Login = new(Mfa: true) })),
            ("policy", Coaz("{}")),
            ("refund", Coaz(questions)),
            ("broken", Access("""{"nonsense":true}""")),
        })
        {
            server.Tools.Add((name, meta));
            server.Schemas[name] = """{"type":"object","properties":{"team_id":{"type":"string"}}}""";
        }
        server.Templates.Add(("todo://{id}", null));
        server.Resources.Add(("todo://archive", Rule(new() { Roles = ["admin"] })));
        return server;
    }

    public static FakeMcpServer Hard()
    {
        var server = new FakeMcpServer();
        var both = Coaz(Mapping);
        both["com.zitadel/access"] = new JsonObject { ["public"] = true };
        server.Tools.AddRange(
        [
            ("plain", null), ("pub", Rule(new() { Public = true })), ("mapped", Coaz(Mapping)), ("pubmapped", both),
            ("admin", Rule(new() { Roles = ["admin"] })), ("owner_team", Rule(new() { Team = new(Required: true) })),
            ("scoped", Rule(new() { Scopes = ["todos:delete"] })), ("machine", Rule(new() { Callers = [ZitadelPrincipalKind.Service] })),
        ]);
        server.Templates.AddRange(
        [
            ("note://{id}", Rule(new() { Roles = ["admin"] })), ("note://{+rest}", Rule(new() { Public = true })),
            ("https://files.example/{+path}", null),
            ("todo://{id}", Coaz("""{"evaluation":{"action":{"name":"watch"},"resource":{"type":"todo","id":"$params.uri"}}}""")),
        ]);
        server.Resources.Add(("note://hidden", Rule(new() { Public = true })));
        server.Prompts.Add(("ask", Rule(new() { Roles = ["admin"] })));
        return server;
    }

    public static FakeMcpServer Exact()
    {
        var server = new FakeMcpServer();
        server.Templates.Add(("{+uri}", Rule(new() { Public = true })));
        foreach (var uri in new[] { "https://files.example/admin", "note://files.example/admin" })
            server.Resources.Add((uri, Rule(new() { Roles = ["owner"] })));
        return server;
    }

    public static FakeMcpServer Visible()
    {
        var server = new FakeMcpServer();
        foreach (var (name, everyone) in new (string, bool?)[] { ("shown", true), ("hidden", false), ("unset", null) })
        {
            var meta = Rule(new() { Roles = ["admin"], VisibleToEveryone = everyone });
            server.Tools.Add((name, meta));
            server.Prompts.Add((name, meta));
            server.Resources.Add(($"note://{name}", meta));
            server.Templates.Add(($"{name}://{{id}}", meta));
        }
        return server;
    }

    /// <summary>A resource and a template that matches it.</summary>
    public static FakeMcpServer Overlap(bool? own, bool? template)
    {
        var server = new FakeMcpServer();
        server.Resources.Add(("note://one", Rule(new() { Roles = ["admin"], VisibleToEveryone = own })));
        server.Templates.Add(("note://{id}", Rule(new() { Roles = ["admin"], VisibleToEveryone = template })));
        return server;
    }

    public static FakeMcpServer Outgoing()
    {
        var server = new FakeMcpServer();
        server.Tools.AddRange([("plain", null), ("secret", Rule(new() { Roles = ["admin"] })), ("typed", null)]);
        server.Schemas["typed"] = """{"type":"object","properties":{"city":{"type":"object","properties":{"zip":{"type":"string"}}}}}""";
        server.Resources.Add(("note://vault", Rule(new() { Roles = ["admin"] })));
        server.Templates.Add(("note://{+path}", null));
        return server;
    }
}

internal sealed record McpAnswer(int Status, string Text, HttpResponseMessage Response)
{
    public string? Header(string name) => Response.Head(name);

    public JsonNode Json()
    {
        var data = Text.Split('\n').FirstOrDefault(l => l.StartsWith("data:", StringComparison.Ordinal));
        return JsonNode.Parse(data?[5..] ?? Text)!;
    }

    /// <summary>The sorted keys of the list in the answer.</summary>
    public string[] Names(string key = "name") =>
        [.. Json()["result"]!.AsObject().Select(p => p.Value).OfType<JsonArray>().First()
            .Select(one => one![key].Text()).Order(StringComparer.Ordinal)];
}

/// <summary>An endpoint in front of a handler, with its own issuer.</summary>
internal sealed class McpGate
{
    public const string Url = "https://mcp.example.com/mcp";

    public ZitadelFakeIssuer Issuer { get; } = new();
    public ZitadelAuth Auth { get; }
    public ZitadelMcpEndpoint Endpoint { get; }

    public McpGate(Func<HttpRequestMessage, CancellationToken, Task<HttpResponseMessage>> handler,
        Func<ZitadelMcpEndpointOptions, ZitadelMcpEndpointOptions>? change = null,
        Func<ZitadelAuthOptions, ZitadelAuthOptions>? auth = null)
    {
        var options = Issuer.Options();
        Auth = new ZitadelAuth(Issuer.Config(), auth?.Invoke(options) ?? options);
        var endpoint = new ZitadelMcpEndpointOptions
        {
            ResourceUrl = ZitadelResourceUrl.From(Url),
            Audiences = [ZitadelAudience.From(Issuer.ClientId)],
        };
        Endpoint = new(Auth, handler, change?.Invoke(endpoint) ?? endpoint);
    }

    public McpGate(FakeMcpServer server, Func<ZitadelMcpEndpointOptions, ZitadelMcpEndpointOptions>? change = null)
        : this(server.HandleAsync, change) { }

    public static JsonObject Claims(string json) => JsonNode.Parse(json)!.AsObject();

    public static JsonObject TeamAdmin => Claims("""{"urn:zitadel:iam:user:resourceowner:id":"t","urn:zitadel:iam:org:project:roles":{"admin":{"t":"x"}}}""");

    public static string Message(string method, JsonObject? parameters = null) =>
        new JsonObject { ["jsonrpc"] = "2.0", ["id"] = 1, ["method"] = method, ["params"] = parameters?.DeepClone() ?? new JsonObject() }.ToJsonString();

    public async Task<HttpRequestMessage> BuildAsync(HttpMethod method, string? body, JsonObject? claims,
        (string, string)[]? headers = null, string url = Url)
    {
        var request = new HttpRequestMessage(method, url);
        if (body is not null) request.Content = new StringContent(body, Encoding.UTF8, "application/json");
        request.Headers.TryAddWithoutValidation("accept", "application/json, text/event-stream");
        if (claims is not null) request.Headers.TryAddWithoutValidation("authorization", $"Bearer {await Issuer.TokenAsync(claims)}");
        foreach (var (name, value) in headers ?? []) request.Headers.TryAddWithoutValidation(name, value);
        return request;
    }

    public async Task<McpAnswer> AnswerAsync(HttpRequestMessage request)
    {
        var response = await Endpoint.HandleAsync(request, TestContext.Current.CancellationToken);
        return new((int)response.StatusCode, await response.Content.ReadAsStringAsync(), response);
    }

    public async Task<McpAnswer> SendAsync(HttpMethod method, string? body = null, JsonObject? claims = null,
        (string, string)[]? headers = null, string url = Url) =>
        await AnswerAsync(await BuildAsync(method, body, claims, headers, url));

    public Task<McpAnswer> PostAsync(string body, JsonObject? claims = null, (string, string)[]? headers = null) =>
        SendAsync(HttpMethod.Post, body, claims, headers);

    public Task<McpAnswer> RequestAsync(string method, JsonObject? parameters = null, JsonObject? claims = null,
        (string, string)[]? headers = null) => PostAsync(Message(method, parameters), claims, headers);

    public Task<McpAnswer> CallAsync(string name, JsonObject? claims = null, JsonObject? arguments = null) =>
        RequestAsync("tools/call", new() { ["name"] = name, ["arguments"] = arguments?.DeepClone() ?? new JsonObject() }, claims);
}

/// <summary>A decision point that records what it is asked.</summary>
internal sealed class McpDecider(Func<ZitadelEvaluation, int, IReadOnlyList<ZitadelEvaluation>, bool>? allow = null) : IZitadelCoazEvaluator
{
    public List<ZitadelEvaluation> Asked { get; } = [];

    public Task<IReadOnlyList<ZitadelAnswer>> EvaluateAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default)
    {
        Asked.AddRange(questions);
        return Task.FromResult<IReadOnlyList<ZitadelAnswer>>(
            [.. questions.Select((q, at) => new ZitadelAnswer(allow?.Invoke(q, at, questions) ?? true))]);
    }
}
