using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class CoazTest
{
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
    public async Task CoazMappingVectors()
    {
        const string url = "https://mcp.example.com/mcp";
        var file = Vectors.Load("coaz");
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
        // A shared audience is told once, and a numeric ID is written as JavaScript writes it.
        Assert.Contains("audiences", warned);
        var numbers = JsonNode.Parse("""{"action":{"name":"a"},"resource":{"type":"t","id":"$properties.arguments.id"}}""")!.AsObject();
        foreach (var (sent, text) in new[] { ("1.0", "1"), ("1e3", "1000"), ("-2.50", "-2.5"), ("1e21", "1e+21"), ("0.0000001", "1e-7") })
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
