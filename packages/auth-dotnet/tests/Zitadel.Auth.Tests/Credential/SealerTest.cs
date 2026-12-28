namespace Zitadel.Auth.Tests;

public class SealerTest
{
    [Fact]
    public void OpenSharedVectors()
    {
        var file = Vectors.Load("cookie");
        var sealer = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]);
        foreach (var one in file["cases"]!.AsArray())
            Assert.Equal(one!["plaintext"].Text(), sealer.Open(one["purpose"].Text(), one["sealed"].Text()));
        Ran.All("cookie", "cases");
    }
}
