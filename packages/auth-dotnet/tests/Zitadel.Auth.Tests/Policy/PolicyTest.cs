using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class PolicyTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("policy", "cases");

    private static string Id(JsonNode node) => node is JsonObject o ? ZitadelPolicy.Arg(o["arg"].Text()) : node.Text();

    [Theory, MemberData(nameof(Cases))]
    public void PolicyVectors(int index, string name)
    {
        var one = Vectors.List("policy", "cases")[index]!;
        JsonObject made;
        if (one["helper"] is JsonObject helper)
        {
            var (kind, values) = helper.Single();
            var list = values!.AsArray();
            made = kind switch
            {
                "roles" => ZitadelPolicy.RequireRoles(values.Texts()),
                "scopes" => ZitadelPolicy.RequireScopes(values.Texts()),
                "coaz" => ZitadelPolicy.Authorize(list[0].Text(), list[1].Text(), Id(list[2]!)),
                _ => throw new InvalidOperationException(kind),
            };
        }
        else
        {
            var create = one["create"]!.AsObject();
            var coaz = create["coaz"]?.AsArray().Select(q => new ZitadelCoazEvaluation(q!["action"].Text(),
                new(q["resource"]!["type"].Text(), Id(q["resource"]!["id"]!)), q["context"]?.DeepClone().AsObject())).ToList();
            var rule = create.DeepClone().AsObject();
            rule.Remove("coaz");
            made = ZitadelPolicy.Create(ZitadelPolicy.Parse(rule) with { Coaz = coaz });
        }
        Assert.True(JsonNode.DeepEquals(one["meta"], made), $"{name}: {made.ToJsonString()}");
        Ran.Case("policy", "cases", index);
    }

    [Fact]
    public void RuleWritesTheVisibility() => Assert.True(JsonNode.DeepEquals(
        JsonNode.Parse("""{"com.zitadel/access":{"roles":["admin"],"team":{"argument":"team_id"}}}"""),
        ZitadelPolicy.Create(new() { Roles = ["admin"], Team = new(Argument: "team_id") })));

    [Theory]
    [InlineData("""{"public":true,"scopes":["a"]}""")]
    [InlineData("""{"visibleToEveryone":"yes"}""")]
    [InlineData("""{"public":true,"visibleToEveryone":true}""")]
    [InlineData("""{"public":"false"}""")]
    [InlineData("""{"other":1}""")]
    [InlineData("""{"scopes":[""]}""")]
    [InlineData("""{"callers":[]}""")]
    [InlineData("""{"callers":["robot"]}""")]
    [InlineData("""{"login":{"maxAgeSeconds":0}}""")]
    [InlineData("""{"team":{"name":"x"}}""")]
    [InlineData("\"text\"")]
    public void ParseRule(string rule) => Support.Field("access", () => ZitadelPolicy.Parse(JsonNode.Parse(rule)));

    [Fact]
    public void RuleWritesTheProof()
    {
        var written = ZitadelPolicy.Create(new() { Proof = ZitadelProof.DPoP });
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse("""{"com.zitadel/access":{"proof":"dpop"}}"""), written));
        Assert.Equal(ZitadelProof.DPoP, ZitadelPolicy.Parse(written["com.zitadel/access"]).Proof);
        foreach (var bad in new[] { """{"proof":"mtls"}""", """{"proof":""}""", """{"proof":"DPoP"}""", """{"proof":true}""", """{"proof":null}""", """{"public":true,"proof":"dpop"}""" })
            Support.Field("access", () => ZitadelPolicy.Parse(JsonNode.Parse(bad)));
    }
}
