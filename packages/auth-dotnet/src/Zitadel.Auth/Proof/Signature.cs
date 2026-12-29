using System.Globalization;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>Adds a proof of possession to an outgoing request.</summary>
public interface IZitadelProofSender
{
    Task ProveAsync(HttpRequestMessage request, ZitadelAccessToken? token, string? nonce, CancellationToken cancellationToken = default);
}

/// <summary>Checks the proof of an incoming request. It returns headers for the answer.</summary>
public interface IZitadelProofChecker
{
    bool BindsKey { get; }
    Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims, CancellationToken cancellationToken = default);
}

internal static class Messages
{
    /// <summary>All values of a header as one, so that a second header cannot hide.</summary>
    public static string? Header(HttpRequestMessage request, string name)
    {
        if (request.Headers.NonValidated.TryGetValues(name, out var values)) return string.Join(", ", values);
        return request.Content is { } content && content.Headers.NonValidated.TryGetValues(name, out values)
            ? string.Join(", ", values) : null;
    }

    public static void SetHeader(HttpRequestMessage request, string name, string value)
    {
        request.Headers.Remove(name);
        if (request.Headers.TryAddWithoutValidation(name, value)) return;
        request.Content ??= new ByteArrayContent([]);
        request.Content.Headers.Remove(name);
        request.Content.Headers.TryAddWithoutValidation(name, value);
    }

    /// <summary>The body up to 1 MiB, still readable afterwards. Null without a body.</summary>
    public static async Task<byte[]?> BodyAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        if (request.Content is null) return null;
        try
        {
            await request.Content.LoadIntoBufferAsync(1 << 20, cancellationToken).ConfigureAwait(false);
        }
        // InvalidOperationException: a stream that was read before cannot be read again.
        catch (Exception error) when (error is HttpRequestException or InvalidOperationException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.ProofInvalid, standard: "RFC 9421");
        }
        return await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
    }
}

public sealed partial class ZitadelHttpSignatureSender : IZitadelProofSender
{
    private readonly IZitadelSigner _signer;
    private readonly string? _tag;
    private readonly IZitadelClock _clock;

    public ZitadelHttpSignatureSender(IZitadelSigner signer, string? tag = null, IZitadelClock? clock = null)
    {
        _signer = signer ?? throw ZitadelAuthException.Config("signer");
        _tag = tag;
        _clock = clock ?? SystemClock.Instance;
    }

    public async Task ProveAsync(HttpRequestMessage request, ZitadelAccessToken? token, string? nonce, CancellationToken cancellationToken = default)
    {
        var data = await Messages.BodyAsync(request, cancellationToken).ConfigureAwait(false)
            ?? (HttpSignatures.WithBody(request.Method.Method) ? [] : null);
        List<string> names = ["@method", "@authority", "@path", "@query"];
        if (token is not null)
        {
            Messages.SetHeader(request, "authorization", $"Bearer {token.Reveal()}");
            names.Add("authorization");
        }
        if (data is not null)
        {
            Messages.SetHeader(request, "content-digest", HttpSignatures.Digest(data));
            names.Add("content-digest");
        }
        var key = _signer.PublicKey();
        var algorithm = key.Algorithm switch
        {
            "RS256" => "rsa-v1_5-sha256",
            "ES256" => "ecdsa-p256-sha256",
            "ES384" => "ecdsa-p384-sha384",
            "EdDSA" => "ed25519",
            _ => throw ZitadelAuthException.Config("signer"),
        };
        var once = string.IsNullOrEmpty(nonce) ? Base64Url.Encode(RandomNumberGenerator.GetBytes(16)) : nonce;
        var parameters = $"({string.Join(' ', names.Select(HttpSignatures.Quote))});created={_clock.Now().ToUnixTimeSeconds().ToString(CultureInfo.InvariantCulture)}" +
            $";keyid={HttpSignatures.Quote(key.KeyId?.Value ?? "")};alg={HttpSignatures.Quote(algorithm)};nonce={HttpSignatures.Quote(once)}";
        if (_tag is not null) parameters += $";tag={HttpSignatures.Quote(_tag)}";
        var signed = HttpSignatures.Base(request, names, parameters) ?? throw new ZitadelAuthException(ZitadelErrorCode.CredentialFailed);
        byte[] signature;
        try
        {
            signature = await _signer.SignAsync(signed, cancellationToken).ConfigureAwait(false);
        }
        catch (Exception cause) when (cause is not OperationCanceledException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.CredentialFailed, cause: cause);
        }
        Messages.SetHeader(request, "signature-input", $"sig1={parameters}");
        Messages.SetHeader(request, "signature", $"sig1=:{Convert.ToBase64String(signature)}:");
    }
}

