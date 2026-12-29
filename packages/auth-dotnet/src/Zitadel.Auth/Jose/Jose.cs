using System.Buffers.Text;
using System.Formats.Asn1;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

public sealed record ZitadelPublicKey(JsonObject Jwk, string Algorithm, ZitadelKeyId? KeyId = null);

public interface IZitadelSigner
{
    ValueTask<byte[]> SignAsync(byte[] data, CancellationToken cancellationToken = default);
    ZitadelPublicKey PublicKey();
}

public interface IZitadelAlgorithm
{
    string Name { get; }
    bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature);
}

public interface IZitadelDecrypter
{
    ValueTask<string> DecryptAsync(string token, CancellationToken cancellationToken = default);
}

/// <summary>The claims of a token. Read them only after the token was verified, except where a method says otherwise.</summary>
public sealed class ZitadelClaims
{
    public ZitadelClaims(JsonElement json) => Json = json.ValueKind == JsonValueKind.Undefined ? default : json.Clone();
    public JsonElement Json { get; }

    public JsonElement? Get(string name) =>
        Json.ValueKind == JsonValueKind.Object && Json.TryGetProperty(name, out var value) ? value : null;

    public string? String(string name) => Get(name) is { ValueKind: JsonValueKind.String } value ? Text(value) : null;

    private static string Text(JsonElement value)
    {
        try
        {
            return value.GetString()!;
        }
        catch (InvalidOperationException)
        {
            return "\uFFFD";
        }
    }

    public long? Time(string name) => Get(name) is { ValueKind: JsonValueKind.Number } value
        && value.GetDouble() is var number && Math.Abs(number) < 1e15 ? (long)number : null;

    /// <summary>A string claim, or the strings of a list claim.</summary>
    public IReadOnlyList<string> Strings(string name) => Get(name) switch
    {
        { ValueKind: JsonValueKind.String } one => [Text(one)],
        { ValueKind: JsonValueKind.Array } many => [.. many.EnumerateArray().Where(e => e.ValueKind == JsonValueKind.String).Select(Text)],
        _ => [],
    };

    public override string ToString() => "ZitadelClaims";
}

public sealed record ZitadelJwtExpectation(string? Issuer = null, IReadOnlyList<string>? Audiences = null,
    IReadOnlyList<string>? Types = null, bool RequireExpiry = true);

/// <summary>The built-in signature algorithms: RS256, PS256, ES256 and ES384. .NET has no Ed25519, so EdDSA is your own <see cref="IZitadelAlgorithm"/>.</summary>
public static class ZitadelStandardAlgorithms
{
    private sealed class Standard(string name) : IZitadelAlgorithm
    {
        public string Name => name;

        public bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature)
        {
            if (key.Algorithm != name || !Jwk.Usable(key.Jwk)) return false;
            try
            {
                var jwk = key.Jwk;
                byte[] Part(string part) => Base64Url.Decode(Jwk.Text(jwk, part));
                var kty = Jwk.Text(jwk, "kty");
                switch (name)
                {
                    case "RS256" or "PS256" when kty == "RSA":
                        using (var rsa = RSA.Create(new RSAParameters { Modulus = Part("n"), Exponent = Part("e") }))
                            return rsa.KeySize >= 2048 && rsa.VerifyData(data, signature, HashAlgorithmName.SHA256,
                                name == "RS256" ? RSASignaturePadding.Pkcs1 : RSASignaturePadding.Pss);
                    case "ES256" when kty == "EC" && Jwk.Text(jwk, "crv") == "P-256":
                    case "ES384" when kty == "EC" && Jwk.Text(jwk, "crv") == "P-384":
                        using (var ec = ECDsa.Create(new ECParameters
                        {
                            Curve = name == "ES256" ? ECCurve.NamedCurves.nistP256 : ECCurve.NamedCurves.nistP384,
                            Q = new ECPoint { X = Part("x"), Y = Part("y") },
                        }))
                            return ec.VerifyData(data, signature, name == "ES256" ? HashAlgorithmName.SHA256 : HashAlgorithmName.SHA384);
                    default:
                        return false;
                }
            }
            catch (Exception error) when (error is CryptographicException or ArgumentException or FormatException)
            {
                return false;
            }
        }
    }

    public static IReadOnlyList<IZitadelAlgorithm> All { get; } =
        [.. new[] { "RS256", "PS256", "ES256", "ES384" }.Select(name => new Standard(name))];
}

