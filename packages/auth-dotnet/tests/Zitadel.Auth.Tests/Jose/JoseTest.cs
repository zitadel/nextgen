namespace Zitadel.Auth.Tests;

public class JoseTest
{
    public static TheoryData<int, string> Jwe => Vectors.Rows("jwe", "cases");
    public static TheoryData<int, string> Thumbprints => Vectors.Rows("thumbprint", "cases");
    public static TheoryData<int, string> Refused => Vectors.Rows("jwt", "refusedKeys");

    [Theory, MemberData(nameof(Jwe))]
    public async Task JWEVectors(int index, string name)
    {
        var file = Vectors.Load("jwe");
        var one = file["cases"]![index]!;
        var decrypter = one["key"]?.Text() == "ec"
            ? new ZitadelPemDecrypter(file["ecPrivateKeyPem"].Text(), "ECDH-ES+A256KW")
            : new ZitadelPemDecrypter(file["privateKeyPem"].Text());
        string? opened;
        try { opened = await decrypter.DecryptAsync(one["token"].Text()); }
        catch (ZitadelAuthException) { opened = null; }
        Assert.True(one["plaintext"]?.GetValue<string>() == opened, name);
        Ran.Case("jwe", "cases", index);
    }

    [Fact]
    public void PEMDecrypter()
    {
        var weak = Vectors.Load("jwe")["weakPrivateKeyPem"].Text();
        Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => new ZitadelPemDecrypter(weak)).Code);
        Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => new ZitadelPemSigner(weak)).Code);
    }

    [Theory, MemberData(nameof(Thumbprints))]
    public void ThumbprintVectors(int index, string name)
    {
        var one = Vectors.List("thumbprint", "cases")[index]!;
        var jwk = one["jwk"]!.DeepClone().AsObject();
        Assert.True(one["thumbprint"].Text() == ZitadelThumbprint.Of(new(jwk, jwk["alg"].Text())), name);
        Ran.Case("thumbprint", "cases", index);
    }

    [Theory, MemberData(nameof(Refused))]
    public async Task RefusedKeys(int index, string name)
    {
        var file = Vectors.Load("jwt");
        var one = file["refusedKeys"]![index]!;
        var jwk = one["jwk"]!.DeepClone().AsObject();
        var key = new ZitadelPublicKey(jwk, jwk["kty"].Text() == "RSA" ? "RS256" : "ES256");
        var jwt = new ZitadelJwt(clock: Vectors.Clock(file["now"]!.GetValue<long>()));
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(() => jwt.VerifyAsync(one["token"].Text(), _ => new([key])));
        Assert.True(error.Code == "token_invalid", name);
        Ran.Case("jwt", "refusedKeys", index);
    }
}
