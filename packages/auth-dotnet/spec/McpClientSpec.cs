using Zitadel.Auth.Mcp;
using static Zitadel.Auth.Spec.McpServerSpec;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class McpClientSpec
{
    private static ZitadelMcpClient Client(App app) => new(app.Auth, new() { AppClientServers = [app.Url] });

    [Fact]
    public async Task AnAgentLogsInBeforeItCallsAnMcpServer()
    {
        await using var app = await ServeAsync(new() { AllowedPrivateHosts = ["127.0.0.1", "localhost"] });
        var server = ZitadelResourceUrl.From(app.Url + "/mcp");
        var client = Client(app);
        var refused = await Throws(ZitadelErrorCode.LoginRequired, () => client.ConnectAsync(server, "ada"));
        using var stop = new HttpClient(new SocketsHttpHandler { AllowAutoRedirect = false });
        var atServer = await stop.GetAsync(refused.LoginUrl);
        using var callback = new HttpRequestMessage(HttpMethod.Get, atServer.Headers.Location);
        await client.FinishAsync(callback, "ada");
        using var connected = await client.ConnectAsync(server, "ada");
        await CallAsync(connected, server.Value);
    }

    [Fact]
    public async Task AnAgentRefusesALoginServerThatIsNotAllowed()
    {
        await using var app = await ServeAsync(new() { AllowedPrivateHosts = ["127.0.0.1", "localhost"] });
        var client = new ZitadelMcpClient(app.Auth, new() { AppClientServers = [app.Url], AllowedIssuers = [ZitadelIssuer.From("https://other.example.com")] });
        await Throws(ZitadelErrorCode.IssuerNotAllowed, () => client.ConnectAsync(ZitadelResourceUrl.From(app.Url + "/mcp"), "ada"));
    }

    [Fact]
    public async Task AnAgentDoesNotCallALoginServerOnAPrivateAddress()
    {
        await using var app = await ServeAsync();
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(
            () => Client(app).ConnectAsync(ZitadelResourceUrl.From(app.Url + "/mcp"), "ada"));
        Assert.Null(error.LoginUrl);
    }
}