internal static class Jwk
{
    public static string? Text(JsonObject jwk, string name) =>
        jwk.TryGetPropertyValue(name, out var node) && node is JsonValue value && value.TryGetValue(out string? text) ? text : null;

    /// <summary>A public key with well formed members. A private member makes it unusable.</summary>
    public static bool Usable(JsonObject jwk)
    {
        if (new[] { "d", "p", "q", "dp", "dq", "qi", "oth", "k" }.Any(jwk.ContainsKey)) return false;
        int Size(string name) => Base64Url.TryDecode(Text(jwk, name), out var bytes) ? bytes.Length : -1;
        switch (Text(jwk, "kty"))
        {
            case "RSA":
                if (!Base64Url.TryDecode(Text(jwk, "e"), out var e) || e.SkipWhile(b => b == 0).Count() > 4) return false;
                var exponent = e.Aggregate(0L, (sum, b) => (sum * 256) + b);
                return Size("n") > 0 && exponent is >= 3 and <= 0x7fffffff && exponent % 2 == 1;
            case "EC":
                var length = Text(jwk, "crv") switch { "P-256" => 32, "P-384" => 48, "P-521" => 66, _ => -2 };
                return Size("x") == length && Size("y") == length;
            case "OKP":
                return Size("x") == 32;
            default:
                return false;
        }
    }
}

internal static class PrivatePem
{
    public static void Require(string? pem, bool rsa)
    {
        if (pem is null || !(pem.Contains("-----BEGIN PRIVATE KEY-----", StringComparison.Ordinal)
            || (rsa && pem.Contains("-----BEGIN RSA PRIVATE KEY-----", StringComparison.Ordinal))))
            throw new ArgumentException("not a PKCS#8 or PKCS#1 private key");
    }

    public static bool IsCurve(ECCurve found, ECCurve wanted) => found.Oid.Value is { Length: > 0 } value
        ? value == wanted.Oid.Value
        : found.Oid.FriendlyName == wanted.Oid.FriendlyName;
}

/// <summary>Signs with a private key in PEM form (PKCS#8, or PKCS#1 for RSA).</summary>
public class ZitadelPemSigner : IZitadelSigner
{
    private readonly Func<byte[], byte[]> _sign;
    private readonly ZitadelPublicKey _public;

    public ZitadelPemSigner(string pem, string algorithm = "RS256", ZitadelKeyId? keyId = null)
    {
        try
        {
            var jwk = new JsonObject();
            switch (algorithm)
            {
                case "RS256" or "PS256":
                    PrivatePem.Require(pem, rsa: true);
                    var rsa = RSA.Create();
                    rsa.ImportFromPem(pem);
                    if (rsa.KeySize < 2048) throw new CryptographicException("RSA key is too short");
                    var parameters = rsa.ExportParameters(false);
                    jwk["kty"] = "RSA";
                    jwk["n"] = Base64Url.Encode(parameters.Modulus);
                    jwk["e"] = Base64Url.Encode(parameters.Exponent);
                    var padding = algorithm == "RS256" ? RSASignaturePadding.Pkcs1 : RSASignaturePadding.Pss;
                    _sign = data => { lock (rsa) return rsa.SignData(data, HashAlgorithmName.SHA256, padding); };
                    break;
                case "ES256" or "ES384":
                    PrivatePem.Require(pem, rsa: false);
                    var ec = ECDsa.Create();
                    ec.ImportFromPem(pem);
                    var point = ec.ExportParameters(false);
                    if (!PrivatePem.IsCurve(point.Curve, algorithm == "ES256" ? ECCurve.NamedCurves.nistP256 : ECCurve.NamedCurves.nistP384)) throw new CryptographicException("wrong curve");
                    jwk["kty"] = "EC";
                    jwk["crv"] = algorithm == "ES256" ? "P-256" : "P-384";
                    jwk["x"] = Base64Url.Encode(point.Q.X);
                    jwk["y"] = Base64Url.Encode(point.Q.Y);
                    var hash = algorithm == "ES256" ? HashAlgorithmName.SHA256 : HashAlgorithmName.SHA384;
                    _sign = data => { lock (ec) return ec.SignData(data, hash); };
                    break;
                default:
                    throw new ArgumentException("unknown algorithm");
            }
            jwk["alg"] = algorithm;
            _public = new ZitadelPublicKey(jwk, algorithm, keyId);
        }
        catch (Exception error) when (error is not ZitadelAuthException)
        {
            throw ZitadelAuthException.Config("signer", error);
        }
    }

