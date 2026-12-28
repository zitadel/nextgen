using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class EndpointTest
{
    private const string Url = "https://mcp.example.com/mcp";

    private sealed class Gate(FakeMcpServer server, Func<ZitadelMcpEndpointOptions, ZitadelMcpEndpointOptions>? change = null,
        string resource = Url, bool clientAudience = false)
    {
        private ZitadelFakeIssuer? _issuer;
        private ZitadelMcpEndpoint? _endpoint;

        public ZitadelMcpEndpoint Endpoint
        {
            get
            {
                if (_endpoint is not null) return _endpoint;
                _issuer = new ZitadelFakeIssuer();
                var auth = new ZitadelAuth(_issuer.Config(), _issuer.Options());
                var options = new ZitadelMcpEndpointOptions { ResourceUrl = ZitadelResourceUrl.From(resource) };
                if (clientAudience) options = options with { Audiences = [ZitadelAudience.From(_issuer.ClientId)] };
                return _endpoint = new(auth, server.HandleAsync, change?.Invoke(options) ?? options);
            }
        }

        public async Task<string> TokenAsync(string name, JsonNode caller)
        {
            _ = Endpoint;
            var team = caller["team"].Text();
            var claims = new JsonObject
            {
                ["sub"] = name,
                ["scope"] = string.Join(' ', caller["scopes"].Texts()),
                ["urn:zitadel:iam:user:resourceowner:id"] = team,
                ["urn:zitadel:iam:org:project:roles"] = new JsonObject(caller["roles"].Texts()
                    .Select(r => KeyValuePair.Create(r, (JsonNode?)new JsonObject { [team] = "x" }))),
                ["amr"] = caller["mfa"]?.GetValue<bool>() == true ? new JsonArray("pwd", "mfa") : new JsonArray("pwd"),
                ["auth_time"] = _issuer!.Clock.Now().ToUnixTimeSeconds(),
            };
            if (!clientAudience) claims["aud"] = new JsonArray(resource);
            return await _issuer.TokenAsync(claims);
        }

        public async Task<(int Status, string Text)> SendAsync(string? token, byte[]? body, HttpMethod? method = null,
            (string, string)[]? headers = null)
        {
            var request = new HttpRequestMessage(method ?? HttpMethod.Post, resource);
            if (body is not null)
            {
                request.Content = new ByteArrayContent(body);
                request.Content.Headers.TryAddWithoutValidation("content-type", "application/json");
            }
            request.Headers.TryAddWithoutValidation("accept", "application/json, text/event-stream");
            if (token is not null) request.Headers.TryAddWithoutValidation("authorization", $"Bearer {token}");
            foreach (var (name, value) in headers ?? []) request.Headers.TryAddWithoutValidation(name, value);
            var response = await Endpoint.HandleAsync(request, TestContext.Current.CancellationToken);
            var challenge = response.Headers.NonValidated.TryGetValues("www-authenticate", out var found) ? string.Join(", ", found.ToArray()) : "";
            var text = method == HttpMethod.Get && response.IsSuccessStatusCode ? "" : await response.Content.ReadAsStringAsync();
            return ((int)response.StatusCode, text + challenge);
        }
    }

    private static byte[] Message(string method, JsonObject? parameters = null) => Encoding.UTF8.GetBytes(
        new JsonObject { ["jsonrpc"] = "2.0", ["id"] = 1, ["method"] = method, ["params"] = parameters ?? [] }.ToJsonString());

    private static JsonNode? Access(JsonNode? rule) => new JsonObject { ["com.zitadel/access"] = rule?.DeepClone() };

    private static FakeMcpServer Plain(JsonObject file)
    {
        var server = new FakeMcpServer();
        foreach (var (name, rule) in file["rules"]!.AsObject()) server.Tools.Add((name, rule is null ? null : Access(rule)));
        var malformed = file["malformedRules"]!.AsArray();
        for (var index = 0; index < malformed.Count; index++) server.Tools.Add(($"malformed{index}", Access(malformed[index])));
        foreach (var (uri, rule) in file["resources"]!.AsObject()) server.Resources.Add((uri, rule is null ? null : Access(rule)));
        foreach (var (name, rule) in file["prompts"]!.AsObject()) server.Prompts.Add((name, rule is null ? null : Access(rule)));
        foreach (var (uri, rule) in file["resourceTemplates"]!.AsObject())
            server.Templates.Add((uri, rule is null || rule.AsObject().Count == 0 ? null : Access(rule)));
        return server;
    }

    public static TheoryData<int, string> McpCases => Vectors.Rows("mcp", "cases");

    [Theory, MemberData(nameof(McpCases))]
    public async Task MCPVectors(int index, string name)
    {
        var file = Vectors.Load("mcp");
        var one = file["cases"]![index]!;
        var gate = new Gate(Plain(file));
        var body = one["requestBase64"] is { } encoded ? Convert.FromBase64String(encoded.Text())
            : Encoding.UTF8.GetBytes(one["request"]?.Text() ?? one["body"]!.ToJsonString());
        var caller = one["caller"]?.GetValue<string>();
        var token = caller is null ? null : await gate.TokenAsync(caller, file["callers"]![caller]!);
        var (status, text) = await gate.SendAsync(token, body);
        Assert.True(one["status"]!.GetValue<int>() == status, $"{name}: {status} {text}");
        Assert.Contains(one["contains"]?.Text() ?? "", text);
        Ran.Case("mcp", "cases", index);
    }

    [Fact]
    public async Task MCPVectorsAnswerABrokenRuleWith500()
    {
        var file = Vectors.Load("mcp");
        for (var index = 0; index < file["malformedRules"]!.AsArray().Count; index++)
        {
            var gate = new Gate(Plain(file));
            var (status, _) = await gate.SendAsync(await gate.TokenAsync("boss", file["callers"]!["boss"]!),
                Message("tools/call", new() { ["name"] = $"malformed{index}", ["arguments"] = new JsonObject() }));
            Assert.True(status == 500, $"malformed{index}: {status}");
        }
        Ran.All("mcp", "malformedRules");
    }

    private static FakeMcpServer Entries(JsonObject file)
    {
        var server = new FakeMcpServer();
        foreach (var (name, rule) in file["visibility"]!["entries"]!.AsObject()) server.Tools.Add((name, rule is null ? null : Access(rule)));
        return server;
    }

    private static List<string> Listed(string text) =>
        [.. JsonNode.Parse(text)!["result"]!["tools"]!.AsArray().Select(t => t!["name"].Text()).Order(StringComparer.Ordinal)];

    private static async Task<string?> Token(Gate gate, JsonObject file, JsonNode? caller) =>
        caller?.GetValue<string>() is { } name ? await gate.TokenAsync(name, file["callers"]![name]!) : null;

    [Fact]
    public async Task SharedVisibilityVectors()
    {
        var file = Vectors.Load("mcp_gate");
        foreach (var one in file["visibility"]!["lists"]!.AsArray())
        {
            var shown = one!["visibleToEveryone"]!.GetValue<bool>();
            var gate = new Gate(Entries(file), o => o with { VisibleToEveryone = shown }, clientAudience: true);
            var (status, text) = await gate.SendAsync(await Token(gate, file, one["caller"]), Message("tools/list"));
            Assert.Equal(200, status);
            Assert.Equal(one["names"].Texts(), Listed(text));
        }
        foreach (var one in file["visibility"]!["calls"]!.AsArray())
        {
            var gate = new Gate(Entries(file), o => o with { VisibleToEveryone = true }, clientAudience: true);
            var (status, _) = await gate.SendAsync(await Token(gate, file, one!["caller"]),
                Message("tools/call", new() { ["name"] = one["tool"]!.DeepClone() }));
            Assert.True(one["status"]!.GetValue<int>() == status, $"{one.ToJsonString()}: {status}");
        }
        Ran.All("mcp_gate", "visibility.lists");
        Ran.All("mcp_gate", "visibility.calls");
    }

    [Fact]
    public async Task SharedMalformedVisibilityIsRefused()
    {
        var file = Vectors.Load("mcp_gate");
        foreach (var value in file["visibility"]!["malformed"]!.AsArray())
        {
            var server = new FakeMcpServer();
            server.Tools.Add(("broken", Access(value)));
            var gate = new Gate(server, clientAudience: true);
            var (status, _) = await gate.SendAsync(await gate.TokenAsync("ada", file["callers"]!["ada"]!),
                Message("tools/call", new() { ["name"] = "broken" }));
            Assert.True(status == 500, $"{value?.ToJsonString()}: {status}");
        }
        Ran.All("mcp_gate", "visibility.malformed");
    }

    private sealed class Counting : IZitadelCoazEvaluator
    {
        public int Asked { get; private set; }
        public Task<IReadOnlyList<ZitadelAnswer>> EvaluateAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default)
        {
            Asked += questions.Count;
            return Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(_ => new ZitadelAnswer(true))]);
        }
    }

    [Fact]
    public async Task SharedPolicyVisibilityVectors()
    {
        var file = Vectors.Load("mcp_gate");
        var policy = file["policy"]!;
        FakeMcpServer Made()
        {
            var server = new FakeMcpServer();
            foreach (var (name, entry) in policy["entries"]!.AsObject())
            {
                var meta = entry!["mapped"]?.GetValue<bool>() == true
                    ? ZitadelPolicy.Create(new() { Coaz = [new("use", new("entry", name))] }) : [];
                if (entry["rule"] is { } rule) meta["com.zitadel/access"] = rule.DeepClone();
                server.Tools.Add((name, meta));
            }
            return server;
        }
        foreach (var one in policy["anonymousLists"]!.AsArray())
        {
            var decider = new Counting();
            var shown = one!["visibleToEveryone"]!.GetValue<bool>();
            var gate = new Gate(Made(), o => o with { Decider = decider, VisibleToEveryone = shown }, clientAudience: true);
            var (_, text) = await gate.SendAsync(null, Message("tools/list"));
            Assert.Equal(one["names"].Texts().Order(StringComparer.Ordinal), Listed(text));
            foreach (var call in policy["anonymousCalls"]!.AsArray())
            {
                var (status, _) = await gate.SendAsync(null, Message("tools/call", new() { ["name"] = call!["name"]!.DeepClone() }));
                Assert.True(call["status"]!.GetValue<int>() == status, $"{call["name"]}: {status}");
            }
            Assert.Equal(0, decider.Asked);
        }
        Ran.All("mcp_gate", "policy.anonymousLists");
        Ran.All("mcp_gate", "policy.anonymousCalls");
    }

    [Fact]
    public async Task SharedSessionVectors()
    {
        var file = Vectors.Load("mcp_gate");
        foreach (var session in file["sessions"]!.AsArray())
        {
            var server = Entries(file);
            server.Sessions = true;
            var gate = new Gate(server, clientAudience: true);
            await gate.SendAsync(await Token(gate, file, session!["opener"]), Message("tools/list"));
            var statuses = new List<int>();
            foreach (var one in session["requests"]!.AsArray())
            {
                var method = one!["method"].Text();
                var parameters = method == "tools/call" ? new JsonObject { ["name"] = "plain" } : null;
                var (status, _) = await gate.SendAsync(await Token(gate, file, one["caller"]), Message(method, parameters),
                    headers: [("mcp-session-id", "s1")]);
                statuses.Add(status);
            }
            Assert.Equal(session["requests"]!.AsArray().Select(r => r!["status"]!.GetValue<int>()), statuses);
        }
        Ran.All("mcp_gate", "sessions");
    }

    [Fact]
    public async Task SharedStreamVectors()
    {
        var file = Vectors.Load("mcp_gate");
        foreach (var one in file["streams"]!.AsArray())
        {
            var server = Entries(file);
            server.Sessions = true;
            var gate = new Gate(server, clientAudience: true);
            await gate.SendAsync(await Token(gate, file, one!["opener"]), Message("tools/list"));
            var (status, _) = await gate.SendAsync(await Token(gate, file, one["caller"]), null,
                new HttpMethod(one["method"].Text()), [("mcp-session-id", "s1")]);
            Assert.True(one["status"]!.GetValue<int>() == status, $"{one.ToJsonString()}: {status}");
        }
        Ran.All("mcp_gate", "streams");
    }

    [Fact]
    public async Task SharedURIVectors()
    {
        var file = Vectors.Load("mcp_gate");
        var uris = file["uris"]!;
        var server = new FakeMcpServer();
        foreach (var (uri, rule) in uris["resources"]!.AsObject()) server.Resources.Add((uri, rule is null ? null : Access(rule)));
        foreach (var template in uris["templates"].Texts()) server.Templates.Add((template, null));
        var gate = new Gate(server, clientAudience: true);
        var failed = new List<string>();
        foreach (var one in uris["cases"]!.AsArray())
        {
            var (status, _) = await gate.SendAsync(await Token(gate, file, one!["caller"]),
                Message("resources/read", new() { ["uri"] = one["uri"]!.DeepClone() }));
            if (one["status"]!.GetValue<int>() != status) failed.Add($"{one["uri"]}: {status}");
        }
        Assert.Empty(failed);
        Ran.All("mcp_gate", "uris.cases");
        // The SDK routes the scheme in any case.
        Assert.True(Addresses.Template("note://{id}")("NOTE://1"));
    }

    [Fact]
    public async Task SharedAddressVectors()
    {
        var file = Vectors.Load("mcp_gate");
        foreach (var one in file["addresses"]!.AsArray())
        {
            var resource = one!["resource"].Text();
            var allowed = one["allowed"].Texts();
            var gate = new Gate(Entries(file), o => o with { Origins = allowed }, resource, clientAudience: true);
            var (status, _) = await gate.SendAsync(null, null, HttpMethod.Options,
                [("host", one["host"].Text()), ("origin", one["origin"].Text()), ("access-control-request-method", "POST")]);
            Assert.True(one["status"]!.GetValue<int>() == status, $"{one.ToJsonString()}: {status}");
        }
        Ran.All("mcp_gate", "addresses");
    }

    [Fact]
    public async Task SharedNoAnonymousListingVectors()
    {
        var file = Vectors.Load("mcp_gate");
        var want = file["noAnonymousListing"]!;
        var gate = new Gate(Entries(file), o => o with { AnonymousListing = false }, clientAudience: true);
        var (status, _) = await gate.SendAsync(null, Message(want["method"].Text()));
        Assert.Equal(want["status"]!.GetValue<int>(), status);
    }
}
