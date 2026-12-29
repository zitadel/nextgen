using System.Diagnostics;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class MessageTest
{
    private static JsonNode? Read(string text) => Protocol.ParseStrict(Encoding.UTF8.GetBytes(text));

    public static TheoryData<string> Refusals => new()
    {
        """{"a":1,"a":2}""",
        """{"method":"x","Method":"y"}""",
        """{"params":{"NAME":"x"}}""",
        """{"params":{"arguments":{"Name":"a","name":"b"}}}""",
        """{"params":{"arguments":{"\u017fize":1}}}""",
        """{"params":{"Arguments":{}}}""",
        new string('[', 65) + new string(']', 65),
        "{",
    };

    public static TheoryData<string> MalformedMessages => new()
    {
        """[{"method":"ping"}]""",
        """{"method":"ping","method":"tools/call"}""",
        """{"method":"ping","Method":"tools/call"}""",
        """{"Method":"tools/call"}""",
        """{"method":"tools/call","params":{"Name":"x"}}""",
        """{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}""",
        """{"method":1}""",
        """{"method":"ping"} {}""",
        "",
    };

    public static TheoryData<string> OutOfRangeArgumentNumbers => new()
    {
        "9007199254740993",
        "9007199254740993.0",
        "1.00000000000000001",
        "1e-400",
        "1.5e-9223372036854775808",
    };

    public static TheoryData<string> LosingFractions => new()
    {
        "1.0000000000000001",
        "0.1000000000000000000001",
        "1.5000000000000001e0",
    };

    [Theory]
    [MemberData(nameof(Refusals))]
    public void Refuses(string text) => Assert.True(Record.Exception(() => Read(text)) is not null, text);

    [Fact]
    public void KeepsTheCaseOfToolArguments()
    {
        const string body = """{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}""";
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse(body), Read(body)));
    }

    [Theory]
    [MemberData(nameof(MalformedMessages))]
    public void RefusesMalformedMessages(string bad) => Assert.True(Record.Exception(() => Read(bad)) is not null, bad);

    [Theory]
    [MemberData(nameof(OutOfRangeArgumentNumbers))]
    public void RefusesTheArgumentNumber(string number) =>
        Assert.Throws<JsonException>(() => Read("""{"params":{"arguments":{"n":""" + number + """}}}"""));

    [Theory]
    [MemberData(nameof(LosingFractions))]
    public void RefusesTheFractionThatLosesDigits(string number) =>
        Assert.Throws<JsonException>(() => Read("""{"params":{"arguments":{"n":""" + number + """}}}"""));

    [Fact]
    public void RefusesANumberThatLosesDigitsOutsideTheArguments() =>
        Assert.Throws<JsonException>(() => Read("""{"params":{"_meta":{"id":9007199254740993}}}"""));

    [Fact]
    public void RefusesATaskIdThatIsANumber() =>
        Assert.Throws<JsonException>(() => Read("""{"method":"tasks/get","params":{"taskId":1}}"""));

    [Fact]
    public void KeepsExactArgumentNumbers()
    {
        const string numbers = """{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}""";
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse(numbers), Read(numbers)));
    }

    [Fact]
    public void RefusesAStringThatNeverEnds()
    {
        var clock = Stopwatch.StartNew();
        Assert.Throws<JsonException>(() => Read("\"" + string.Concat(Enumerable.Repeat("\\\"", 100_000))));
        Assert.True(clock.ElapsedMilliseconds < 1000);
    }

    [Fact]
    public void ABatchIsReadHere()
    {
        // A batch is read here and refused by the endpoint, where Node refuses it while parsing.
        Assert.IsType<JsonArray>(Read("""[{"method":"ping"}]"""));
    }
}
