using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class ClientTest
{
    [Fact]
    public async Task TheClientSecretGoesOnlyToAllowedServers()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config() with { ClientSecret = ZitadelSecret.From("app-secret") }, issuer.Options());
        var client = new ZitadelMcpClient(auth, new() { AllowedServers = [new Uri("https://tools.example.com")] });
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(() =>
            client.ConnectServiceAsync(ZitadelResourceUrl.From("https://other.example.com/mcp"), TestContext.Current.CancellationToken));
        Assert.Equal(("config_invalid", "allowedServers"), (error.Code, error.Field));
        Assert.Empty(issuer.Requests);
    }
}
