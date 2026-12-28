using System.Text;

namespace Zitadel.Auth.Tests;

public class CredentialTest
{
    private static readonly ZitadelClientId Client = ZitadelClientId.From("my client");
    private static readonly ZitadelTokenRequest Request = new("https://a.example/token", new Dictionary<string, string>(),
        new Dictionary<string, string> { ["a"] = "1" });

    [Fact]
    public async Task PublicCredential()
    {
        var made = await new ZitadelPublicCredential(Client).AuthenticateAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal([new("a", "1"), new("client_id", "my client")], made.Body.ToList());
        Assert.Single(Request.Body);
    }

    [Fact]
    public async Task SecretCredential()
    {
        var made = await new ZitadelSecretCredential(Client, ZitadelSecret.From("p:w")).AuthenticateAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal("my+client:p%3Aw", Encoding.UTF8.GetString(Convert.FromBase64String(made.Headers["authorization"][6..])));
        Assert.False(made.Body.ContainsKey("client_secret"));
        var inBody = await new ZitadelSecretCredential(Client, ZitadelSecret.From("pw"), true).AuthenticateAsync(Request, TestContext.Current.CancellationToken);
        Assert.Equal("pw", inBody.Body["client_secret"]);
    }

    [Fact]
    public async Task SignedCredential()
    {
        var signer = ZitadelFakes.Signer();
        var made = await new ZitadelSignedCredential(signer, Client).AuthenticateAsync(Request, TestContext.Current.CancellationToken);
        var claims = await new ZitadelJwt().VerifyAsync(made.Body["client_assertion"], _ => new([signer.PublicKey()]), new ZitadelJwtExpectation());
        Assert.Equal(("my client", "my client", "https://a.example"), (claims.String("iss"), claims.String("sub"), claims.String("aud")));
        Assert.NotNull(claims.String("jti"));
        var other = await new ZitadelSignedCredential(signer).AuthenticateAsync(Request with
        {
            Issuer = "https://issuer.example.com/tenant",
            ClientId = ZitadelClientId.From("app"),
        }, TestContext.Current.CancellationToken);
        var assertion = other.Body["client_assertion"];
        using var header = ZitadelJwt.Record(assertion.Split('.')[0]);
        var peeked = ZitadelJwt.Peek(assertion);
        Assert.Equal(("client-authentication+jwt", "app", "https://issuer.example.com/tenant"),
            (header.RootElement.GetProperty("typ").GetString(), peeked.String("sub"), peeked.String("aud")));
        await Support.CodeAsync("config_invalid", async () => await new ZitadelSignedCredential(signer).AuthenticateAsync(Request));
    }
}
