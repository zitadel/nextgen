using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class ExpressionTest
{
    [Fact]
    public void CELSubset()
    {
        var file = Vectors.Load("coaz");
        foreach (var one in file["expressions"]!.AsArray())
        {
            var expression = one!["expression"].Text();
            var (present, value) = ZitadelCelSubset.Instance.Evaluate($"${expression}", file["token"], file["params"]);
            var absent = one["absent"]?.GetValue<bool>() ?? false;
            Assert.True(present != absent, expression);
            if (!absent) Assert.True(JsonNode.DeepEquals(one["value"], value), $"{expression}: {value?.ToJsonString()}");
        }
        foreach (var expression in file["refused"].Texts())
            Assert.ThrowsAny<Exception>(() => ZitadelCelSubset.Instance.Evaluate($"${expression}", file["token"], file["params"]));
        Ran.All("coaz", "expressions");
        Ran.All("coaz", "refused");
    }
}
