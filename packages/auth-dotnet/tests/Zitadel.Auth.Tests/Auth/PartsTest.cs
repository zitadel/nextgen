namespace Zitadel.Auth.Tests;

public class PartsTest
{
    // .NET has no decorator: the options replace the parts.
    [Fact]
    public void PartsHaveDefaultsAndADecoratorSeesThem()
    {
        var issuer = new ZitadelFakeIssuer();
        var parts = AuthParts.Of(issuer.Config(), new());
        Assert.NotNull(parts.Services.Cache);
        Assert.NotNull(parts.Services.Locker);
        Assert.NotNull(parts.Credential);
        Assert.NotNull(parts.Dialect);
        var credential = new ZitadelPublicCredential(ZitadelClientId.From("c"));
        Assert.Same(credential, new ZitadelAuth(issuer.Config(), new() { Credential = credential }).Credential);
    }
}
