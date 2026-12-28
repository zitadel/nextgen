using System.Globalization;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>Evaluates one COAZ expression against the token and the parameters of a call.</summary>
public interface IZitadelExpressionEvaluator
{
    (bool Present, JsonNode? Value) Evaluate(string expression, JsonNode? token, JsonNode? parameters);
}

/// <summary>The literals and member paths of CEL that COAZ mappings need. Anything else is refused.</summary>
public sealed partial class ZitadelCelSubset : IZitadelExpressionEvaluator
{
    public static ZitadelCelSubset Instance { get; } = new();

    [GeneratedRegex("""^('[^'\\]*'|"[^"\\]*")\z""")]
    private static partial Regex Quoted();
    [GeneratedRegex(@"^-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?\z")]
    private static partial Regex Number();
    [GeneratedRegex(@"^\$(token|params)((?:\.\??[A-Za-z_][A-Za-z0-9_]*)+)\z")]
    private static partial Regex Path();

    public (bool Present, JsonNode? Value) Evaluate(string expression, JsonNode? token, JsonNode? parameters)
    {
        if (!expression.StartsWith('$')) return (true, expression);
        if (expression.StartsWith("$$", StringComparison.Ordinal)) return (true, expression[1..]);
        var literal = expression[1..];
        if (literal is "true" or "false") return (true, literal == "true");
        if (literal == "null") return (true, null);
        if (Quoted().IsMatch(literal)) return (true, literal[1..^1]);
        if (Number().IsMatch(literal)) return (true, JsonNode.Parse(double.Parse(literal, CultureInfo.InvariantCulture).ToString("R", CultureInfo.InvariantCulture)));
        var found = Path().Match(expression);
        if (!found.Success) throw ZitadelAuthException.Config("expression");
        var value = found.Groups[1].Value == "token" ? token : parameters;
        foreach (var step in found.Groups[2].Value[1..].Split('.'))
        {
            var optional = step.StartsWith('?');
            var name = optional ? step[1..] : step;
            if (value is not JsonObject members || !members.TryGetPropertyValue(name, out var next))
            {
                if (optional) return (false, null);
                throw ZitadelAuthException.Config("expression");
            }
            value = next;
        }
        return (true, value?.DeepClone());
    }
}
