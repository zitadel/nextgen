namespace Zitadel.Auth.Spec;

public class PackageSpec
{
    [Fact]
    public void LoadsThroughRequire() =>
        Assert.NotNull(Type.GetType("Zitadel.Auth.ZitadelAuth, Zitadel.Auth"));
}
