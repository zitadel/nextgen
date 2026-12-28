namespace Zitadel.Auth.Tests;

public class SealerTest
{
    [Fact]
    public void OpenSharedVectors()
    {
        var file = Vectors.Load("cookie");
        var sealer = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]);
        foreach (var (at, one) in file["cases"]!.AsArray().Index())
        {
            Assert.Equal(one!["plaintext"].Text(), sealer.Open(one["purpose"].Text(), one["sealed"].Text()));
            Ran.Case("cookie", "cases", at);
        }
    }

    private static ZitadelSecret Secret(char letter) => ZitadelSecret.From(new string(letter, 32));

    [Fact]
    public void SealerNeedsLongSecrets()
    {
        Support.Field("secrets", () => new ZitadelSealer([]));
        Support.Field("secrets", () => new ZitadelSealer([ZitadelSecret.From("short")]));
    }

    [Fact]
    public void SealerRotationAndPurpose()
    {
        var sealer = new ZitadelSealer([Secret('a')]);
        var value = sealer.Seal("session", "text");
        Assert.Equal("text", new ZitadelSealer([Secret('b'), Secret('a')]).Open("session", value));
        var changed = value[..^2] + (value.EndsWith("AA", StringComparison.Ordinal) ? "BB" : "AA");
        Assert.Null(sealer.Open("session", changed));
        Assert.Null(sealer.Open("attempt", value));
        Assert.Null(new ZitadelSealer([Secret('c')]).Open("session", value));
        Assert.Null(sealer.Open("session", "%%"));
    }
}
