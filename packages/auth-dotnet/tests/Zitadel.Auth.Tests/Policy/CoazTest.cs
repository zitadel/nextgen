using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;
using static Zitadel.Auth.Tests.McpGate;
using static Zitadel.Auth.Tests.McpServers;

namespace Zitadel.Auth.Tests;

public class CoazTest
{
    private static JsonObject CoazData => JsonNode.Parse("""
    {
      "token": {
        "sub": "ada",
        "aud": [
          "x"
        ]
      },
      "params": {
        "name": "refund",
        "arguments": {
          "invoiceId": "7",
          "amount": 2
        }
      },
      "expressions": [
        {
          "expression": "token.sub",
          "value": "ada"
        },
        {
          "expression": "params.arguments.invoiceId",
          "value": "7"
        },
        {
          "expression": "params.arguments.amount",
          "value": 2
        },
        {
          "expression": "params.name",
          "value": "refund"
        },
        {
          "expression": "'text'",
          "value": "text"
        },
        {
          "expression": "12",
          "value": 12
        },
        {
          "expression": "true",
          "value": true
        },
        {
          "expression": "token.?client_id",
          "absent": true
        }
      ],
      "refused": [
        "token.client_id",
        "size(token.sub)",
        "token.sub + 'a'",
        "other.x",
        "token",
        "params.arguments.invoiceId.more"
      ],
      "mapping": {
        "net.openid.authzen/coaz-mcp": {
          "evaluation": {
            "subject": {
              "type": "identity",
              "id": "$token.sub"
            },
            "action": {
              "name": "can_refund"
            },
            "resource": {
              "type": "invoice",
              "id": "$params.arguments.invoiceId"
            },
            "context": {
              "agent": "$token.?nothing",
              "amount": "$params.arguments.amount",
              "literal": "$$5"
            }
          }
        }
      },
      "evaluation": {
        "subject": {
          "type": "identity",
          "id": "ada"
        },
        "action": {
          "name": "can_refund"
        },
        "resource": {
          "type": "invoice",
          "id": "7"
        },
        "context": {
          "amount": 2,
          "literal": "$5"
        }
      }
    }
    """)!.AsObject();

    private static (McpGate Gate, McpDecider Decider) Policy(FakeMcpServer server, Func<ZitadelEvaluation, int, IReadOnlyList<ZitadelEvaluation>, bool>? allow = null,
        Func<ZitadelMcpEndpointOptions, ZitadelMcpEndpointOptions>? change = null)
    {
        var decider = new McpDecider(allow);
        var gate = new McpGate(server, o => change?.Invoke(o with { Decider = decider }) ?? o with { Decider = decider });
        return (gate, decider);
    }

