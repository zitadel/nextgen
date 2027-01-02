using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>Verifies the signature of a call from ZITADEL actions and returns its body.</summary>
public sealed partial class ZitadelWebhookVerifier
{
    private readonly ZitadelSecret _key;
    private readonly IZitadelClock _clock;
    private readonly double _tolerance;
    private readonly int _limit;
    private readonly IZitadelDecrypter? _decrypter;
    private readonly IReadOnlyList<IZitadelAlgorithm>? _algorithms;
    private readonly ZitadelReplayGuard? _replay;
    private readonly Func<string?, ValueTask<IReadOnlyList<ZitadelPublicKey>>>? _keys;

    public ZitadelWebhookVerifier(ZitadelSecret signingKey, IZitadelClock? clock = null, TimeSpan? tolerance = null,
        int bodyLimit = 1024 * 1024, IZitadelDecrypter? decrypter = null, ZitadelReplayGuard? replay = null,
        Func<string?, ValueTask<IReadOnlyList<ZitadelPublicKey>>>? keys = null,
        IReadOnlyList<IZitadelAlgorithm>? algorithms = null, bool replayProtection = true)
    {
        _key = signingKey ?? throw ZitadelAuthException.Config("signingKey");
        var span = tolerance ?? TimeSpan.FromSeconds(300);
        if (span <= TimeSpan.Zero) throw ZitadelAuthException.Config("tolerance");
        if (bodyLimit <= 0) throw ZitadelAuthException.Config("bodyLimit");
        if ((decrypter is null) != (keys is null)) throw ZitadelAuthException.Config("decrypter");
        _clock = clock ?? SystemClock.Instance;
        _tolerance = span.TotalSeconds;
        _limit = bodyLimit;
        _decrypter = decrypter;
        _replay = replayProtection ? replay ?? new ZitadelReplayGuard(new ZitadelMemoryCache(clock: _clock)) : null;
        _keys = keys;
        _algorithms = algorithms;
    }

    [GeneratedRegex(@"^[0-9a-fA-F]{64}\z")]
    private static partial Regex Hex();
    [GeneratedRegex(@"^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]*){4}\z")]
    private static partial Regex Jwe();

    public async Task<byte[]> VerifyAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        static ZitadelAuthException Invalid(Exception? cause = null) => new(ZitadelErrorCode.WebhookInvalid, cause: cause);
        cancellationToken.ThrowIfCancellationRequested();
        var header = Messages.Header(request, "zitadel-signature") ?? "";
        var fields = header.Split(',').Select(part => part.Trim().Split('=')).Select(p => (Name: p[0], Value: p.Length > 1 ? p[1] : "")).ToList();
        var time = fields.FirstOrDefault(f => f.Name == "t").Value ?? "";
        if (time.Length == 0 || !time.All(char.IsAsciiDigit)
            || !(Math.Abs((_clock.Now().ToUnixTimeMilliseconds() / 1000.0) - double.Parse(time, System.Globalization.CultureInfo.InvariantCulture)) <= _tolerance))
            throw Invalid();
        var body = await ReadAsync(request, cancellationToken).ConfigureAwait(false);
        byte[] data = [.. Encoding.ASCII.GetBytes($"{time}."), .. body];
        var expected = HMACSHA256.HashData(Encoding.UTF8.GetBytes(_key.Reveal()), data);
        var match = false;
        foreach (var (name, value) in fields)
            if (name == "v1" && Hex().IsMatch(value)) match |= CryptographicOperations.FixedTimeEquals(Convert.FromHexString(value), expected);
        if (!match) throw Invalid();
        // The replay value is the signed data, never the signature header.
        if (_replay is not null && !await _replay.FirstAsync("webhook", Crypto.Sha256(data),
            TimeSpan.FromSeconds((_tolerance * 2) + 1), cancellationToken).ConfigureAwait(false)) throw Invalid();

        var text = Encoding.UTF8.GetString(body);
        if (!Jwe().IsMatch(text))
        {
            if (_decrypter is not null) throw Invalid();
            try { using var _ = JsonDocument.Parse(body); }
            catch (JsonException) { throw Invalid(); }
            return body;
        }
        if (_decrypter is null || _keys is null) throw Invalid();
        try
        {
            var inner = await _decrypter.DecryptAsync(text, cancellationToken).ConfigureAwait(false);
            var claims = await new ZitadelJwt(_algorithms, _clock).VerifyAsync(inner, _keys, new ZitadelJwtExpectation(RequireExpiry: false)).ConfigureAwait(false);
            return Encoding.UTF8.GetBytes(JsonSerializer.Serialize(claims.Json));
        }
        catch (Exception cause) when (cause is not ZitadelAuthException { Temporary: true } and not OperationCanceledException)
        {
            throw Invalid(cause);
        }
    }

    private async Task<byte[]> ReadAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        if (request.Content is null) return [];
        try { await request.Content.LoadIntoBufferAsync(_limit, cancellationToken).ConfigureAwait(false); }
        catch (HttpRequestException) { throw new ZitadelAuthException(ZitadelErrorCode.WebhookInvalid); }
        var body = await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
        return body.Length <= _limit ? body : throw new ZitadelAuthException(ZitadelErrorCode.WebhookInvalid);
    }
}
