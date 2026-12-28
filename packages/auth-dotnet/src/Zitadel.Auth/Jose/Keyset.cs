using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>The public keys of a server, read from its JWKS address and cached.</summary>
public sealed class ZitadelKeySet
{
    private readonly IReadOnlyList<ZitadelPublicKey>? _fixed;

    private ZitadelKeySet(IReadOnlyList<ZitadelPublicKey> keys)
    {
        _fixed = keys;
        _url = "";
        _services = null!;
    }

    /// <summary>Keys that are given and never read again.</summary>
    internal static ZitadelKeySet Fixed(IReadOnlyList<ZitadelPublicKey> keys) => new(keys);

    private readonly string _url;
    private readonly ZitadelServices _services;
    private readonly object _gate = new();
    private IReadOnlyList<ZitadelPublicKey> _keys = [];
    private DateTimeOffset _readAt = DateTimeOffset.MinValue;
    private DateTimeOffset _fetchedAt = DateTimeOffset.MinValue;
    private static readonly TimeSpan MaxAge = TimeSpan.FromDays(1);
    private DateTimeOffset _triedAt = DateTimeOffset.MinValue;
    private Task? _pending;
    private ZitadelAuthException? _failed;

    public ZitadelKeySet(string url, ZitadelServices services)
    {
        _url = url;
        _services = services;
    }

    /// <summary>Keeps the keys of an old address, as stale keys, until this one returns a usable set.</summary>
    internal void TakeOver(ZitadelKeySet old)
    {
        lock (old._gate) (_keys, _fetchedAt) = (old._keys, old._fetchedAt);
    }

    internal string Url => _url;

    public async ValueTask<IReadOnlyList<ZitadelPublicKey>> KeysAsync(string? keyId = null)
    {
        if (_fixed is not null) return _fixed;
        Task? wait = null;
        lock (_gate)
        {
            var now = _services.Clock.Now();
            if (_keys.Count > 0 && now - _fetchedAt >= MaxAge)
            {
                _keys = [];
                _readAt = DateTimeOffset.MinValue;
                if (_pending is null) _triedAt = DateTimeOffset.MinValue;
            }
            var stale = now - _readAt > TimeSpan.FromMinutes(10);
            var unknown = keyId is not null && !_keys.Any(k => k.KeyId?.Value == keyId);
            if ((stale || unknown) && now - _triedAt > TimeSpan.FromSeconds(30) && _pending is null)
            {
                _triedAt = now;
                var reason = _keys.Count == 0 ? "start" : unknown ? "unknown_key" : "refresh";
                Telemetry.Count(ZitadelAttributes.MetricKeysFetches, (ZitadelAttributes.KeysReason, reason));
                _pending = Task.Run(() => Telemetry.Observe(ZitadelAttributes.SpanKeysFetch, async _ =>
                {
                    await ReadAsync(now, keyId).ConfigureAwait(false);
                    return true;
                }, (ZitadelAttributes.KeysReason, reason), (ZitadelAttributes.ServerAddress, Telemetry.Host(_url))));
                _pending.ContinueWith(task => _ = task.Exception, TaskScheduler.Default);
            }
            if (_pending is not null && (_keys.Count == 0 || unknown)) wait = _pending;
        }
        if (wait is not null) await wait.ConfigureAwait(false);
        var again = false;
        lock (_gate)
        {
            again = wait is not null && _keys.Count > 0 && _failed is null && keyId is not null && !_keys.Any(k => k.KeyId?.Value == keyId);
            if (_keys.Count == 0) throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
            if (_failed is not null && keyId is not null && !_keys.Any(k => k.KeyId?.Value == keyId)) throw _failed;
            if (!again) return _keys;
        }
        return await KeysAsync(keyId).ConfigureAwait(false);
    }