    public ValueTask<byte[]> SignAsync(byte[] data, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        return new(_sign(data));
    }

    public ZitadelPublicKey PublicKey() => _public with { Jwk = (JsonObject)_public.Jwk.DeepClone() };
}

/// <summary>Signs with the JSON key file that ZITADEL creates for a service user or an application.</summary>
public sealed class ZitadelKeyFileSigner : ZitadelPemSigner
{
    public ZitadelKeyFileSigner(string content) : this(Read(content)) { }

    private ZitadelKeyFileSigner((string Key, string KeyId, string Subject) file)
        : base(file.Key, "RS256", ZitadelKeyId.From(file.KeyId)) => Subject = file.Subject;

    public string Subject { get; }

    private static (string, string, string) Read(string content)
    {
        try
        {
            using var document = JsonDocument.Parse(content);
            var file = new ZitadelClaims(document.RootElement);
            var subject = file.Get("userId") is { ValueKind: not JsonValueKind.Null } ? file.Get("userId") is { ValueKind: JsonValueKind.String } ? file.String("userId") : null : file.String("clientId");
            if (file.String("key") is { } key && file.String("keyId") is { } id && subject is not null) return (key, id, subject);
        }
        catch (JsonException)
        {
            // Reported below, without the content.
        }
        throw ZitadelAuthException.Config("keyFile");
    }
}

/// <summary>Opens a JWE with RSA-OAEP-256 or ECDH-ES+A256KW and A256GCM.</summary>
public sealed class ZitadelPemDecrypter : IZitadelDecrypter
{
    private readonly RSA? _rsa;
    private readonly ECDiffieHellman? _ec;

    public ZitadelPemDecrypter(string pem, string algorithm = "RSA-OAEP-256")
    {
        try
        {
            if (algorithm == "RSA-OAEP-256")
            {
                PrivatePem.Require(pem, rsa: true);
                _rsa = RSA.Create();
                _rsa.ImportFromPem(pem);
                _rsa.ExportParameters(true);
                if (_rsa.KeySize < 2048) throw new CryptographicException("RSA key is too short");
            }
            else if (algorithm == "ECDH-ES+A256KW")
            {
                PrivatePem.Require(pem, rsa: false);
                _ec = ECDiffieHellman.Create();
                _ec.ImportFromPem(pem);
                if (!PrivatePem.IsCurve(_ec.ExportParameters(true).Curve, ECCurve.NamedCurves.nistP256)) throw new CryptographicException("wrong curve");
            }
            else
            {
                throw new ArgumentException("unknown algorithm");
            }
        }
        catch (Exception error) when (error is CryptographicException or ArgumentException)
        {
            throw ZitadelAuthException.Config("decrypter", error);
        }
    }

