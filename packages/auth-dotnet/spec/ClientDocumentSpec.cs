using System.Text.Json;
using Microsoft.AspNetCore.Builder;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Spec;

public class ClientDocumentSpec
{
    private static readonly ZitadelClientInfo Info = new("Orders", [new Uri("https://app.example.com/callback")]);

    [Fact]
    public async Task TheClientDocumentIsServed()
    {
        const string address = "https://app.example.com/oauth/client.json";
        var document = new ZitadelClientDocument(new Uri(address), Info);
        await using var app = await App.StartAsync(map: (web, _, _) =>
            web.MapGet("/oauth/client.json", () => Microsoft.AspNetCore.Http.Results.Content(document.ToJson(), "application/json")));
        var (response, body) = await app.GetAsync("/oauth/client.json");
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        using var got = JsonDocument.Parse(body);
        Assert.Equal(address, got.RootElement.GetProperty("client_id").GetString());
    }

    [Theory]
    [InlineData("http://app.example.com/client.json")]
    [InlineData("https://app.example.com")]
    public void AClientDocumentNeedsAnAddressThatCanBeAClientId(string address) =>
        Assert.Equal(ZitadelErrorCode.ConfigInvalid,
            Assert.Throws<ZitadelAuthException>(() => new ZitadelClientDocument(new Uri(address), Info)).Code);
}
