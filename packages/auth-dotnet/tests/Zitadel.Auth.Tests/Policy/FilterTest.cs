using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;
using static Zitadel.Auth.Tests.McpGate;
using static Zitadel.Auth.Tests.McpServers;

namespace Zitadel.Auth.Tests;

public class FilterTest
{
    private static JsonObject McpGateData => JsonNode.Parse("""
    {
      "callers": {
        "ada": { "team": "acme", "roles": [], "scopes": [] },
        "boss": { "team": "acme", "roles": ["admin"], "scopes": ["todos:delete"] }
      },
      "visibility": {
        "entries": {
          "open": { "public": true },
          "plain": null,
          "admin": { "roles": ["admin"] },
          "admin_shown": { "roles": ["admin"], "visibleToEveryone": true },
          "admin_hidden": { "roles": ["admin"], "visibleToEveryone": false },
          "team_shown": { "team": { "required": true }, "visibleToEveryone": true },
          "scoped": { "scopes": ["todos:delete"] },
          "plain_shown": { "visibleToEveryone": true }
        },
        "lists": [
          { "visibleToEveryone": false, "caller": null, "names": ["admin_shown", "open", "plain", "plain_shown", "team_shown"] },
          { "visibleToEveryone": false, "caller": "ada", "names": ["admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": false, "caller": "boss", "names": ["admin", "admin_hidden", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": true, "caller": null, "names": ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": true, "caller": "ada", "names": ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": true, "caller": "boss", "names": ["admin", "admin_hidden", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] }
        ],
        "calls": [
          { "caller": null, "tool": "admin_shown", "status": 401 },
          { "caller": null, "tool": "plain_shown", "status": 401 },
          { "caller": "ada", "tool": "admin_shown", "status": 403 },
          { "caller": "ada", "tool": "admin", "status": 403 },
          { "caller": "ada", "tool": "plain_shown", "status": 200 },
          { "caller": "boss", "tool": "admin_shown", "status": 200 }
        ],
        "malformed": [
          { "visibleToEveryone": "yes" },
          { "visibleToEveryone": null },
          { "public": true, "visibleToEveryone": true }
        ]
      },
      "policy": {
        "entries": {
          "open": { "rule": { "public": true } },
          "plain": {},
          "mapped": { "mapped": true },
          "public_mapped": { "rule": { "public": true }, "mapped": true },
          "mapped_shown": { "rule": { "visibleToEveryone": true }, "mapped": true },
          "admin": { "rule": { "roles": ["admin"] } },
          "admin_shown": { "rule": { "roles": ["admin"], "visibleToEveryone": true } },
          "plain_hidden": { "rule": { "visibleToEveryone": false } }
        },
        "anonymousLists": [
          { "visibleToEveryone": false, "names": ["admin_shown", "mapped_shown", "open", "plain"] },
          { "visibleToEveryone": true, "names": ["admin", "admin_shown", "mapped", "mapped_shown", "open", "plain", "public_mapped"] }
        ],
        "anonymousCalls": [
          { "name": "plain", "status": 401 },
          { "name": "mapped", "status": 401 },
          { "name": "public_mapped", "status": 401 },
          { "name": "mapped_shown", "status": 401 },
          { "name": "open", "status": 200 }
        ]
      },
      "sessions": [
        {
          "name": "the first token claims a session without one",
          "opener": null,
          "requests": [
            { "caller": null, "method": "tools/list", "status": 200 },
            { "caller": "ada", "method": "tools/call", "status": 200 },
            { "caller": "ada", "method": "tools/list", "status": 200 },
            { "caller": "boss", "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/call", "status": 401 },
            { "caller": "ada", "method": "tools/call", "status": 200 }
          ]
        },
        {
          "name": "a session opened with a token",
          "opener": "ada",
          "requests": [
            { "caller": "boss", "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/call", "status": 401 },
            { "caller": "ada", "method": "tools/list", "status": 200 }
          ]
        }
      ],
      "streams": [
        { "opener": null, "caller": null, "method": "GET", "status": 200 },
        { "opener": null, "caller": null, "method": "DELETE", "status": 204 },
        { "opener": "ada", "caller": null, "method": "GET", "status": 404 },
        { "opener": "ada", "caller": null, "method": "DELETE", "status": 404 },
        { "opener": "ada", "caller": "boss", "method": "DELETE", "status": 404 }
      ],
      "uris": {
        "resources": {
          "https://tools.example/secret": { "roles": ["admin"] },
          "note://vault/secret": { "roles": ["admin"] },
          "file:///docs/admin": { "roles": ["admin"] },
          "http://tools.example/plain": { "roles": ["admin"] },
          "https://[::1]/secret": { "roles": ["admin"] },
          "doc://list": null
        },
        "templates": ["doc://{+path}", "https://{+rest}", "http://{+rest}", "note://{+rest}", "file://{+rest}"],
        "cases": [
          { "caller": "ada", "uri": "doc://a%20b", "status": 200 },
          { "caller": "ada", "uri": "doc://a%3Ab", "status": 200 },
          { "caller": "ada", "uri": "doc://list", "status": 200 },
          { "caller": "ada", "uri": "doc://list?page=2", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example/other", "status": 200 },
          { "caller": "boss", "uri": "https://tools.example/secret", "status": 200 },
          { "caller": "ada", "uri": "https://tools.example/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example./secret", "status": 403 },
          { "caller": "ada", "uri": "https://u@tools.example/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:443/secret", "status": 403 },
          { "caller": "ada", "uri": "https://u@tools.example.:443/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:0443/secret", "status": 403 },
          { "caller": "ada", "uri": "file://u@/docs/admin", "status": 403 },
          { "caller": "ada", "uri": "https://u:pw@tools.example/secret/", "status": 403 },
          { "caller": "ada", "uri": "http://tools.example:80/plain", "status": 403 },
          { "caller": "ada", "uri": "https://[::1]:443/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:8443/secret", "status": 200 },
          { "caller": "ada", "uri": "https://tools.example.org/secret", "status": 200 },
          { "caller": "ada", "uri": "note://vault./secret", "status": 403 },
          { "caller": "ada", "uri": "note://u@vault/secret", "status": 403 },
          { "caller": "ada", "uri": "note://vault/other", "status": 200 }
        ]
      },
      "noAnonymousListing": { "method": "tools/list", "status": 401 },
      "addresses": [
        { "resource": "https://tools.example.com:443/mcp", "allowed": [], "host": "tools.example.com", "origin": "https://tools.example.com", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": [], "host": "tools.example.com:443", "origin": "https://tools.example.com:443", "status": 204 },
        { "resource": "http://localhost:80/mcp", "allowed": [], "host": "localhost", "origin": "http://localhost", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": ["https://app.example.com:443"], "host": "tools.example.com", "origin": "https://app.example.com", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": ["http://app.example.com"], "host": "tools.example.com", "origin": "http://app.example.com:80", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": ["https://app.example.com:8443"], "host": "tools.example.com", "origin": "https://app.example.com", "status": 403 },
        { "resource": "https://tools.example.com:443/mcp", "allowed": [], "host": "other.example.com", "origin": "https://tools.example.com", "status": 421 }
      ]
    }
    """)!.AsObject();