    private async Task ReadAsync(DateTimeOffset now, string? keyId)
    {
        var cacheKey = $"zitadel:keys:{_url}";
        try
        {
            if (_keys.Count == 0 && _readAt == DateTimeOffset.MinValue)
            {
                string? stored = null;
                try { stored = await _services.Cache.GetAsync(cacheKey).ConfigureAwait(false); }
                catch (Exception) { /* The server answers instead. */ }
                var at = stored is null ? now : FetchedAt(stored, now);
                var shared = stored is null || now - at >= MaxAge ? [] : Parse(stored) ?? [];
                lock (_gate)
                {
                    _keys = shared;
                    _fetchedAt = at;
                    if (shared.Count > 0 && (keyId is null || shared.Any(k => k.KeyId?.Value == keyId)))
                    {
                        _readAt = now;
                        // Keys from the shared cache do not stop a fetch for an unknown key ID.
                        _triedAt = DateTimeOffset.MinValue;
                        _pending = null;
                        return;
                    }
                }
            }
            using var request = new HttpRequestMessage(HttpMethod.Get, _url);
            request.Headers.Add("accept", "application/json");
            var (response, text) = await _services.SendAsync(request, default).ConfigureAwait(false);
            if (!response.IsSuccessStatusCode) throw new HttpRequestException($"status {(int)response.StatusCode}");
            if (text.StartsWith('\uFEFF')) text = text[1..];
            var keys = Parse(text);
            if (keys is null or { Count: 0 }) throw new InvalidDataException("no usable signing key");
            lock (_gate)
            {
                _keys = keys;
                _readAt = now;
                _fetchedAt = now;
                _failed = null;
                _pending = null;
            }
            var stamped = JsonNode.Parse(text)!.AsObject();
            stamped["fetched"] = now.ToUnixTimeSeconds();
            try { await _services.Cache.PutAsync(cacheKey, stamped.ToJsonString(), MaxAge).ConfigureAwait(false); }
            catch (Exception) { /* A cache that is down does not stop verification. */ }
        }
        catch (Exception cause)
        {
            var failure = new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
            lock (_gate)
            {
                _failed = failure;
                if (_keys.Count == 0) _triedAt = DateTimeOffset.MinValue;
                _pending = null;
            }
            throw failure;
        }
    }

    /// <summary>The time of the fetch of a cached set. A set without one is taken as new.</summary>
    private static DateTimeOffset FetchedAt(string stored, DateTimeOffset now)
    {
        try
        {
            return JsonNode.Parse(stored) is JsonObject body && body["fetched"] is JsonValue value && value.TryGetValue<long>(out var seconds)
                ? DateTimeOffset.FromUnixTimeSeconds(seconds)
                : now;
        }
        catch (JsonException) { return now; }
    }

    /// <summary>The usable public keys of a JWKS document, or null when it is not one.</summary>
    internal static IReadOnlyList<ZitadelPublicKey>? Parse(string text)
    {
        JsonNode? body;
        try { body = JsonNode.Parse(text); }
        catch (JsonException) { return null; }
        if (body is not JsonObject root || !root.TryGetPropertyValue("keys", out var list) || list is not JsonArray array) return null;
        var found = new List<ZitadelPublicKey>();
        foreach (var jwk in array.OfType<JsonObject>())
        {
            var name = Jwk.Text(jwk, "alg") ?? (Jwk.Text(jwk, "kty") == "RSA" ? "RS256" : Jwk.Text(jwk, "crv") switch
            {
                "P-256" => "ES256",
                "P-384" => "ES384",
                "Ed25519" => "EdDSA",
                _ => null,
            });
            if (name is null || Jwk.Text(jwk, "use") == "enc" || (jwk["alg"] is not null && Jwk.Text(jwk, "alg") is null)) continue;
            if (jwk.TryGetPropertyValue("key_ops", out var ops) && !(ops is JsonArray allowed
                && allowed.Any(op => op is JsonValue value && value.TryGetValue<string>(out var text) && text == "verify"))) continue;
            var kid = Jwk.Text(jwk, "kid");
            found.Add(new((JsonObject)jwk.DeepClone(), name, string.IsNullOrEmpty(kid) ? null : ZitadelKeyId.From(kid)));
        }
        return found;
    }
}