    private sealed class Down : IZitadelCoazEvaluator
    {
        public Task<IReadOnlyList<ZitadelAnswer>> EvaluateAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default) =>
            throw new InvalidOperationException("down");
    }

    private static JsonObject Uri(string uri) => new() { ["uri"] = uri };

    private static int Code(McpAnswer answer) => answer.Json()["error"]!["code"]!.GetValue<int>();

    public class Coaz
    {
        private static JsonObject Team(string id) => new() { ["team_id"] = id };

        [Fact]
        public async Task AsksTheDeclaredMappingOfAToolFilledFromTheCall()
        {
            var (gate, decider) = Policy(Todos());
            Assert.Equal(200, (await gate.CallAsync("refund", [], Team("i1"))).Status);
            Assert.Equal([("refund", "i1"), ("audit", "i1")], decider.Asked.Select(q => (q.Action, q.Resource.Id)));
            var first = decider.Asked[0];
            var expected = new JsonObject { ["by"] = new JsonObject { ["sub"] = first.Subject.Id } };
            Assert.True(JsonNode.DeepEquals(expected, first.Context), first.Context.ToJsonString());
        }

        [Theory]
        [InlineData("tools/call", """{"name":"plain"}""", "tool", "plain")]
        [InlineData("tools/list", "{}", "mcp_server", null)]
        [InlineData("prompts/get", """{"name":"$token.sub"}""", null, null)]
        public async Task AsksTheDefaultQuestionOf(string method, string parameters, string? type, string? id)
        {
            var (gate, decider) = Policy(Todos());
            await gate.RequestAsync(method, Claims(parameters), []);
            // There is no such prompt, so the rule check refuses it first.
            if (type is null)
            {
                Assert.Empty(decider.Asked);
                return;
            }
            var question = decider.Asked[0];
            Assert.Equal((method, type), (question.Action, question.Resource.Type));
            if (id is not null) Assert.Equal(id, question.Resource.Id);
        }

        [Theory]
        [InlineData(false, -32001)]
        [InlineData(true, -32603)]
        public async Task Answers(bool down, int code)
        {
            var gate = down
                ? new McpGate(Todos(), o => o with { Decider = new Down() })
                : Policy(Todos(), (_, _, _) => false).Gate;
            var answer = await gate.CallAsync("plain", []);
            var want = new JsonObject
            {
                ["jsonrpc"] = "2.0",
                ["id"] = 1,
                ["error"] = new JsonObject { ["code"] = code, ["message"] = "permission_missing" },
            };
            Assert.True(JsonNode.DeepEquals(want, answer.Json()), answer.Text);
        }

        [Fact]
        public async Task AnswersAMappingThatCannotBeFilledWith32602()
        {
            var (gate, decider) = Policy(Todos());
            Assert.Equal(-32602, Code(await gate.CallAsync("refund", [])));
            Assert.Empty(decider.Asked);
        }

        [Fact]
        public async Task RefusesAMethodThatTheBindingDoesNotNameAndSkipsPings()
        {
            var (gate, decider) = Policy(Todos());
            Assert.Equal(-32001, Code(await gate.RequestAsync("other/thing", null, [])));
            await gate.RequestAsync("ping", null, []);
            await gate.RequestAsync("tools/list");
            Assert.Empty(decider.Asked);
        }

        [Fact]
        public async Task RefusesAMalformedMapping() =>
            Assert.Equal(500, (await Policy(Todos()).Gate.CallAsync("policy", [])).Status);

        [Fact]
        public async Task AsksAboutTheUriThatTheSdkServes()
        {
            var (gate, decider) = Policy(Hard());
            await gate.RequestAsync("resources/read", Uri("https://files.example/a b"), []);
            Assert.Equal(["https://files.example/a%20b"], decider.Asked.Select(q => q.Resource.Id));
        }

        [Fact]
        public async Task AsksAboutBothFormsOfASubscribedUri()
        {
            var (gate, decider) = Policy(Hard());
            await gate.RequestAsync("resources/subscribe", Uri("https://files.example/a b"), []);
            Assert.Equal(["https://files.example/a b", "https://files.example/a%20b"], decider.Asked.Select(q => q.Resource.Id));
        }

        [Fact]
        public void DeclaresAMappingWithTheCallerAsTheSubject()
        {
            var meta = ZitadelPolicy.Create(new() { Coaz = [new("read", new("doc", "1"))] });
            Assert.Equal("$token.sub", meta["net.openid.authzen/coaz-mcp"]!["evaluation"]!["subject"]!["id"].Text());
        }

        [Fact]
        public void RefusesAMappingThatHasNoResource()
        {
            var error = Assert.Throws<ZitadelAuthException>(() => ZitadelPolicy.Create(new() { Coaz = [new("read", null!)] }));
            Assert.Equal("config_invalid", error.Code);
        }
    }

    public class AnonymousCallersDoNotSkipThePolicy
    {
        [Fact]
        public async Task NeedsATokenForAMappedToolWhenADecisionPointDecides() =>
            Assert.Equal(401, (await Policy(Hard(), (_, _, _) => false).Gate.CallAsync("pubmapped")).Status);

        [Theory]
        [InlineData("tools/list", "name", new[] { "plain", "pub" })]
        [InlineData("prompts/list", "name", new string[0])]
        // The template of the admins matches the only resource.
        [InlineData("resources/list", "uri", new string[0])]
        [InlineData("resources/templates/list", "uriTemplate", new[] { "https://files.example/{+path}", "note://{+rest}" })]
        public async Task AnswersWithoutATokenNextToADecisionPoint(string method, string key, string[] expected)
        {
            var (gate, decider) = Policy(Hard(), (_, _, _) => false);
            Assert.Equal(expected, (await gate.RequestAsync(method)).Names(key));
            Assert.Empty(decider.Asked);
        }

        [Fact]
        public async Task ListsToACallerWithoutATokenAlsoWhatIsVisibleToEveryone()
        {
            var (gate, _) = Policy(Hard(), (_, _, _) => false, o => o with { VisibleToEveryone = true });
            Assert.Equal(["admin", "machine", "mapped", "owner_team", "plain", "pub", "pubmapped", "scoped"],
                (await gate.RequestAsync("tools/list")).Names());
        }

        [Fact]
        public async Task NeedsATokenForAListWhenAnonymousListingIsOffNextToADecisionPoint()
        {
            var (gate, _) = Policy(Hard(), change: o => o with { AnonymousListing = false });
            Assert.Equal(401, (await gate.RequestAsync("tools/list")).Status);
        }

        [Fact]
        public async Task LetsAPublicToolWithoutAMappingStayOpenNextToADecisionPoint()
        {
            var (gate, _) = Policy(Hard(), (_, _, _) => false);
            Assert.Contains("pub", (await gate.CallAsync("pub")).Text, StringComparison.Ordinal);
        }
    }

    public class SubscriptionsFollowTheMappings
    {
        private static JsonObject Listen(int count) => new()
        {
            ["notifications"] = new JsonObject
            {
                ["resourceSubscriptions"] = new JsonArray([.. Enumerable.Range(0, count).Select(at => (JsonNode)$"todo://{at}")]),
            },
        };

        [Fact]
        public async Task Takes19SubscriptionsWithTheNotificationsAndTheMappingInTheQuestions()
        {
            var (gate, decider) = Policy(Hard());
            var parameters = Listen(19);
            var answer = await gate.RequestAsync("subscriptions/listen", parameters, []);
            Assert.True(decider.Asked.Count > 0, $"{answer.Status}: {answer.Text}");
            Assert.Equal(["subscriptions/listen", .. Enumerable.Repeat("watch", 19)], decider.Asked.Select(q => q.Action));
            Assert.True(JsonNode.DeepEquals(parameters["notifications"], decider.Asked[0].Context["notifications"]));
            Assert.All(decider.Asked.Skip(1), q => Assert.False(q.Context.ContainsKey("notifications")));
        }

        [Fact]
        public async Task Refuses20SubscriptionsOfOneCallAndAsksNothing()
        {
            var (gate, decider) = Policy(Hard());
            Assert.Equal(400, (await gate.RequestAsync("subscriptions/listen", Listen(20), [])).Status);
            Assert.Empty(decider.Asked);
        }
    }

    [Theory]
    [InlineData("""{"evaluation":{"subject":{"type":"identity","id":"someone"},"action":{"name":"refund"},"resource":{"type":"invoice","id":"7"}}}""")]
    [InlineData("""{"evaluation":{"action":{"name":"refund"},"resource":{"type":"x","id":"$a.b"}}}""")]
    [InlineData("""{"evaluation":{"action":{"name":"refund"},"resource":{"type":"invoice","id":"7"},"for_each":"x"}}""")]
    public void RefusesTheMapping(string mapping) =>
        Support.Field("coaz", () => ZitadelCoaz.QuestionsOfMapping(JsonNode.Parse(mapping)));

    [Fact]
    public void RefusesASubjectInsideOneOfTheEvaluations() =>
        Support.Field("coaz", () => ZitadelCoaz.QuestionsOfMapping(JsonNode.Parse("""{"evaluations":[{"subject":{"type":"group","id":"$token.sub"}}],"action":{"name":"a"},"resource":{"type":"t","id":"1"}}""")));

    [Fact]
    public void CoazVectors()
    {
        var file = CoazData;
        (bool Present, JsonNode? Value) Run(string expression) =>
            ZitadelCelSubset.Instance.Evaluate($"${expression}", file["token"], file["params"]);
        var cases = file["expressions"]!.AsArray();
        for (var index = 0; index < cases.Count; index++)
        {
            var one = cases[index]!;
            var expression = one["expression"].Text();
            var (present, value) = Run(expression);
            var absent = one["absent"]?.GetValue<bool>() ?? false;
            Assert.True(present != absent, expression);
            if (!absent) Assert.True(JsonNode.DeepEquals(one["value"], value), $"{expression}: {value?.ToJsonString()}");
        }
        var refused = file["refused"].Texts();
        for (var index = 0; index < refused.Count; index++)
        {
            Assert.ThrowsAny<Exception>(() => Run(refused[index]));
        }
    }

    public class ANumericIdIsAuthorizedOnlyAsTheHandlerReadsIt
    {
        private static JsonObject Team(string id) => new() { ["team_id"] = JsonNode.Parse(id) };

        [Theory]
        [InlineData("42")]
        [InlineData("-7")]
        [InlineData("9007199254740991")]
        public async Task AuthorizesTheWholeNumber(string id)
        {
            var (gate, decider) = Policy(Todos());
            await gate.CallAsync("refund", [], Team(id));
            Assert.Equal(id, decider.Asked[0].Resource.Id);
        }

        [Theory]
        [InlineData("1.5")]
        [InlineData("1e-7")]
        [InlineData("9007199254740992")]
        [InlineData("1e21")]
        [InlineData("1e30")]
        public async Task RefusesTheNumber(string id)
        {
            var (gate, decider) = Policy(Todos());
            await gate.CallAsync("refund", [], Team(id));
            Assert.Empty(decider.Asked);
        }
    }

    private sealed class Recording : IZitadelCoazEvaluator
    {
        public List<ZitadelEvaluation> Asked { get; } = [];
        public Task<IReadOnlyList<ZitadelAnswer>> EvaluateAsync(IReadOnlyList<ZitadelEvaluation> questions, CancellationToken cancellationToken = default)
        {
            Asked.AddRange(questions);
            return Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(_ => new ZitadelAnswer(true))]);
        }
    }

    [Fact]
    public async Task AsksTheDecisionPointAsTheSharedMappingSays()
    {
        const string url = "https://mcp.example.com/mcp";
        var file = CoazData;
        var issuer = new ZitadelFakeIssuer();
        var server = new FakeMcpServer();
        server.Tools.Add(("refund", file["mapping"]));
        var decider = new Recording();
        var warned = new List<string?>();
        var endpoint = new ZitadelMcpEndpoint(new ZitadelAuth(issuer.Config(), issuer.Options() with
        {
            Warn = e => warned.Add((e as ZitadelAuthException)?.Field),
        }), server.HandleAsync, new()
        {
            ResourceUrl = ZitadelResourceUrl.From(url),
            Audiences = [ZitadelAudience.From(issuer.ClientId)],
            Decider = decider,
        });
        var request = new HttpRequestMessage(HttpMethod.Post, url)
        {
            Content = new StringContent(new JsonObject
            {
                ["jsonrpc"] = "2.0",
                ["id"] = 1,
                ["method"] = "tools/call",
                ["params"] = file["params"]!.DeepClone(),
            }.ToJsonString(), Encoding.UTF8, "application/json"),
        };
        request.Headers.TryAddWithoutValidation("authorization", $"Bearer {await issuer.TokenAsync(new() { ["sub"] = "ada" })}");
        using var response = await endpoint.HandleAsync(request, TestContext.Current.CancellationToken);
        // A shared audience is told once, and a whole number is the ID that is written.
        Assert.Contains("audiences", warned);
        var numbers = JsonNode.Parse("""{"action":{"name":"a"},"resource":{"type":"t","id":"$params.arguments.id"}}""")!.AsObject();
        foreach (var (sent, text) in new[] { ("1.0", "1"), ("1e3", "1000"), ("-7", "-7") })
        {
            var arguments = JsonNode.Parse($$$"""{"name":"refund","arguments":{"id":{{{sent}}}}}""")!.AsObject();
            var filled = ZitadelCoaz.Fill(numbers, new() { ["sub"] = "ada" }, arguments);
            Assert.Equal(text, filled.Resource.Id);
        }
        Assert.Equal(200, (int)response.StatusCode);
        var want = file["evaluation"]!;
        var asked = Assert.Single(decider.Asked);
        Assert.Equal(want["subject"]!["id"].Text(), asked.Subject.Id);
        Assert.Equal(want["action"]!["name"].Text(), asked.Action);
        Assert.Equal(want["resource"]!["type"].Text(), asked.Resource.Type);
        Assert.Equal(want["resource"]!["id"].Text(), asked.Resource.Id);
        Assert.True(JsonNode.DeepEquals(want["context"], asked.Context), asked.Context.ToJsonString());
    }
}