    private static readonly JsonObject User = [];

    private static JsonObject Gate(string name) => (JsonObject)McpGateData["callers"]![name]!;

    private static JsonObject? Claims(string? name)
    {
        if (name is null) return null;
        var caller = Gate(name);
        var team = caller["team"].Text();
        return new()
        {
            ["sub"] = name,
            ["urn:zitadel:iam:user:resourceowner:id"] = team,
            ["urn:zitadel:iam:org:project:roles"] = new JsonObject(caller["roles"].Texts()
                .Select(r => KeyValuePair.Create(r, (JsonNode?)new JsonObject { [team] = "x" }))),
            ["scope"] = string.Join(' ', caller["scopes"].Texts()),
        };
    }

    private static FakeMcpServer Entries()
    {
        var server = new FakeMcpServer();
        foreach (var (name, rule) in McpGateData["visibility"]!["entries"]!.AsObject())
            server.Tools.Add((name, rule is null ? null : Access(rule.ToJsonString())));
        return server;
    }

    private static HttpResponseMessage Text(string text, string type = "application/json") =>
        new() { Content = new StringContent(text, Encoding.UTF8, type) };

    /// <summary>Answers each request through the given function, after reading its message.</summary>
    private static Func<HttpRequestMessage, CancellationToken, Task<HttpResponseMessage>> Handler(
        Func<HttpRequestMessage, JsonObject, Task<HttpResponseMessage>> answer) => async (request, cancellationToken) =>
        await answer(request, request.Content is null
            ? []
            : JsonNode.Parse(await request.Content.ReadAsStringAsync(cancellationToken))!.AsObject());

