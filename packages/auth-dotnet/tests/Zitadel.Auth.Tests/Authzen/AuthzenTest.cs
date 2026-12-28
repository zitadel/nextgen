using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class AuthzenTest
{
    private const string Pdp = "https://pdp.example";
    private const string One = "https://pdp.example/v1/one";

    private static readonly ZitadelEvaluation Question = new(new("identity", "u:1"), "read", new("doc", "1"), []);
    private static readonly ZitadelEvaluation[] Two = [Question, Question with { Action = "write" }];

    private static ZitadelQuestion Asked => new(ZitadelFakes.User().Principal(new ZitadelV4Dialect()), ZitadelAction.From("read"),
        new("doc", "1"));

    private sealed record Call(string Url, string? Authorization, string? Proof, JsonObject? Body);

    private sealed class Server(Func<HttpRequestMessage, int, HttpResponseMessage> answer)
    {
        public List<Call> Calls { get; } = [];
        public ZitadelServices Services => new(new Stub(async request =>
        {
            Calls.Add(new(request.RequestUri!.AbsoluteUri,
                request.Headers.TryGetValues("authorization", out var authorization) ? authorization.Single() : null,
                request.Headers.TryGetValues("dpop", out var proof) ? proof.Single() : null,
                request.Content is null ? null : JsonNode.Parse(await request.Content.ReadAsStringAsync())!.AsObject()));
            return answer(request, Calls.Count);
        }));
    }

    private static (ZitadelAuthZenDecider, Server) Setup(string answer, int maxEvaluations = 20, ZitadelIdEncoding encoding = ZitadelIdEncoding.None,
        string endpoint = Pdp, Func<int, HttpResponseMessage>? answers = null, IZitadelTokenSource? tokenSource = null)
    {
        var server = new Server((_, at) => answers?.Invoke(at) ?? Stub.Json(answer));
        return (new("https://a.example", server.Services, tokenSource, endpoint, maxEvaluations, encoding), server);
    }

    private static (ZitadelAuthZenDecider, Server) Discovery(string issuer, JsonObject document)
    {
        var server = new Server((request, _) => Stub.Json(request.RequestUri!.AbsolutePath.Contains("authzen-configuration", StringComparison.Ordinal)
            ? document.ToJsonString()
            : """{"decision":true}"""));
        return (new(issuer, server.Services), server);
    }

    private static string Answers(params bool[] decisions) => new JsonObject
    {
        ["evaluations"] = new JsonArray([.. decisions.Select(d => new JsonObject { ["decision"] = d })]),
    }.ToJsonString();

    private static string Semantic(Server server) => server.Calls[0].Body!["options"]!["evaluations_semantic"].Text();

    public class Evaluate
    {
        [Fact]
        public async Task AsksOneQuestionAndReadsTheDecision()
        {
            var (decider, server) = Setup("""{"decision":true}""");
            Assert.Equal([new ZitadelAnswer(true)], await decider.EvaluateAsync([Question]));
            Assert.Equal($"{Pdp}/access/v1/evaluation", server.Calls[0].Url);
        }

        [Fact]
        public async Task AsksSeveralQuestionsInOneCall()
        {
            var (decider, server) = Setup(Answers(true, false));
            Assert.Equal([new ZitadelAnswer(true), new ZitadelAnswer(false)], await decider.EvaluateAsync(Two));
            Assert.Equal($"{Pdp}/access/v1/evaluations", server.Calls[0].Url);
        }

        [Fact]
        public async Task EncodesIdsForOpenFga()
        {
            var (decider, server) = Setup("""{"decision":false}""", encoding: ZitadelIdEncoding.OpenFga);
            await decider.EvaluateAsync([Question]);
            Assert.Equal("u%3A1", server.Calls[0].Body!["subject"]!["id"].Text());
        }

        [Fact]
        public async Task AsksOneByOneWhereTheServerHasNoPluralAddress()
        {
            var (decider, server) = Setup("", answers: at => at == 1 ? Stub.Json("", 404) : Stub.Json("""{"decision":true}"""));
            Assert.Equal([new ZitadelAnswer(true), new ZitadelAnswer(true)], await decider.EvaluateAsync(Two));
            Assert.Equal(3, server.Calls.Count);
        }

        // OpenFGA answers only the questions up to the first no.
        [Fact]
        public async Task ReadsAYesAndThenANoAsARefusalOfTheRest()
        {
            var (decider, _) = Setup(Answers(true, false));
            Assert.Equal([new ZitadelAnswer(true), new ZitadelAnswer(false), new ZitadelAnswer(false)],
                await decider.EvaluateAsync([.. Two, Question]));
        }
    }

    public class EvaluateFailsClosed
    {
        [Fact]
        public async Task FailsOnAnythingButABooleanDecision()
        {
            var (decider, _) = Setup("""{"evaluations":[{"decision":"true"},{"decision":true}]}""");
            await CodeAsync("server_unavailable", () => decider.EvaluateAsync([Question, Question]));
        }

        [Theory]
        [InlineData("""{"evaluations":[]}""")]
        [InlineData("\"x\"")]
        public async Task FailsOnTheAnswer(string answer)
        {
            var (decider, _) = Setup(answer);
            await Assert.ThrowsAsync<ZitadelAuthException>(() => decider.EvaluateAsync([Question, Question]));
        }

        [Fact]
        public async Task LimitsTheNumberOfQuestionsAndRequiresHttps()
        {
            var (decider, _) = Setup("{}", maxEvaluations: 1);
            await CodeAsync("config_invalid", () => decider.EvaluateAsync([Question, Question]));
            Field("endpoint", () => Setup("{}", endpoint: "http://pdp.example"));
        }

        [Theory]
        [InlineData(true, true, false)]
        [InlineData(true, true, true)]
        public async Task RefusesTheLongerAnswer(bool first, bool second, bool third)
        {
            var (decider, _) = Setup(Answers(first, second, third));
            await CodeAsync("server_unavailable", () => decider.EvaluateAsync([Question, Question]));
        }

        [Theory]
        [InlineData("{}", 500)]
        [InlineData("", 302)]
        [InlineData("""{"decision":true}""", 201)]
        [InlineData("{}", 200)]
        [InlineData("""{"decision":"true"}""", 200)]
        [InlineData("yes", 200)]
        public async Task FailsClosedFor(string body, int status)
        {
            var (decider, _) = Setup("", answers: _ => Stub.Json(body, status));
            await Assert.ThrowsAsync<ZitadelAuthException>(() => decider.EvaluateAsync([Question]));
        }
    }

    public class DecideAsksForEveryAnswerAndFindsTheDecisionPoint
    {
        [Fact]
        public async Task TakesAShortAnswerThatEndsWithANoOnlyForMcpCalls()
        {
            var (decider, server) = Setup(Answers(false));
            Assert.Equal([new ZitadelAnswer(false), new ZitadelAnswer(false)], await decider.EvaluateAsync(Two));
            Assert.Equal("deny_on_first_deny", Semantic(server));
        }

        [Fact]
        public async Task AsksForEveryAnswerOfADecision()
        {
            var (decider, server) = Setup(Answers(true, false));
            Assert.Equal([new ZitadelAnswer(true), new ZitadelAnswer(false)], await decider.DecideAsync([Asked, Asked]));
            Assert.Equal("execute_all", Semantic(server));
        }

        [Fact]
        public async Task RefusesAShortAnswerToADecision()
        {
            var (decider, _) = Setup(Answers(false));
            await CodeAsync("server_unavailable", () => decider.DecideAsync([Asked, Asked]));
        }

        [Fact]
        public async Task RefusesADecisionWithoutAnObject()
        {
            var (decider, _) = Setup("""{"decision":true}""");
            await CodeAsync("config_invalid", () => decider.DecideAsync([Asked with { Object = null }]));
        }

        [Fact]
        public async Task FailsWithoutADecisionPoint()
        {
            var (decider, _) = Discovery("https://a.example", []);
            await Assert.ThrowsAsync<ZitadelAuthException>(() => decider.EvaluateAsync([Question]));
        }
    }

    public class DiscoveryOfTheDecisionPoint
    {
        [Theory]
        [InlineData("https://a.example", "https://a.example/.well-known/authzen-configuration")]
        [InlineData("https://a.example/", "https://a.example/.well-known/authzen-configuration")]
        [InlineData("https://a.example/tenant1", "https://a.example/.well-known/authzen-configuration/tenant1")]
        [InlineData("https://a.example/tenant1/", "https://a.example/.well-known/authzen-configuration/tenant1")]
        public async Task FindsTheEndpointsOf(string issuer, string address)
        {
            var (decider, server) = Discovery(issuer, new() { ["policy_decision_point"] = issuer, ["access_evaluation_endpoint"] = One });
            Assert.Empty(server.Calls);
            await decider.EvaluateAsync([Question]);
            await decider.EvaluateAsync([Question, Question]);
            // The document is read once. Without a plural endpoint, each question goes alone.
            Assert.Equal([address, One, One, One], server.Calls.Select(c => c.Url));
        }

        [Theory]
        [InlineData("""{"policy_decision_point":"https://other.example","access_evaluation_endpoint":"https://pdp.example/v1/one"}""")]
        [InlineData("""{"policy_decision_point":"https://a.example"}""")]
        [InlineData("""{"policy_decision_point":"https://a.example","access_evaluation_endpoint":"http://pdp.example"}""")]
        public async Task RefusesTheMetadata(string document)
        {
            var (decider, server) = Discovery("https://a.example", JsonNode.Parse(document)!.AsObject());
            await CodeAsync("config_invalid", () => decider.EvaluateAsync([Question]));
            Assert.Single(server.Calls);
        }

        [Theory]
        [InlineData("http://localhost:x@evil.example.com")]
        [InlineData("https://a@pdp.example")]
        public void RefusesTheEndpoint(string address) => Field("endpoint", () => Setup("{}", endpoint: address));
    }

    public class AnAnswerThatIsTooLongIsNoAnswer
    {
        [Theory]
        [InlineData("more after the answer")]
        [InlineData("too large")]
        [InlineData("cut off")]
        public async Task RefusesAnAnswerThatIs(string what)
        {
            var text = what switch
            {
                "more after the answer" => """{"decision":true}{"decision":false}""",
                "too large" => $$"""{"decision":true,"context":"{{new string('a', 2 << 20)}}"}""",
                _ => $$"""{"decision":true}{{new string(' ', 2 << 20)}}x""",
            };
            var (decider, _) = Setup("", answers: _ => Stub.Json(text));
            await CodeAsync("server_unavailable", () => decider.EvaluateAsync([Question]));
        }
    }

    public class EvaluateAllAsksForEveryAnswer
    {
        [Fact]
        public async Task AsksForEveryAnswer()
        {
            var (decider, server) = Setup(Answers(true, false));
            Assert.Equal([new ZitadelAnswer(true), new ZitadelAnswer(false)], await decider.EvaluateAllAsync(Two));
            Assert.Equal("execute_all", Semantic(server));
        }
    }

    public class ABoundTokenGoesWithAProof
    {
        private sealed class Bound : IZitadelTokenSource
        {
            public ValueTask<ZitadelAccessToken> TokenAsync(CancellationToken cancellationToken = default) => new(ZitadelAccessToken.From("at"));
            public IZitadelProofSender? Proof { get; } = new ZitadelDPoPSender(ZitadelFakes.Signer());
        }

        [Fact]
        public async Task SendsTheDPoPSchemeAndAProof()
        {
            var (decider, server) = Setup("""{"decision":true}""", tokenSource: new Bound());
            Assert.True((await decider.DecideAsync([Asked]))[0].Allowed);
            Assert.Equal("DPoP at", server.Calls[0].Authorization);
            Assert.NotNull(server.Calls[0].Proof);
        }
    }
}
