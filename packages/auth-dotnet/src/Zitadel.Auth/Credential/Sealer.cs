using System.Security.Cryptography;
using System.Text;

namespace Zitadel.Auth;

/// <summary>Seals values for cookies and caches. The format is shared with the other Zitadel libraries.</summary>
public sealed class ZitadelSealer
{
    private readonly ZitadelSecret[] _secrets;

    public ZitadelSealer(IEnumerable<ZitadelSecret> secrets)
    {
        _secrets = [.. secrets];
        if (_secrets.Length == 0 || _secrets.Any(one => Encoding.UTF8.GetByteCount(one.Reveal()) < 32))
            throw ZitadelAuthException.Config("secrets");
    }

    public string Seal(string purpose, string plain)
    {
        var text = Encoding.UTF8.GetBytes(plain);
        var sealedBytes = new byte[13 + text.Length + 16];
        sealedBytes[0] = 1;
        RandomNumberGenerator.Fill(sealedBytes.AsSpan(1, 12));
        using var aes = new AesGcm(Derive(_secrets[0], purpose), 16);
        aes.Encrypt(sealedBytes.AsSpan(1, 12), text, sealedBytes.AsSpan(13, text.Length),
            sealedBytes.AsSpan(13 + text.Length), Encoding.UTF8.GetBytes(purpose));
        return Base64Url.Encode(sealedBytes);
    }

    public string? Open(string purpose, string value)
    {
        if (!Base64Url.TryDecode(value, out var raw) || raw.Length < 29 || raw[0] != 1) return null;
        foreach (var secret in _secrets)
        {
            var plain = new byte[raw.Length - 29];
            try
            {
                using var aes = new AesGcm(Derive(secret, purpose), 16);
                aes.Decrypt(raw.AsSpan(1, 12), raw.AsSpan(13, plain.Length), raw.AsSpan(raw.Length - 16),
                    plain, Encoding.UTF8.GetBytes(purpose));
                return Encoding.UTF8.GetString(plain);
            }
            catch (CryptographicException)
            {
                // An older secret may open it.
            }
        }
        return null;
    }

    private static byte[] Derive(ZitadelSecret secret, string purpose) => HKDF.DeriveKey(HashAlgorithmName.SHA256,
        Encoding.UTF8.GetBytes(secret.Reveal()), 32, [], Encoding.UTF8.GetBytes($"zitadel/v1/{purpose}"));
}