    /// <summary>Answers every tool list page with the next cursor, up to <paramref name="count"/> pages.</summary>
    private static Func<HttpRequestMessage, CancellationToken, Task<HttpResponseMessage>> Pages(int count, List<string?>? seen = null) =>
        Handler((_, message) =>
        {
            var field = Protocol.Listings.TryGetValue(message["method"].Text(), out var listing) ? listing.Field : null;
            JsonObject result;
            if (field is null)
            {
                result = new() { ["tools"] = new JsonArray(new JsonObject { ["name"] = "t0" }), ["nextCursor"] = "1" };
            }
            else
            {
                var cursor = message["params"]?["cursor"]?.GetValue<string>();
                if (message["id"]!.ToJsonString() == "1") seen?.Add(cursor);
                var at = int.Parse(cursor ?? "0");
                var last = field != "tools" || at + 1 >= count;
                result = new() { [field] = field == "tools" ? new JsonArray(new JsonObject { ["name"] = $"t{at}" }) : new JsonArray() };
                if (!last) result["nextCursor"] = $"{at + 1}";
            }
            return Task.FromResult(Text(new JsonObject { ["jsonrpc"] = "2.0", ["id"] = message["id"]?.DeepClone(), ["result"] = result }.ToJsonString()));
        });

    public class SharedVisibilityVectors
    {
        public static TheoryData<int> Lists => [.. Enumerable.Range(0, McpGateData["visibility"]!["lists"]!.AsArray().Count)];
        public static TheoryData<int> Calls => [.. Enumerable.Range(0, McpGateData["visibility"]!["calls"]!.AsArray().Count)];

        [Theory, MemberData(nameof(Lists))]
        public async Task ListsWithTheGate(int index)
        {
            var one = McpGateData["visibility"]!["lists"]![index]!;
            var shown = one["visibleToEveryone"]!.GetValue<bool>();
            var gate = new McpGate(Entries(), o => o with { VisibleToEveryone = shown });
            var answer = await gate.RequestAsync("tools/list", claims: Claims(one["caller"]?.GetValue<string>()));
            Assert.Equal(200, answer.Status);
            Assert.Equal(one["names"].Texts(), answer.Names());
        }

        [Theory, MemberData(nameof(Calls))]
        public async Task AnswersACall(int index)
        {
            var one = McpGateData["visibility"]!["calls"]![index]!;
            var gate = new McpGate(Entries(), o => o with { VisibleToEveryone = true });
            var answer = await gate.RequestAsync("tools/call", new() { ["name"] = one["tool"]!.DeepClone() },
                Claims(one["caller"]?.GetValue<string>()));
            Assert.Equal(one["status"]!.GetValue<int>(), answer.Status);
        }
    }

    public class SharedMalformedVisibilityIsRefused
    {
        public static TheoryData<int> Rules => [.. Enumerable.Range(0, McpGateData["visibility"]!["malformed"]!.AsArray().Count)];

        [Theory, MemberData(nameof(Rules))]
        public async Task AnswersTheBrokenRuleWith500(int index)
        {
            var server = new FakeMcpServer();
            server.Tools.Add(("broken", Access(McpGateData["visibility"]!["malformed"]![index]!.ToJsonString())));
            var answer = await new McpGate(server).RequestAsync("tools/call", new() { ["name"] = "broken" }, Claims("ada"));
            Assert.Equal(500, answer.Status);
        }
    }

    public class ListsShowWhatTheCallerCanCall
    {
        [Fact]
        public async Task LeavesAnEntryWithABrokenRuleOutOfItsList()
        {
            var server = Hard();
            server.Tools.Add(("broken", Access("null")));
            var answer = await new McpGate(server).RequestAsync("tools/list", claims: User);
            Assert.Equal(["plain", "pub", "scoped"], answer.Names());
        }

        [Theory]
        [InlineData(false, 401)]
        [InlineData(true, 403)]
        public async Task ListsEveryToolByTheGate(bool user, int status)
        {
            var gate = new McpGate(Hard(), o => o with { VisibleToEveryone = true });
            var claims = user ? User : null;
            Assert.Equal(["admin", "machine", "owner_team", "plain", "pub", "scoped"],
                (await gate.RequestAsync("tools/list", claims: claims)).Names());
            Assert.Equal(status, (await gate.CallAsync("admin", claims)).Status);
        }

