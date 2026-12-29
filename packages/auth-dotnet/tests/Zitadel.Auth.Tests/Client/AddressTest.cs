using System.Net;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class AddressTest
{
    [Theory]
    [InlineData("::7f00:1")]
    [InlineData("0:0:0:0:0:ffff:127.0.0.1")]
    [InlineData("64:ff9b::7f00:1")]
    [InlineData("2001:0:4136:e378::1")]
    [InlineData("198.19.255.255")]
    [InlineData("not an address")]
    [InlineData("fe80::1%en0")]
    public void RefusesTheSpecialAddress(string address) => Assert.True(ZitadelAddresses.IsPrivate(address), address);

    [Fact]
    public async Task RefusesAPrivateAddressBeforeAnyRequestIsSent()
    {
        var requests = new List<string>();
        var issuer = new ZitadelFakeIssuer();
        var http = new Stub(request =>
        {
            requests.Add(request.RequestUri!.ToString());
            return Task.FromResult(new HttpResponseMessage(HttpStatusCode.NotFound));
        });
        var client = new ZitadelMcpClient(new ZitadelAuth(issuer.Config(), issuer.Options() with { Http = http }),
            new() { Store = new ZitadelMemoryTokenStore(issuer.Clock) });
        await Support.CodeAsync("server_refused", () => client.ConnectAsync(ZitadelResourceUrl.From("https://127.0.0.1/mcp"), "ada", TestContext.Current.CancellationToken));
        Assert.Empty(requests);
    }
}
