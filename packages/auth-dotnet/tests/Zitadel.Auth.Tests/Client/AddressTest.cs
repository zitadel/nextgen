using System.Net;
using System.Net.Sockets;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class AddressTest
{
    public static TheoryData<string> SharedPrivate => new()
    {
        "0.0.0.0", "0.1.2.3", "10.0.0.1", "100.64.0.1", "100.100.100.200", "127.0.0.1", "169.254.169.254", "172.16.0.1",
        "192.0.0.192", "192.0.2.1", "192.88.99.1", "192.168.1.1", "198.18.0.1", "198.19.255.1", "198.51.100.1", "203.0.113.1",
        "224.0.0.1", "240.0.0.1", "255.255.255.255", "::", "::1", "::127.0.0.1", "::ffff:127.0.0.1", "64:ff9b::a9fe:a9fe",
        "64:ff9b:1::a00:1", "100::1", "2001::1", "2001:db8::1", "2002:7f00:1::", "3fff::1", "fc00::1", "fd00::1", "fe80::1",
        "fec0::1", "ff02::1",
    };

    public static TheoryData<string> SharedPublic => new()
    {
        "1.1.1.1", "8.8.8.8", "100.128.0.1", "193.0.0.1", "2001:4860:4860::8888", "2606:4700:4700::1111",
    };

    public static TheoryData<string> SpecialAddresses => new()
    {
        "::7f00:1",
        "0:0:0:0:0:ffff:127.0.0.1",
        "64:ff9b::7f00:1",
        "64:ff9b:1::a00:1",
        "2002:7f00:1::",
        "2001:0:4136:e378::1",
        "2001:db8::1",
        "3fff::1",
        "fec0::1",
        "ff02::1",
        "100::1",
        "192.0.0.192",
        "192.0.2.1",
        "192.88.99.1",
        "198.18.0.1",
        "198.19.255.255",
        "198.51.100.1",
        "203.0.113.1",
        "224.0.0.1",
        "240.0.0.1",
        "255.255.255.255",
        "not an address",
        "fe80::1%en0",
    };

    [Theory]
    [MemberData(nameof(SharedPrivate))]
    public void RefusesTheSharedAddress(string address) => Assert.True(ZitadelAddresses.IsPrivate(address), address);

    [Theory]
    [MemberData(nameof(SharedPublic))]
    public void AllowsTheSharedAddress(string address) => Assert.False(ZitadelAddresses.IsPrivate(address), address);

    [Theory]
    [InlineData("127.0.0.1")]
    [InlineData("10.1.2.3")]
    [InlineData("169.254.169.254")]
    [InlineData("::1")]
    [InlineData("fd00::1")]
    [InlineData("::ffff:7f00:1")]
    public void Refuses(string address) => Assert.True(ZitadelAddresses.IsPrivate(address), address);

    [Theory]
    [MemberData(nameof(SpecialAddresses))]
    public void RefusesTheSpecialAddress(string address) => Assert.True(ZitadelAddresses.IsPrivate(address), address);

    [Theory]
    [InlineData("93.184.216.34")]
    [InlineData("172.32.0.1")]
    [InlineData("2606:4700::1111")]
    public void Takes(string address) => Assert.False(ZitadelAddresses.IsPrivate(address), address);

    [Fact]
    public async Task GivesTheAddressesOfAHost() =>
        Assert.Equal(["127.0.0.1"], (await Dns.GetHostAddressesAsync("127.0.0.1", TestContext.Current.CancellationToken)).Select(a => a.ToString()));

    [Fact]
    public async Task RefusesThePrivateAddressAtConnectTimeAndSendsNothing()
    {
        var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        try
        {
            var port = ((IPEndPoint)listener.LocalEndpoint).Port;
            using var client = new HttpClient(ZitadelAddresses.CheckedHandler());
            using var request = new HttpRequestMessage(HttpMethod.Get, $"http://localhost:{port}/token");
            request.Headers.Authorization = new("Bearer", "secret");
            await Assert.ThrowsAnyAsync<HttpRequestException>(() => client.SendAsync(request, TestContext.Current.CancellationToken));
            Assert.False(listener.Pending());
        }
        finally
        {
            listener.Stop();
        }
    }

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
