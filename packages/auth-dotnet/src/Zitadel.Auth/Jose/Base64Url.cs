using System.Buffers.Text;
using System.Security.Cryptography;
using System.Text;

namespace Zitadel.Auth;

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