        [Fact]
        public async Task ListsNothingWithoutATokenWhenAnonymousListingIsOff()
        {
            var gate = new McpGate(Hard(), o => o with { AnonymousListing = false, VisibleToEveryone = true });
            Assert.Equal(401, (await gate.RequestAsync("tools/list")).Status);
        }

        [Theory]
        [InlineData("tools/list", "name", "shown")]
        [InlineData("prompts/list", "name", "shown")]
        [InlineData("resources/list", "uri", "note://shown")]
        [InlineData("resources/templates/list", "uriTemplate", "shown://{id}")]
        public async Task LetsOneEntryBeVisibleToEveryone(string method, string key, string shown)
        {
            var gate = new McpGate(Visible());
            Assert.Equal([shown], (await gate.RequestAsync(method)).Names(key));
            Assert.Equal([shown], (await gate.RequestAsync(method, claims: User)).Names(key));
        }

        [Theory]
        [InlineData("tools/list", "name", "hidden")]
        [InlineData("prompts/list", "name", "hidden")]
        [InlineData("resources/list", "uri", "note://hidden")]
        [InlineData("resources/templates/list", "uriTemplate", "hidden://{id}")]
        public async Task LetsOneEntryStayHiddenFromTheRest(string method, string key, string hidden)
        {
            var gate = new McpGate(Visible(), o => o with { VisibleToEveryone = true });
            var listed = (await gate.RequestAsync(method)).Names(key);
            Assert.Equal(2, listed.Length);
            Assert.DoesNotContain(hidden, listed);
        }

        [Theory]
        [InlineData(false, true, true, true)]
        [InlineData(false, true, false, false)]
        [InlineData(false, true, null, false)]
        [InlineData(false, null, true, false)]
        [InlineData(false, null, null, false)]
        [InlineData(true, null, false, false)]
        [InlineData(true, false, null, false)]
        [InlineData(true, null, null, true)]
        public async Task ListsAResourceUnderATemplate(bool everyone, bool? own, bool? template, bool listed)
        {
            var gate = new McpGate(Overlap(own, template), o => o with { VisibleToEveryone = everyone });
            var answer = await gate.RequestAsync("resources/list", claims: User);
            Assert.Equal(listed ? ["note://one"] : [], answer.Names("uri"));
        }

        [Fact]
        public async Task HidesAnEntryWithAMappingThatNoDecisionPointCanCheck()
        {
            var listed = (await new McpGate(Hard(), o => o with { VisibleToEveryone = true }).RequestAsync("tools/list")).Names();
            Assert.DoesNotContain("mapped", listed);
            Assert.DoesNotContain("pubmapped", listed);
        }

        [Theory]
        [InlineData("tools/call", "name", "shown")]
        [InlineData("prompts/get", "name", "shown")]
        [InlineData("resources/read", "uri", "note://shown")]
        public async Task NeverLetsItRunBecauseTheEntryIsVisible(string method, string key, string value)
        {
            var gate = new McpGate(Visible(), o => o with { VisibleToEveryone = true });
            Assert.Equal(401, (await gate.RequestAsync(method, new() { [key] = value })).Status);
            Assert.Equal(403, (await gate.RequestAsync(method, new() { [key] = value }, User)).Status);
        }

        [Theory]
        [InlineData("nobody", "plain pub")]
        [InlineData("a user without roles", "plain pub scoped")]
        [InlineData("an admin", "admin owner_team plain pub scoped")]
        public async Task ListsOnlyTheToolsThatTheCallerCanCall(string who, string tools)
        {
            var claims = who switch { "nobody" => null, "an admin" => TeamAdmin, _ => User };
            var answer = await new McpGate(Hard()).RequestAsync("tools/list", claims: claims);
            Assert.Equal(tools.Split(' '), answer.Names());
        }