    public ValueTask<string> DecryptAsync(string token, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        try
        {
            var parts = token.Trim(' ', '\t', '\r', '\n').Split('.');
            if (parts.Length != 5) throw new FormatException("malformed");
            var wrapped = Base64Url.Decode(parts[1]);
            var iv = Base64Url.Decode(parts[2]);
            var cipher = Base64Url.Decode(parts[3]);
            var tag = Base64Url.Decode(parts[4]);
            using var document = ZitadelJwt.Record(parts[0]);
            var header = document.RootElement;
            if (header.TryGetProperty("crit", out _) || header.TryGetProperty("zip", out _)
                || Member(header, "enc") != "A256GCM" || iv.Length != 12 || tag.Length != 16) throw new FormatException("header");
            var key = ContentKey(header, wrapped);
            var plain = new byte[cipher.Length];
            using var aes = new AesGcm(key, 16);
            aes.Decrypt(iv, cipher, tag, plain, Encoding.ASCII.GetBytes(parts[0]));
            return new(new UTF8Encoding(false, true).GetString(plain));
        }
        catch (Exception error) when (error is not OperationCanceledException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid, cause: error);
        }
    }

    private static string? Member(JsonElement element, string name) =>
        element.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String ? value.GetString() : null;

    private byte[] ContentKey(JsonElement header, byte[] wrapped)
    {
        var algorithm = Member(header, "alg");
        if (algorithm == "RSA-OAEP-256" && _rsa is not null)
        {
            var raw = _rsa.Decrypt(wrapped, RSAEncryptionPadding.OaepSHA256);
            return raw.Length == 32 ? raw : throw new CryptographicException("content key");
        }
        if (algorithm != "ECDH-ES+A256KW" || _ec is null || wrapped.Length != 40
            || !header.TryGetProperty("epk", out var epk) || epk.ValueKind != JsonValueKind.Object
            || Member(epk, "kty") != "EC" || Member(epk, "crv") != "P-256" || epk.TryGetProperty("d", out _))
            throw new CryptographicException("algorithm");
        var x = Base64Url.Decode(Member(epk, "x"));
        var y = Base64Url.Decode(Member(epk, "y"));
        if (x.Length != 32 || y.Length != 32) throw new CryptographicException("epk");
        using var peer = ECDiffieHellman.Create(new ECParameters { Curve = ECCurve.NamedCurves.nistP256, Q = new ECPoint { X = x, Y = y } });

        var info = new MemoryStream();
        void Number(int value)
        {
            Span<byte> four = stackalloc byte[4];
            System.Buffers.Binary.BinaryPrimitives.WriteInt32BigEndian(four, value);
            info.Write(four);
        }
        void Sized(byte[] value)
        {
            Number(value.Length);
            info.Write(value);
        }
        byte[] Party(string name) => !header.TryGetProperty(name, out var value) ? []
            : value.ValueKind == JsonValueKind.String ? Base64Url.Decode(value.GetString()) : throw new FormatException("not text");
        Sized("ECDH-ES+A256KW"u8.ToArray());
        Sized(Party("apu"));
        Sized(Party("apv"));
        Number(256);
        // Concat KDF with one round: SHA-256 over counter, shared secret and other information.
        var kek = _ec.DeriveKeyFromHash(peer.PublicKey, HashAlgorithmName.SHA256, [0, 0, 0, 1], info.ToArray());
        return Unwrap(kek, wrapped);
    }

    // AES key unwrap of RFC 3394, which the platform does not have.
    private static byte[] Unwrap(byte[] kek, byte[] wrapped)
    {
        using var aes = Aes.Create();
        aes.Key = kek;
        var n = (wrapped.Length / 8) - 1;
        var a = wrapped[..8];
        var r = wrapped[8..];
        var block = new byte[16];
        for (var j = 5; j >= 0; j--)
        {
            for (var i = n; i >= 1; i--)
            {
                var t = (long)(n * j) + i;
                for (var k = 7; k >= 0; k--, t >>= 8) a[k] ^= (byte)t;
                a.CopyTo(block, 0);
                Array.Copy(r, (i - 1) * 8, block, 8, 8);
                var plain = aes.DecryptEcb(block, PaddingMode.None);
                Array.Copy(plain, 0, a, 0, 8);
                Array.Copy(plain, 8, r, (i - 1) * 8, 8);
            }
        }
        return CryptographicOperations.FixedTimeEquals(a, [0xa6, 0xa6, 0xa6, 0xa6, 0xa6, 0xa6, 0xa6, 0xa6])
            ? r : throw new CryptographicException("unwrap");
    }
}