internal static partial class HttpSignatures
{
    private const int MaxBase = 64 << 10;

    public static bool WithBody(string method) => method is "POST" or "PUT" or "PATCH";
    public static string Digest(byte[] data) => $"sha-256=:{Convert.ToBase64String(SHA256.HashData(data))}:";

    public static string Quote(string value) => JsonSerializer.Serialize(value,
        new JsonSerializerOptions { Encoder = System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping });

    private static string? Component(HttpRequestMessage request, string name)
    {
        var url = request.RequestUri!;
        return name switch
        {
            "@method" => request.Method.Method,
            "@authority" => url.Authority.ToLowerInvariant(),
            "@path" => url.AbsolutePath,
            "@query" => "?" + url.Query.TrimStart('?'),
            _ => name.StartsWith('@') || name.Length == 0 || !name.All(c => char.IsAsciiLetterOrDigit(c) || "!#$%&'*+-.^_`|~".Contains(c))
                ? null : Messages.Header(request, name)?.Trim(),
        };
    }

    public static byte[]? Base(HttpRequestMessage request, IReadOnlyList<string> names, string parameters)
    {
        var text = new StringBuilder();
        foreach (var name in names)
        {
            if (Component(request, name) is not { } value) return null;
            text.Append(Quote(name)).Append(": ").Append(value).Append('\n');
            if (text.Length > MaxBase) return null;
        }
        text.Append("\"@signature-params\": ").Append(parameters);
        var bytes = Encoding.UTF8.GetBytes(text.ToString());
        return bytes.Length > MaxBase ? null : bytes;
    }

    private static string? Unquote(string value)
    {
        if (!value.StartsWith('"')) return value;
        try { return JsonSerializer.Deserialize<string>(value); }
        catch (JsonException) { return null; }
    }

    public static (string Raw, List<string> Names, Dictionary<string, string> Params)? ParseInput(string? header)
    {
        if (header is null || !header.StartsWith("sig1=(", StringComparison.Ordinal)) return null;
        var raw = header[5..];
        var end = raw.IndexOf(')');
        if (end < 0) return null;
        var names = new List<string>();
        foreach (var item in raw[1..end].Split(' ', StringSplitOptions.RemoveEmptyEntries))
        {
            if (!item.StartsWith('"') || Unquote(item) is not { } name) return null;
            names.Add(name);
        }
        if (names.Count > 32 || names.Select(n => n.ToLowerInvariant()).Distinct().Count() != names.Count) return null;
        var parameters = new Dictionary<string, string>(StringComparer.Ordinal);
        var rest = raw[(end + 1)..];
        foreach (var item in (rest.StartsWith(';') ? rest[1..] : rest).Split(';'))
        {
            var at = item.IndexOf('=');
            if (at < 0) return null;
            var value = item[(at + 1)..];
            parameters[item[..at]] = item[..at] is "created" or "expires" ? value : Unquote(value) ?? value;
        }
        return (raw, names, parameters);
    }

    [GeneratedRegex(@"^sig1=:([A-Za-z0-9+/=]+):?\z")]
    public static partial Regex SignatureHeader();
}

/// <summary>Checks HTTP message signatures (RFC 9421) against known public keys.</summary>
public sealed class ZitadelHttpSignatureChecker : IZitadelProofChecker
{
    private readonly ZitadelPublicKey[] _keys;
    private readonly IReadOnlyList<IZitadelAlgorithm> _algorithms;
    private readonly IZitadelClock _clock;
    private readonly TimeSpan _maxAge;
    private readonly ZitadelReplayGuard? _replay;

