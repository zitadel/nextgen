using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class MessageTest
{
    private static JsonNode? Read(string text) => Protocol.ParseStrict(Encoding.UTF8.GetBytes(text));

    private static void Refused(params string[] texts)
    {
        foreach (var text in texts) Assert.True(Record.Exception(() => Read(text)) is not null, text);
    }

    [Fact]
    public void ParseAgreesWithTheServer() => Refused("""{"a":1,"a":2}""", """{"method":"x","Method":"y"}""", """{"params":{"NAME":"x"}}""",
        """{"params":{"arguments":{"Name":"a","name":"b"}}}""", """{"params":{"arguments":{"\u017fize":1}}}""", """{"params":{"Arguments":{}}}""",
        new string('[', 65) + new string(']', 65), "{");

    [Fact]
    public void Parse()
    {
        const string body = """{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}""";
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse(body), Read(body)));
        Refused("""[{"method":"ping"}]""".Replace("[", "").Replace("]", " {}"), """{"method":"ping","method":"tools/call"}""",
            """{"method":"ping","Method":"tools/call"}""", """{"Method":"tools/call"}""", """{"method":"tools/call","params":{"Name":"x"}}""",
            """{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}""", """{"method":1}""", """{"method":"ping"} {}""", "");
        // A batch is read here and refused by the endpoint.
        Assert.IsType<JsonArray>(Read("""[{"method":"ping"}]"""));
        var clock = System.Diagnostics.Stopwatch.StartNew();
        Refused("\"" + string.Concat(Enumerable.Repeat("\\\"", 100_000)));
        Assert.True(clock.ElapsedMilliseconds < 1000);
    }

    [Fact]
    public void ParseKeepsOnlyExactNumbers()
    {
        Refused("""{"params":{"arguments":{"n":9007199254740993}}}""", """{"params":{"arguments":{"n":9007199254740993.0}}}""",
            """{"params":{"arguments":{"n":1.00000000000000001}}}""", """{"params":{"arguments":{"n":1e-400}}}""", """{"params":{"arguments":{"n":1.5e-9223372036854775808}}}""",
            """{"params":{"arguments":{"n":1.0000000000000001}}}""", """{"params":{"arguments":{"n":0.1000000000000000000001}}}""",
            """{"params":{"arguments":{"n":1.5000000000000001e0}}}""", """{"params":{"_meta":{"id":9007199254740993}}}""",
            """{"method":"tasks/get","params":{"taskId":1}}""");
        const string numbers = """{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}""";
        Assert.NotNull(Read(numbers));
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse(numbers), Read(numbers)));
    }
}
