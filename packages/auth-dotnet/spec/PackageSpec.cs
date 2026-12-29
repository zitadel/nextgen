namespace Zitadel.Auth.Spec;

public class PackageSpec
{
    [Fact]
    public void TheBuiltLibraryLoadsByItsName() =>
        Assert.NotNull(Type.GetType("Zitadel.Auth.ZitadelAuth, Zitadel.Auth"));
}