/// <summary>Signs and verifies compact JWTs.</summary>
public sealed class ZitadelJwt
{
    private readonly IReadOnlyList<IZitadelAlgorithm> _algorithms;
    private readonly IZitadelClock _clock;
    private readonly double _leeway;

    public ZitadelJwt(IReadOnlyList<IZitadelAlgorithm>? algorithms = null, IZitadelClock? clock = null, TimeSpan? leeway = null)
    {
        _algorithms = algorithms ?? ZitadelStandardAlgorithms.All;
        if (_algorithms.Any(a => a.Name == "none" || a.Name.StartsWith("HS", StringComparison.Ordinal)))
            throw ZitadelAuthException.Config("algorithms");
        _clock = clock ?? SystemClock.Instance;
        _leeway = (leeway ?? TimeSpan.FromSeconds(60)).TotalSeconds;
    }

    public static bool LooksLike(string token) =>
        token.Split('.') is { Length: 3 } parts && parts.All(p => p.Length > 0 && p.All(c => char.IsAsciiLetterOrDigit(c) || c is '-' or '_'));

    /// <summary>The claims without any check of the signature.</summary>
    public static ZitadelClaims Peek(string token)
    {
        try
        {
            var parts = token.Split('.');
            using var document = Record(parts.Length > 1 ? parts[1] : "");
            return new ZitadelClaims(document.RootElement);
        }
        catch (Exception error) when (error is FormatException or JsonException or ArgumentException)
        {
            throw Invalid("malformed");
        }
    }

    internal static JsonDocument Record(string value)
    {
        var text = new UTF8Encoding(false, true).GetString(Base64Url.Decode(value));
        var document = JsonDocument.Parse(text);
        return document.RootElement.ValueKind == JsonValueKind.Object ? document : throw new FormatException("not an object");
    }

    public async Task<string> SignAsync(JsonObject claims, IZitadelSigner signer, JsonObject? header = null,
        CancellationToken cancellationToken = default)
    {
        var key = signer.PublicKey();
        var head = new JsonObject { ["typ"] = "JWT" };
        foreach (var (name, value) in header ?? []) head[name] = value?.DeepClone();
        head["alg"] = key.Algorithm;
        if (key.KeyId is { } kid) head["kid"] = kid.Value;
        var input = $"{Base64Url.Encode(head.ToJsonString())}.{Base64Url.Encode(claims.ToJsonString())}";
        var signature = await signer.SignAsync(Encoding.ASCII.GetBytes(input), cancellationToken).ConfigureAwait(false);
        return $"{input}.{Base64Url.Encode(signature)}";
    }

    public async Task<ZitadelClaims> VerifyAsync(string token, Func<string?, ValueTask<IReadOnlyList<ZitadelPublicKey>>> keys,
        ZitadelJwtExpectation? want = null)
    {
        var parts = token.Split('.');
        if (parts.Length != 3) throw Invalid("malformed");
        JsonElement header;
        ZitadelClaims claims;
        byte[] signature;
        try
        {
            using var head = Record(parts[0]);
            using var body = Record(parts[1]);
            header = head.RootElement.Clone();
            claims = new ZitadelClaims(body.RootElement);
            signature = Base64Url.Decode(parts[2]);
        }
        catch (Exception error) when (error is FormatException or JsonException or ArgumentException)
        {
            throw Invalid("malformed");
        }
        var head2 = new ZitadelClaims(header);
        var found = _algorithms.FirstOrDefault(a => a.Name == head2.String("alg"));
        if (found is null || head2.Get("crit") is not null) throw Invalid("algorithm");
        var kid = head2.String("kid");
        var data = Encoding.ASCII.GetBytes($"{parts[0]}.{parts[1]}");
        var verified = (await keys(kid).ConfigureAwait(false)).Any(key =>
            (kid is null || key.KeyId is null || key.KeyId.Value.Value == kid) && found.Verify(key, data, signature));
        if (!verified) throw Invalid("signature");
        Check(head2, claims, want ?? new());
        return claims;
    }