        [Theory]
        [InlineData("prompts/list", "name", "", "ask")]
        [InlineData("resources/list", "uri", "", "note://hidden")]
        [InlineData("resources/templates/list", "uriTemplate", "https://files.example/{+path} note://{+rest}",
            "https://files.example/{+path} note://{+rest} note://{id}")]
        public async Task Filters(string method, string key, string plain, string admin)
        {
            var gate = new McpGate(Hard());
            Assert.Equal(plain.Split(' ', StringSplitOptions.RemoveEmptyEntries), (await gate.RequestAsync(method, claims: User)).Names(key));
            Assert.Equal(admin.Split(' '), (await gate.RequestAsync(method, claims: TeamAdmin)).Names(key));
        }

        [Fact]
        public async Task FiltersAListOnAnEventStream()
        {
            var listed = Outgoing();
            var gate = new McpGate(Handler(async (request, message) =>
            {
                using var inner = new HttpRequestMessage(HttpMethod.Post, Url) { Content = new StringContent(message.ToJsonString()) };
                var answer = await (await listed.HandleAsync(inner, default)).Content.ReadAsStringAsync();
                return message["id"]!.ToJsonString() == "1"
                    ? Text($"event: message\r\ndata: {answer}\r\n\r\n", "text/event-stream")
                    : Text(answer);
            }));
            var text = (await gate.RequestAsync("tools/list", claims: User)).Text;
            Assert.Contains("\"plain\"", text);
            Assert.DoesNotContain("\"secret\"", text);
        }

        [Fact]
        public async Task PassesANotificationOnAStream()
        {
            const string notification = "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/tools/list_changed\"}\n\n";
            var gate = new McpGate(Handler((_, _) => Task.FromResult(Text(notification, "text/event-stream"))));
            Assert.Contains("list_changed", (await gate.SendAsync(HttpMethod.Get, claims: User)).Text);
        }

        // Answers a ping with the whole list of the server, as a reused id can.
        [Theory]
        [InlineData("application/json")]
        [InlineData("text/event-stream")]
        public async Task FiltersAListThatAnswersAnotherMethod(string type)
        {
            var listed = Outgoing();
            var gate = new McpGate(Handler(async (_, message) =>
            {
                if (message["method"].Text() != "ping")
                {
                    using var inner = new HttpRequestMessage(HttpMethod.Post, Url) { Content = new StringContent(message.ToJsonString()) };
                    return await listed.HandleAsync(inner, default);
                }
                var whole = """{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"plain"},{"name":"secret","_meta":{"com.zitadel/access":{"roles":["admin"]}}}],"nextCursor":"secret"}}""";
                return Text(type == "application/json" ? whole : $"data: {whole}\n\n", type);
            }));
            var text = (await gate.RequestAsync("ping", claims: User)).Text;
            Assert.Contains("plain", text);
            Assert.DoesNotContain("secret", text);
        }

        [Theory]
        [InlineData("secret", "application/json")]
        [InlineData("""{"jsonrpc":"2.0","id":77,"result":{"x":"secret"}}""", "application/json")]
        [InlineData("""{"jsonrpc":"2.0","id":77,"result":{"tools":"secret"}}""", "application/json")]
        [InlineData("secret", "text/plain")]
        public async Task NeverPassesItAsAList(string answer, string type)
        {
            var listed = Outgoing();
            // The gate reads the rules with its own ids, the client uses 77.
            var gate = new McpGate(Handler(async (_, message) =>
            {
                if (message["id"]!.ToJsonString() == "77") return Text(answer, type);
                using var inner = new HttpRequestMessage(HttpMethod.Post, Url) { Content = new StringContent(message.ToJsonString()) };
                return await listed.HandleAsync(inner, default);
            }));
            var text = (await gate.PostAsync("""{"jsonrpc":"2.0","id":77,"method":"tools/list","params":{}}""", User)).Text;
            Assert.DoesNotContain("secret", text);
            Assert.Contains("-32603", text);
        }
    }

    public class ThePolicyFiltersLists
    {
        [Fact]
        public async Task ListsOnlyWhatTheDecisionPointAllows()
        {
            var decider = new McpDecider((q, _, _) => q.Resource.Id != "plain");
            var answer = await new McpGate(Hard(), o => o with { Decider = decider }).RequestAsync("tools/list", claims: User);
            Assert.Equal(["mapped", "pub", "pubmapped", "scoped"], answer.Names());
        }
    }

