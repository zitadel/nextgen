using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class CardTest
{
    private const string Url = McpGate.Url;
    private static readonly ZitadelServerCard Card = new("com.example/todos", "1", "Todos.");

    private static HttpRequestMessage Get(HttpMethod? method = null) => new(method ?? HttpMethod.Get, $"{Url}/server-card");

    public class ServerCardAndCatalog
    {
        [Fact]
        public async Task DescribesTheEndpointAndNothingAboutItsTools()
        {
            var response = ZitadelServerCards.ServerCard(Url, Card)(Get());
            Assert.Equal("*", response.Head("access-control-allow-origin"));
            var body = JsonNode.Parse(await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken))!;
            var want = new JsonObject
            {
                ["name"] = Card.Name,
                ["version"] = Card.Version,
                ["description"] = Card.Description,
                ["remotes"] = new JsonArray(new JsonObject
                {
                    ["type"] = "streamable-http",
                    ["url"] = Url,
                    ["supportedProtocolVersions"] = new JsonArray([.. ZitadelServerCards.ProtocolVersions.Select(v => (JsonNode)v)]),
                }),
            };
            Assert.True(JsonNode.DeepEquals(want, body), body.ToJsonString());
        }

        [Fact]
        public void NamesVersionsThatTheSdkServes() =>
            Assert.Equal(["2026-07-28", "2025-11-25", "2025-06-18"], ZitadelServerCards.ProtocolVersions);

        [Fact]
        public void TakesOnlyGetAndHead() =>
            Assert.Equal(405, (int)ZitadelServerCards.ServerCard(Url, Card)(Get(HttpMethod.Post)).StatusCode);

        [Theory]
        [InlineData("name")]
        [InlineData("version")]
        [InlineData("description")]
        public void NeedsA(string field)
        {
            var card = field switch { "name" => Card with { Name = "" }, "version" => Card with { Version = "" }, _ => Card with { Description = "" } };
            Support.Field("serverCard", () => ZitadelServerCards.ServerCard(Url, card));
        }

        [Fact]
        public async Task ListsTheCards()
        {
            var response = ZitadelServerCards.AiCatalog([new Uri($"{Url}/server-card")])(Get());
            var body = JsonNode.Parse(await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken))!;
            Assert.Equal($"{Url}/server-card", body["entries"]![0]!["url"].Text());
        }
    }
}
