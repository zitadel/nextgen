namespace Zitadel.Auth.Tests;

public class PartsTest
{
    [Fact]
    public void FillsEveryPartWithADefault()
    {
        var parts = AuthParts.Of(new ZitadelFakeIssuer().Config(), new());
        Assert.NotNull(parts.Services.Cache);
        Assert.NotNull(parts.Services.Locker);
        Assert.NotNull(parts.Credential);
        Assert.NotNull(parts.Dialect);
    }

    [Fact]
    public void UsesThePartThatAnOptionNames()
    {
        var credential = new ZitadelPublicCredential(ZitadelClientId.From("c"));
        Assert.Same(credential, new ZitadelAuth(new ZitadelFakeIssuer().Config(), new() { Credential = credential }).Credential);
    }
}
