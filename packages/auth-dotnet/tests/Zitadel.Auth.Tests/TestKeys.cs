using System.Buffers.Binary;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

/// <summary>Builds keys and tokens with the platform only, so that no key is written down.</summary>
internal static class TestKeys
{
    public static string WeakPem()
    {
        using var rsa = RSA.Create(1024);
        return rsa.ExportPkcs8PrivateKeyPem();
    }

    public static JsonObject EcJwk(ECAlgorithm key) => Jwk(key.ExportParameters(false));

    public static JsonObject EcJwk(ECDiffieHellman key) => Jwk(key.ExportParameters(false));

    private static JsonObject Jwk(ECParameters parameters) => new()
    {
        ["kty"] = "EC",
        ["crv"] = parameters.Q.X!.Length == 32 ? "P-256" : "P-384",
        ["x"] = System.Buffers.Text.Base64Url.EncodeToString(parameters.Q.X),
        ["y"] = System.Buffers.Text.Base64Url.EncodeToString(parameters.Q.Y),
    };

    public static string Sign(ECDsa key, string header, string claims)
    {
        var input = Input(header, claims);
        return $"{input}.{System.Buffers.Text.Base64Url.EncodeToString(key.SignData(Encoding.ASCII.GetBytes(input), HashAlgorithmName.SHA256))}";
    }

    public static string Hmac(byte[] secret, string header, string claims)
    {
        var input = Input(header, claims);
        return $"{input}.{System.Buffers.Text.Base64Url.EncodeToString(HMACSHA256.HashData(secret, Encoding.ASCII.GetBytes(input)))}";
    }

    private static string Input(string header, string claims) =>
        $"{System.Buffers.Text.Base64Url.EncodeToString(Encoding.UTF8.GetBytes(header))}.{System.Buffers.Text.Base64Url.EncodeToString(Encoding.UTF8.GetBytes(claims))}";

    /// <summary>One JWE. The header gets the ephemeral key when the algorithm agrees on one.</summary>
    public sealed record Jwe(string Algorithm, string Encryption, Func<ECDiffieHellman?, string> Header)
    {
        public RSA? Rsa { get; init; }
        public ECDiffieHellman? Ec { get; init; }
        public byte[] Plaintext { get; init; } = "hello"u8.ToArray();
        public int ContentKey { get; init; } = 32;
        public int InitialValue { get; init; } = 12;
        public int Tag { get; init; } = 16;
        public byte[] Apu { get; init; } = [];
        public byte[] Apv { get; init; } = [];

        public string Seal()
        {
            using var ephemeral = Ec is null ? null : ECDiffieHellman.Create(ECCurve.NamedCurves.nistP256);
            var key = RandomNumberGenerator.GetBytes(ContentKey);
            byte[] wrapped = [];
            if (Algorithm == "ECDH-ES") key = Derive(ephemeral!, Encryption, ContentKey);
            else if (Algorithm == "ECDH-ES+A256KW") wrapped = Wrap(Derive(ephemeral!, Algorithm, 32), key);
            else wrapped = Rsa!.Encrypt(key, Algorithm == "RSA1_5" ? RSAEncryptionPadding.Pkcs1 : RSAEncryptionPadding.OaepSHA256);
            var header = System.Buffers.Text.Base64Url.EncodeToString(Encoding.UTF8.GetBytes(Header(ephemeral)));
            var aad = Encoding.ASCII.GetBytes(header);
            var iv = RandomNumberGenerator.GetBytes(InitialValue);
            byte[] body;
            byte[] code;
            if (Encryption == "A128CBC-HS256")
            {
                iv = RandomNumberGenerator.GetBytes(16);
                using var aes = Aes.Create();
                aes.Key = key[16..];
                body = aes.EncryptCbc(Plaintext, iv);
                var bits = new byte[8];
                BinaryPrimitives.WriteInt64BigEndian(bits, aad.Length * 8L);
                byte[] data = [.. aad, .. iv, .. body, .. bits];
                code = HMACSHA256.HashData(key[..16], data)[..16];
            }
            else
            {
                body = new byte[Plaintext.Length];
                code = new byte[Tag];
                using var gcm = new AesGcm(key, Tag);
                gcm.Encrypt(iv.AsSpan(0, 12), Plaintext, body, code, aad);
            }
            return string.Join('.', header, System.Buffers.Text.Base64Url.EncodeToString(wrapped), System.Buffers.Text.Base64Url.EncodeToString(iv),
                System.Buffers.Text.Base64Url.EncodeToString(body), System.Buffers.Text.Base64Url.EncodeToString(code));
        }

        private byte[] Derive(ECDiffieHellman ephemeral, string name, int length)
        {
            using var info = new MemoryStream();
            void Number(int value)
            {
                var four = new byte[4];
                BinaryPrimitives.WriteInt32BigEndian(four, value);
                info.Write(four);
            }
            void Sized(byte[] value)
            {
                Number(value.Length);
                info.Write(value);
            }
            Sized(Encoding.ASCII.GetBytes(name));
            Sized(Apu);
            Sized(Apv);
            Number(length * 8);
            using var recipient = Ec!.PublicKey;
            return ephemeral.DeriveKeyFromHash(recipient, HashAlgorithmName.SHA256, [0, 0, 0, 1], info.ToArray())[..length];
        }

        private static byte[] Wrap(byte[] kek, byte[] key)
        {
            using var aes = Aes.Create();
            aes.Key = kek;
            var n = key.Length / 8;
            byte[] a = [0xa6, 0xa6, 0xa6, 0xa6, 0xa6, 0xa6, 0xa6, 0xa6];
            var r = (byte[])key.Clone();
            var block = new byte[16];
            for (var j = 0; j <= 5; j++)
            {
                for (var i = 1; i <= n; i++)
                {
                    a.CopyTo(block, 0);
                    Array.Copy(r, (i - 1) * 8, block, 8, 8);
                    var output = aes.EncryptEcb(block, PaddingMode.None);
                    Array.Copy(output, 0, a, 0, 8);
                    Array.Copy(output, 8, r, (i - 1) * 8, 8);
                    var t = (long)(n * j) + i;
                    for (var k = 7; k >= 0; k--, t >>= 8) a[k] ^= (byte)t;
                }
            }
            return [.. a, .. r];
        }
    }
}
