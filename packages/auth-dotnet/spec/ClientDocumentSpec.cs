using System.Text.Json;
using Microsoft.AspNetCore.Builder;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Spec;

public class ClientDocumentSpec
{
    private static readonly ZitadelClientInfo Info = new("Orders", [new Uri("https://app.example.com/callback")]);

    private const string Address = "https://app.example.com/oauth/client.json";

    private static Task<App> Serving() => App.StartAsync(map: (web, _, _) =>
        web.MapGet("/oauth/client.json", () => Microsoft.AspNetCore.Http.Results.Content(new ZitadelClientDocument(new Uri(Address), Info).ToJson(), "application/json")));

    [Fact]
    public async Task IsServedAtItsOwnAddress()
    {
        await using var app = await Serving();
        var (response, body) = await app.GetAsync("/oauth/client.json");
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        using var got = JsonDocument.Parse(body);
        Assert.Equal(Address, got.RootElement.GetProperty("client_id").GetString());
    }

    [Theory]
    [InlineData("http://app.example.com/client.json")]
    [InlineData("https://app.example.com")]
    public void CannotUseEachAddressAsClientId(string address) =>
        Assert.Equal(ZitadelErrorCode.ConfigInvalid,
            Assert.Throws<ZitadelAuthException>(() => new ZitadelClientDocument(new Uri(address), Info)).Code);

    [Fact]
    public async Task ServesTheDocumentOnlyForReading()
    {
        await using var app = await Serving();
        Assert.True((int)(await app.SendAsync(HttpMethod.Post, "/oauth/client.json")).StatusCode >= 400);
    }
}