    public ZitadelHttpSignatureChecker(IReadOnlyList<ZitadelPublicKey> keys, IZitadelClock? clock = null, TimeSpan? maxAge = null,
        ZitadelReplayGuard? replay = null, bool replayProtection = true, IReadOnlyList<IZitadelAlgorithm>? algorithms = null)
    {
        if (keys is not { Count: > 0 }) throw ZitadelAuthException.Config("keys");
        _keys = [.. keys];
        _algorithms = algorithms ?? ZitadelStandardAlgorithms.All;
        _clock = clock ?? SystemClock.Instance;
        _maxAge = maxAge ?? TimeSpan.FromSeconds(60);
        _replay = replayProtection ? replay ?? new ZitadelReplayGuard(new ZitadelMemoryCache(clock: _clock)) : null;
    }

    public bool BindsKey => true;

    public async Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims,
        CancellationToken cancellationToken = default)
    {
        static ZitadelAuthException Invalid() => new(ZitadelErrorCode.ProofInvalid, standard: "RFC 9421");
        if (HttpSignatures.ParseInput(Messages.Header(request, "signature-input")) is not var (raw, names, parameters)) throw Invalid();
        if ((Messages.Header(request, "content-type")?.Trim() ?? "").StartsWith("multipart/", StringComparison.OrdinalIgnoreCase)) throw Invalid();
        var data = await Messages.BodyAsync(request, cancellationToken).ConfigureAwait(false) ?? [];
        List<string> required = ["@method", "@authority", "@path", "@query"];
        if (Messages.Header(request, "authorization") is not null) required.Add("authorization");
        var digest = Messages.Header(request, "content-digest");
        if (data.Length > 0 || HttpSignatures.WithBody(request.Method.Method) || names.Contains("content-digest") || digest is not null)
        {
            required.Add("content-digest");
            if (digest != HttpSignatures.Digest(data)) throw Invalid();
        }
        if (!required.All(names.Contains)) throw Invalid();
        var now = _clock.Now().ToUnixTimeMilliseconds() / 1000.0;
        if (parameters.GetValueOrDefault("created") is not { Length: > 0 and <= 15 } made || !made.All(char.IsAsciiDigit)
            || !(Math.Abs(now - long.Parse(made, CultureInfo.InvariantCulture)) <= _maxAge.TotalSeconds)) throw Invalid();
        if (parameters.TryGetValue("expires", out var expires)
            && !(expires.Length is > 0 and <= 15 && expires.All(char.IsAsciiDigit) && now <= long.Parse(expires, CultureInfo.InvariantCulture))) throw Invalid();
        var found = HttpSignatures.SignatureHeader().Match(Messages.Header(request, "signature") ?? "");
        var signed = HttpSignatures.Base(request, names, raw);
        if (!found.Success || signed is null) throw Invalid();
        byte[] signature;
        var encoded = found.Groups[1].Value;
        // The padding is optional.
        try { signature = Convert.FromBase64String(encoded.PadRight((encoded.Length + 3) / 4 * 4, '=')); }
        catch (FormatException) { throw Invalid(); }
        var keyId = parameters.GetValueOrDefault("keyid");
        foreach (var key in _keys)
        {
            if (!string.IsNullOrEmpty(keyId) && key.KeyId?.Value != keyId) continue;
            var algorithm = _algorithms.FirstOrDefault(a => a.Name == key.Algorithm);
            if (algorithm is null || !algorithm.Verify(key, signed, signature)) continue;
            if (claims.Get("cnf") is { } cnf && Binding.Thumbprint(cnf, "jkt") != ZitadelThumbprint.Of(key)) continue;
            // The replay value is the signed data: a second form of the same signature is still a replay.
            if (_replay is not null && !await _replay.FirstAsync("signature", Encoding.UTF8.GetString(signed),
                (2 * _maxAge) + TimeSpan.FromSeconds(1), cancellationToken).ConfigureAwait(false))
                throw new ZitadelAuthException(ZitadelErrorCode.ProofRepeated, standard: "RFC 9421");
            return new Dictionary<string, string>();
        }
        throw Invalid();
    }
}
