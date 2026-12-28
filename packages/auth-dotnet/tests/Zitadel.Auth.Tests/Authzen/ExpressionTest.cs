using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class ExpressionTest
{
    public class CELSubset
    {
        private static readonly JsonNode Token = JsonNode.Parse("""{"sub":"u"}""")!;
        private static readonly JsonNode Params = JsonNode.Parse("""{"arguments":{"id":"7","list":["a"]}}""")!;

        private static (bool Present, JsonNode? Value) Run(string expression) => ZitadelCelSubset.Instance.Evaluate(expression, Token, Params);

        [Theory]
        [InlineData("$token.sub", "u")]
        [InlineData("$params.arguments.id", "7")]
        [InlineData("literal", "literal")]
        [InlineData("$$x", "$x")]
        public void Fills(string expression, string value)
        {
            var found = Run(expression);
            Assert.True(found.Present);
            Assert.Equal(value, found.Value!.GetValue<string>());
        }

        [Fact]
        public void LeavesAMissingOptionalKeyOut() => Assert.False(Run("$token.?client_id").Present);

        [Theory]
        [InlineData("$token.missing")]
        [InlineData("$token.constructor")]
        [InlineData("$other.x")]
        [InlineData("$token.sub + 'x'")]
        [InlineData("$params.arguments.list[0]")]
        public void Refuses(string expression)
        {
            var error = Assert.Throws<ZitadelAuthException>(() => Run(expression));
            Assert.Equal(("config_invalid", "expression"), (error.Code, error.Field));
        }
    }
}
