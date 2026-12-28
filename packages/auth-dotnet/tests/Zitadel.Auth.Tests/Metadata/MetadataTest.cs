namespace Zitadel.Auth.Tests;

public class MetadataTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("metadata", "cases");

    [Theory, MemberData(nameof(Cases))]
    public void MetadataVectors(int index, string name)
    {
        var one = Vectors.List("metadata", "cases")[index]!;
        string? code = null;
        try { ZitadelServerMetadata.Parse(one["document"].Element(), one["issuer"].Text()); }
        catch (ZitadelAuthException error) { code = error.Code; }
        Assert.True(one["error"]?.GetValue<string>() == code, $"{name}: {code}");
        Ran.Case("metadata", "cases", index);
    }
}
