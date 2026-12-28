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

    private static readonly ZitadelFixedClock Time = new();
    private static readonly ZitadelJwt Jwts = new(clock: Time);
    private static long At(int offset = 0) => Time.Now().ToUnixTimeSeconds() + offset;

    private static async Task<(string Token, Func<string?, ValueTask<IReadOnlyList<ZitadelPublicKey>>> Keys)> SignedAsync(
        System.Text.Json.Nodes.JsonObject claims, System.Text.Json.Nodes.JsonObject? header = null)
    {
        var signer = ZitadelFakes.Signer();
        return (await Jwts.SignAsync(claims, signer, header), _ => new([signer.PublicKey()]));
    }

    private static System.Text.Json.Nodes.JsonObject Json(string text) => System.Text.Json.Nodes.JsonNode.Parse(text)!.AsObject();

    [Fact]
    public async Task CheckTime()
    {
        foreach (var (claims, want, code) in new[]
        {
            ($$"""{"exp":{{At(-100)}}}""", new ZitadelJwtExpectation(), "token_expired"),
            ("{}", new(), "token_invalid"),
            ($$"""{"exp":{{At(100)}},"nbf":{{At(100)}}}""", new(), "token_invalid"),
            ($$"""{"exp":{{At(100)}},"iss":"x"}""", new(Issuer: "i"), "token_invalid"),
            ($$"""{"exp":{{At(100)}},"aud":["x"]}""", new(Audiences: ["a"]), "token_invalid"),
            ($$"""{"exp":{{At(100)}}}""", new(Types: ["at+jwt"]), "token_invalid"),
            ($$"""{"exp":{{At(2000)}},"iat":{{At(500)}}}""", new(), "token_invalid"),
        })
        {
            var (token, keys) = await SignedAsync(Json(claims));
            await Support.CodeAsync(code, () => Jwts.VerifyAsync(token, keys, want));
        }
        var (slightly, found) = await SignedAsync(Json($$"""{"exp":{{At(-10)}},"iat":{{At(10)}}}"""));
        await Jwts.VerifyAsync(slightly, found);
    }

    [Fact]
    public async Task Claims()
    {
        var (token, keys) = await SignedAsync(Json($$"""{"iss":"i","aud":"a","exp":{{At(10)}}}"""), new() { ["typ"] = "at+jwt" });
        Assert.Equal("i", (await Jwts.VerifyAsync(token, keys, new("i", ["a"], ["application/at+jwt"]))).String("iss"));
        foreach (var audience in new[] { "\"a\"", """["b","a"]""" })
        {
            var (one, set) = await SignedAsync(Json($$"""{"aud":{{audience}},"sub":"x","exp":{{At(10)}}}"""));
            Assert.Equal("x", (await Jwts.VerifyAsync(one, set, new(Audiences: ["a"]))).String("sub"));
        }
    }

    [Fact]
    public async Task KeyFileSigner()
    {
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        var signer = new ZitadelKeyFileSigner(new System.Text.Json.Nodes.JsonObject
        {
            ["key"] = rsa.ExportRSAPrivateKeyPem(), ["keyId"] = "7", ["userId"] = "svc",
        }.ToJsonString());
        var token = await Jwts.SignAsync(Json($$"""{"exp":{{At(10)}}}"""), signer, cancellationToken: TestContext.Current.CancellationToken);
        Assert.Equal("svc", signer.Subject);
        await Jwts.VerifyAsync(token, _ => new([signer.PublicKey()]));
        foreach (var content in new[] { "{}", "no json", """{"key":"k","keyId":"1"}""" })
            Support.Field("keyFile", () => new ZitadelKeyFileSigner(content));
    }

    [Fact]
    public async Task ParseRefusesBadTokens()
    {
        byte[] bytes = [251, 255, 254];
        Assert.Equal("-__-", Base64Url.Encode(bytes));
        Assert.True(Base64Url.TryDecode("-__-", out var back));
        Assert.Equal(bytes, back);
        Assert.False(Base64Url.TryDecode("a+b=", out _));
        Assert.True(ZitadelJwt.LooksLike("a.b.c"));
        Assert.False(ZitadelJwt.LooksLike("abc"));
        Support.Code("token_invalid", () => ZitadelJwt.Peek("abc"));
        var (_, keys) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""));
        foreach (var token in new[] { "", "a.b", "a.b.c", "e30.bnVsbA.x" })
            await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(token, keys));
    }

    private static string NewPem(string algorithm)
    {
        if (algorithm.StartsWith("ES", StringComparison.Ordinal))
        {
            using var ec = System.Security.Cryptography.ECDsa.Create(algorithm == "ES384"
                ? System.Security.Cryptography.ECCurve.NamedCurves.nistP384 : System.Security.Cryptography.ECCurve.NamedCurves.nistP256);
            return ec.ExportPkcs8PrivateKeyPem();
        }
        if (algorithm == "EdDSA")
        {
            var key = new Org.BouncyCastle.Crypto.Parameters.Ed25519PrivateKeyParameters(new Org.BouncyCastle.Security.SecureRandom());
            var info = Org.BouncyCastle.Pkcs.PrivateKeyInfoFactory.CreatePrivateKeyInfo(key);
            return System.Security.Cryptography.PemEncoding.WriteString("PRIVATE KEY", info.ToAsn1Object().GetDerEncoded());
        }
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        return rsa.ExportPkcs8PrivateKeyPem();
    }

    [Fact]
    public async Task SignAndVerifyEveryAlgorithm()
    {
        var other = ZitadelFakes.Signer();
        foreach (var name in ZitadelStandardAlgorithms.All.Select(a => a.Name))
        {
            var signer = new ZitadelPemSigner(NewPem(name), name);
            var token = await Jwts.SignAsync(Json($$"""{"sub":"ada","exp":{{At(10)}}}"""), signer, cancellationToken: TestContext.Current.CancellationToken);
            Assert.False(signer.PublicKey().Jwk.ContainsKey("d"));
            Assert.Equal("ada", (await Jwts.VerifyAsync(token, _ => new([signer.PublicKey()]))).String("sub"));
            await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(token, _ => new([other.PublicKey()])));
        }
    }

    [Fact]
    public void SignerRefusesWrongAlgorithm()
    {
        const string bad = "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----";
        Support.Field("signer", () => new ZitadelPemSigner("hello"));
        Support.Field("signer", () => new ZitadelPemSigner(bad));
        Support.Field("decrypter", () => new ZitadelPemDecrypter(bad));
        Support.Code("config_invalid", () => new ZitadelPemSigner(NewPem("ES256"), "RS256"));
    }

    [Fact]
    public void ThumbprintRFC7638Vector()
    {
        const string n = "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw";
        var key = new ZitadelPublicKey(new() { ["kty"] = "RSA", ["n"] = n, ["e"] = "AQAB" }, "RS256");
        Assert.Equal("NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs", ZitadelThumbprint.Of(key));
    }

    [Fact]
    public async Task VerifyRefusesNoneAndCritical()
    {
        var (token, keys) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""));
        var parts = token.Split('.');
        var changed = $"{parts[0]}.{Base64Url.Encode($$"""{"exp":{{At(99)}}}""")}.{parts[2]}";
        var none = $"{Base64Url.Encode("""{"alg":"none"}""")}.{Base64Url.Encode("{}")}.";
        var (other, _) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""));
        foreach (var bad in new[] { changed, none, other, "a.b", "!.!.!" })
            await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(bad, keys));
        var (critical, set) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""), new() { ["crit"] = new System.Text.Json.Nodes.JsonArray("x") });
        await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(critical, set));
        Assert.Equal(["RS256", "PS256", "ES256", "ES384", "EdDSA"], ZitadelStandardAlgorithms.All.Select(a => a.Name));
    }
}
