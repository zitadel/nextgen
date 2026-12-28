using System.Globalization;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;

namespace Zitadel.Auth.Mcp;

public sealed record ZitadelCoazResource(string Type, string Id);

public sealed record ZitadelCoazEvaluation(string Action, ZitadelCoazResource Resource, JsonObject? Context = null)
{
    internal JsonObject ToJson()
    {
        var value = new JsonObject
        {
            ["action"] = new JsonObject { ["name"] = Action },
            ["resource"] = new JsonObject { ["type"] = Resource.Type, ["id"] = Resource.Id },
        };
        if (Context is not null) value["context"] = Context.DeepClone();
        return value;
    }
}

/// <summary>Turns an MCP message into the questions for a policy decision point.</summary>
internal static partial class ZitadelCoaz
{
    private static ZitadelAuthException Invalid() => ZitadelAuthException.Config("coaz");

    [GeneratedRegex(@"^(\$\$.*|\$(token|params)((\.\??[A-Za-z_][A-Za-z0-9_]*)+)|[^$].*|)\z", RegexOptions.Singleline)]
    private static partial Regex ExpressionText();

    public static bool NeedsDecision(string? method) =>
        method is not null && method is not ("initialize" or "ping" or "server/discover") && !method.StartsWith("notifications/", StringComparison.Ordinal);

    public static IReadOnlyList<ZitadelEvaluation>? Questions(ZitadelPrincipal principal, JsonObject message,
        IReadOnlyList<JsonNode> mappings, IReadOnlyList<string> audiences, IZitadelExpressionEvaluator? evaluator = null)
    {
        var parameters = Json.Object(message["params"]);
        var claims = principal.Claims.Json.ValueKind == JsonValueKind.Object ? JsonObject.Create(principal.Claims.Json)! : [];
        if (mappings.Count > 0)
            return [.. mappings.SelectMany(QuestionsOfMapping).Select(q => Fill(q, claims, parameters, evaluator))];
        var server = Json.Text(claims["aud"]) ?? audiences.FirstOrDefault(a => principal.Claims.Strings("aud").Contains(a)) ?? audiences[0];
        var method = Json.Text(message["method"]) ?? "";
        ZitadelEvaluation[] Question(string type, JsonNode? id, params (string, JsonNode?)[] extra)
        {
            var context = new JsonObject();
            if (principal.ClientId is { } agent) context["agent"] = agent.Value;
            foreach (var (name, value) in extra) context[name] = value?.DeepClone();
            var text = Json.Text(id) ?? (id?.GetValueKind() == JsonValueKind.Number ? Number(id.AsValue()) : id?.ToJsonString()) ?? "";
            return [new(new("identity", principal.Id.Value), method, new(type, text), context)];
        }
        var reference = Json.Object(parameters["ref"]);
        return method switch
        {
            "tools/list" or "resources/list" or "resources/templates/list" or "prompts/list" or "tasks/list" => Question("mcp_server", server),
            "logging/setLevel" => Question("mcp_server", server, ("level", parameters["level"])),
            "tools/call" => Question("tool", parameters["name"]),
            "prompts/get" => Question("prompt", parameters["name"]),
            "resources/read" or "resources/subscribe" or "resources/unsubscribe" => Question("resource", parameters["uri"]),
            "completion/complete" => Json.Text(reference["type"]) == "ref/prompt"
                ? Question("prompt", reference["name"]) : Question("resource", reference["uri"]),
            "tasks/get" or "tasks/result" or "tasks/cancel" => Question("task", parameters["taskId"]),
            "subscriptions/listen" => parameters.ContainsKey("notifications")
                ? Question("mcp_server", server, ("notifications", parameters["notifications"]))
                : Question("mcp_server", server),
            _ => null,
        };
    }

    public static HttpResponseMessage Error(JsonNode? id, int code) => Json.Response(new JsonObject
    {
        ["jsonrpc"] = "2.0",
        ["id"] = id?.DeepClone(),
        ["error"] = new JsonObject { ["code"] = code, ["message"] = code == -32602 ? ZitadelErrorCode.ConfigInvalid : ZitadelErrorCode.PermissionMissing },
    });

    public static IReadOnlyList<JsonObject> QuestionsOfMapping(JsonNode? mapping)
    {
        var top = mapping as JsonObject ?? [];
        var hasEvaluation = top.ContainsKey("evaluation");
        List<JsonObject> list;
        if (hasEvaluation && top.Count == 1)
        {
            list = [(top["evaluation"] as JsonObject)?.DeepClone().AsObject() ?? throw Invalid()];
        }
        else if (!hasEvaluation && top["evaluations"] is JsonArray { Count: > 0 } all
            && all.All(one => one is not JsonObject o || !o.ContainsKey("subject")))
        {
            list = [.. all.Select(one =>
            {
                var merged = top.DeepClone().AsObject();
                merged.Remove("evaluations");
                foreach (var (key, value) in one as JsonObject ?? []) merged[key] = value?.DeepClone();
                return merged;
            })];
        }
        else
        {
            throw Invalid();
        }
        foreach (var one in list) Check(one);
        return list;
    }