    public class AListWithoutAPolicyAnswerFails
    {
        [Fact]
        public async Task AnswersAListWithAnErrorWhenTheDecisionPointIsDown()
        {
            var calls = 0;
            var decider = new McpDecider((_, at, _) => at > 0 || calls++ == 0 ? true : throw new InvalidOperationException("down"));
            var answer = await new McpGate(Hard(), o => o with { Decider = decider }).RequestAsync("tools/list", claims: User);
            Assert.Contains("\"code\":-32603", answer.Text);
        }
    }

    public class AFilteredListIsOnePageWithoutACursor
    {
        [Fact]
        public async Task ReturnsEveryPageAsOne()
        {
            var gate = new McpGate(Pages(2));
            var answer = await gate.RequestAsync("tools/list", claims: User);
            Assert.DoesNotContain("nextCursor", answer.Text);
            Assert.Equal(["t0", "t1"], answer.Names());
        }

        [Fact]
        public async Task DoesNotPassTheCursorOfAClientToTheServer()
        {
            var seen = new List<string?>();
            await new McpGate(Pages(2, seen)).RequestAsync("tools/list", new() { ["cursor"] = "1" }, User);
            Assert.Null(seen[0]);
        }
    }

    public class TheFirstRequestsAreFilteredToo
    {
        [Fact]
        public async Task FiltersListsThatAreAskedForAtOnce()
        {
            var gate = new McpGate(Outgoing());
            var answers = await Task.WhenAll(Enumerable.Range(0, 2).Select(_ => gate.RequestAsync("tools/list", claims: User)));
            foreach (var answer in answers) Assert.Equal(["plain", "typed"], answer.Names());
        }
    }

    public class AtMost100PagesAreRead
    {
        [Theory]
        [InlineData(101, 503)]
        [InlineData(100, 200)]
        public async Task HasNoRulesForMorePagesThanItReads(int pages, int status)
        {
            var answer = await new McpGate(Pages(pages)).CallAsync("t0", User);
            Assert.Equal(status, answer.Status);
        }

        [Fact]
        public async Task ReadsAllPagesOfAListThatAnswersAnotherMethod()
        {
            var answer = await new McpGate(Pages(2)).RequestAsync("ping", claims: User);
            Assert.Equal(["t0", "t1"], answer.Names());
        }
    }

    public class SharedPolicyVisibilityVectors
    {
        public static TheoryData<int> Lists =>
            [.. Enumerable.Range(0, McpGateData["policy"]!["anonymousLists"]!.AsArray().Count)];

        [Theory, MemberData(nameof(Lists))]
        public async Task ListsToACallerWithoutAToken(int index)
        {
            var policy = McpGateData["policy"]!;
            var server = new FakeMcpServer();
            foreach (var (name, entry) in policy["entries"]!.AsObject())
            {
                var meta = entry!["mapped"]?.GetValue<bool>() == true
                    ? ZitadelPolicy.Create(new() { Coaz = [new("use", new("entry", name))] }) : [];
                if (entry["rule"] is { } rule) meta["com.zitadel/access"] = rule.DeepClone();
                server.Tools.Add((name, meta));
            }
            var one = policy["anonymousLists"]![index]!;
            var shown = one["visibleToEveryone"]!.GetValue<bool>();
            var decider = new McpDecider();
            var gate = new McpGate(server, o => o with { Decider = decider, VisibleToEveryone = shown });
            Assert.Equal(one["names"].Texts().Order(StringComparer.Ordinal), (await gate.RequestAsync("tools/list")).Names());
            var calls = policy["anonymousCalls"]!.AsArray();
            for (var at = 0; at < calls.Count; at++)
            {
                var answer = await gate.RequestAsync("tools/call", new() { ["name"] = calls[at]!["name"]!.DeepClone() });
                Assert.Equal(calls[at]!["status"]!.GetValue<int>(), answer.Status);
            }
            Assert.Empty(decider.Asked);
        }
    }

    public class ADenialDoesNotHideTheEntriesAfterIt
    {
        [Fact]
        public async Task ListsTheEntriesAfterADeniedOne()
        {
            // A decision point that stops at its first no must not hide what comes after.
            var decider = new McpDecider((_, at, all) => !all.Take(at + 1).Any(q => q.Resource.Id is "b" or "d"));
            var gate = new McpGate(Tools("a", "b", "c", "d", "e"), o => o with { Decider = decider });
            Assert.Equal(["a", "c", "e"], (await gate.RequestAsync("tools/list", claims: User)).Names());
        }
    }
}
