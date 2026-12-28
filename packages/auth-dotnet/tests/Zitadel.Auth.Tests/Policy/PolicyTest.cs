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
}