    private void Check(ZitadelClaims header, ZitadelClaims claims, ZitadelJwtExpectation want)
    {
        var now = _clock.Now().ToUnixTimeMilliseconds() / 1000.0;
        double? Time(string name)
        {
            var value = claims.Get(name);
            if (value is null) return null;
            return value.Value.ValueKind == JsonValueKind.Number && value.Value.GetDouble() is var n && Math.Abs(n) < 1e15
                ? n : throw Invalid(name);
        }
        var exp = Time("exp");
        if (exp is null && want.RequireExpiry) throw Invalid("exp");
        if (exp is { } end && now >= end + _leeway) throw new ZitadelAuthException(ZitadelErrorCode.TokenExpired);
        if (Time("nbf") is { } nbf && now < nbf - _leeway) throw Invalid("nbf");
        if (Time("iat") is { } iat && now < iat - _leeway) throw Invalid("iat");
        static string MediaType(string value)
        {
            var lower = value.ToLowerInvariant();
            return lower.StartsWith("application/", StringComparison.Ordinal) ? lower["application/".Length..] : lower;
        }
        if (want.Types is { } types && !types.Select(MediaType).Contains(MediaType(header.String("typ") ?? ""))) throw Invalid("typ");
        if (want.Issuer is { } issuer && claims.String("iss") != issuer) throw Invalid("iss");
        if (want.Audiences is { } audiences && !audiences.Any(claims.Strings("aud").Contains)) throw Invalid("aud");
    }

    private static ZitadelAuthException Invalid(string reason) =>
        new(ZitadelErrorCode.TokenInvalid, cause: new InvalidDataException(reason));
}

public static class ZitadelThumbprint
{
    /// <summary>The JWK thumbprint of RFC 7638 with SHA-256.</summary>
    public static string Of(ZitadelPublicKey key)
    {
        string[] names = Jwk.Text(key.Jwk, "kty") switch
        {
            "RSA" => ["e", "kty", "n"],
            "EC" => ["crv", "kty", "x", "y"],
            "OKP" => ["crv", "kty", "x"],
            _ => throw ZitadelAuthException.Config("key"),
        };
        var json = new JsonObject();
        foreach (var name in names) json[name] = Jwk.Text(key.Jwk, name);
        return Crypto.Sha256(json.ToJsonString());
    }
}

internal static class Base64Url
{
    public static string Encode(ReadOnlySpan<byte> value) => System.Buffers.Text.Base64Url.EncodeToString(value);
    public static string Encode(string value) => Encode(Encoding.UTF8.GetBytes(value));

    /// <summary>Decodes only the canonical form without padding.</summary>
    public static bool TryDecode(string? value, out byte[] bytes)
    {
        bytes = [];
        if (value is null || !value.All(c => char.IsAsciiLetterOrDigit(c) || c is '-' or '_') || value.Length % 4 == 1) return false;
        try { bytes = System.Buffers.Text.Base64Url.DecodeFromChars(value); }
        catch (FormatException) { return false; }
        return Encode(bytes) == value;
    }

    public static byte[] Decode(string? value) => TryDecode(value, out var bytes) ? bytes : throw new FormatException("not base64url");
}

internal static class Crypto
{
    public static string Sha256(string value) => Base64Url.Encode(SHA256.HashData(Encoding.UTF8.GetBytes(value)));
    public static string Sha256(ReadOnlySpan<byte> value) => Base64Url.Encode(SHA256.HashData(value));
    public static bool Same(string a, string b) =>
        CryptographicOperations.FixedTimeEquals(Encoding.UTF8.GetBytes(a), Encoding.UTF8.GetBytes(b));
}