    private static void CheckValues(JsonNode? value)
    {
        switch (value)
        {
            case JsonObject o:
                foreach (var (_, item) in o) CheckValues(item);
                break;
            case JsonArray a:
                foreach (var item in a) CheckValues(item);
                break;
            default:
                if (Json.Text(value) is { } text && !ExpressionText().IsMatch(text)) throw Invalid();
                break;
        }
    }

    public static void Check(JsonObject evaluation)
    {
        var action = evaluation["action"] as JsonObject;
        var resource = evaluation["resource"] as JsonObject;
        if (Json.Text(action?["name"]) is null || Json.Text(resource?["type"]) is null || Json.Text(resource?["id"]) is null
            || evaluation.Any(m => m.Key is not ("subject" or "action" or "resource" or "context"))
            || (evaluation.ContainsKey("subject") && Json.Text((evaluation["subject"] as JsonObject)?["id"]) != "$token.sub"))
            throw Invalid();
        CheckValues(evaluation);
    }

    /// <summary>A number as text, as JavaScript writes it, so 1.0 and 1e3 are the IDs 1 and 1000.</summary>
    private static string Number(JsonValue value)
    {
        var number = double.Parse(value.ToJsonString(), NumberStyles.Float, CultureInfo.InvariantCulture);
        if (number == 0) return "0";
        // The shortest digits that give the number, and the place of the decimal point in them.
        var parts = Math.Abs(number).ToString("R", CultureInfo.InvariantCulture).Split('E');
        var whole = parts[0].IndexOf('.') is var dot and >= 0 ? dot : parts[0].Length;
        var all = parts[0].Replace(".", "", StringComparison.Ordinal);
        var digits = all.Trim('0');
        var point = whole - (all.Length - all.TrimStart('0').Length) + (parts.Length > 1 ? int.Parse(parts[1], CultureInfo.InvariantCulture) : 0);
        var text = digits.Length <= point && point <= 21 ? digits + new string('0', point - digits.Length)
            : point is > 0 and <= 21 ? $"{digits[..point]}.{digits[point..]}"
            : point is > -6 and <= 0 ? $"0.{new string('0', -point)}{digits}"
            : $"{digits[0]}{(digits.Length > 1 ? $".{digits[1..]}" : "")}e{(point > 0 ? "+" : "")}{point - 1}";
        return number < 0 ? $"-{text}" : text;
    }

    public static ZitadelEvaluation Fill(JsonObject evaluation, JsonObject token, JsonObject parameters, IZitadelExpressionEvaluator? evaluator = null)
    {
        evaluator ??= ZitadelCelSubset.Instance;
        Check(evaluation);
        string Text(string expression)
        {
            var (present, value) = evaluator.Evaluate(expression, token, parameters);
            var text = present && value is JsonValue v
                ? v.GetValueKind() switch { JsonValueKind.String => v.GetValue<string>(), JsonValueKind.Number => Number(v), _ => null }
                : null;
            return string.IsNullOrEmpty(text) ? throw Invalid() : text;
        }
        (bool, JsonNode?) Filled(JsonNode? value)
        {
            if (Json.Text(value) is { } s)
                return s.StartsWith('$') ? evaluator.Evaluate(s, token, parameters) : (true, JsonValue.Create(s));
            if (value is JsonArray a)
                return (true, new JsonArray([.. a.Select(Filled).Where(f => f.Item1).Select(f => f.Item2)]));
            if (value is JsonObject o)
            {
                var result = new JsonObject();
                foreach (var (key, item) in o)
                {
                    var (present, filled) = Filled(item);
                    if (present) result[key] = filled;
                }
                return (true, result);
            }
            return (true, value?.DeepClone());
        }
        var type = Json.Text((evaluation["subject"] as JsonObject)?["type"]) ?? "identity";
        var resource = evaluation["resource"]!.AsObject();
        return new(new(type, Text("$token.sub")), Text(Json.Text(evaluation["action"]!["name"])!),
            new(Text(Json.Text(resource["type"])!), Text(Json.Text(resource["id"])!)),
            Filled(evaluation["context"] ?? new JsonObject()).Item2 as JsonObject ?? []);
    }
}
