using System.Collections.Concurrent;
using System.Globalization;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>The form of one token request.</summary>
public interface IZitadelGrant
{
    ValueTask<IReadOnlyList<KeyValuePair<string, string>>> ParametersAsync(CancellationToken cancellationToken = default);
}

internal static class Form
{
    public static List<KeyValuePair<string, string>> Of(IReadOnlyList<ZitadelScope>? scopes, IReadOnlyList<ZitadelResourceUrl>? resources,
        params (string, string)[] values)
    {
        var list = values.Select(v => KeyValuePair.Create(v.Item1, v.Item2)).ToList();
        if (scopes is { Count: > 0 }) list.Add(new("scope", string.Join(' ', scopes.Select(s => s.Value).Distinct())));
        list.AddRange((resources ?? []).Select(r => KeyValuePair.Create("resource", r.Value)));
        return list;
    }
}

public sealed class ZitadelCodeGrant(string code, string verifier, string redirectUrl,
    IReadOnlyList<ZitadelResourceUrl>? resources = null) : IZitadelGrant
{
    public ValueTask<IReadOnlyList<KeyValuePair<string, string>>> ParametersAsync(CancellationToken cancellationToken = default) =>
        new(Form.Of(null, resources, ("grant_type", "authorization_code"), ("code", code), ("code_verifier", verifier), ("redirect_uri", redirectUrl)));
}

public sealed class ZitadelRefreshGrant(ZitadelRefreshToken token, IReadOnlyList<ZitadelScope>? scopes = null,
    IReadOnlyList<ZitadelResourceUrl>? resources = null) : IZitadelGrant
{
    public ValueTask<IReadOnlyList<KeyValuePair<string, string>>> ParametersAsync(CancellationToken cancellationToken = default) =>
        token is null ? throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired)
            : new(Form.Of(scopes, resources, ("grant_type", "refresh_token"), ("refresh_token", token.Reveal())));
}

public sealed class ZitadelServiceGrant(IReadOnlyList<ZitadelScope>? scopes = null,
    IReadOnlyList<ZitadelResourceUrl>? resources = null) : IZitadelGrant
{
    public ValueTask<IReadOnlyList<KeyValuePair<string, string>>> ParametersAsync(CancellationToken cancellationToken = default) =>
        new(Form.Of(scopes, resources, ("grant_type", "client_credentials")));
}

public sealed class ZitadelAssertionGrant(IZitadelSigner signer, string subject, string audience,
    IReadOnlyList<ZitadelScope>? scopes = null, IZitadelClock? clock = null) : IZitadelGrant
{
    public async ValueTask<IReadOnlyList<KeyValuePair<string, string>>> ParametersAsync(CancellationToken cancellationToken = default)
    {
        if (signer is null || string.IsNullOrEmpty(subject)) throw ZitadelAuthException.Config("assertion");
        var now = (clock ?? SystemClock.Instance).Now().ToUnixTimeSeconds();
        var assertion = await new ZitadelJwt().SignAsync(new JsonObject
        {
            ["iss"] = subject,
            ["sub"] = subject,
            ["aud"] = audience,
            ["iat"] = now,
            ["exp"] = now + 60,
            ["jti"] = Guid.NewGuid().ToString(),
        }, signer, cancellationToken: cancellationToken).ConfigureAwait(false);
        return Form.Of(scopes, null, ("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer"), ("assertion", assertion));
    }
}

/// <summary>The tokens of one answer of the token endpoint.</summary>
public sealed record ZitadelTokenSet(ZitadelAccessToken AccessToken)
{
    public DateTimeOffset? ExpiresAt { get; init; }
    public ZitadelRefreshToken? RefreshToken { get; init; }
    public ZitadelIdToken? IdToken { get; init; }
    public IReadOnlyList<ZitadelScope> Scopes { get; init; } = [];

    internal JsonObject ToWire()
    {
        var wire = new JsonObject { ["access_token"] = AccessToken.Reveal() };
        if (ExpiresAt is { } at) wire["expires_at"] = at.ToUnixTimeSeconds();
        if (RefreshToken is not null) wire["refresh_token"] = RefreshToken.Reveal();
        if (IdToken is not null) wire["id_token"] = IdToken.Reveal();
        if (Scopes.Count > 0) wire["scopes"] = new JsonArray([.. Scopes.Select(s => (JsonNode)s.Value)]);
        return wire;
    }

    internal static ZitadelTokenSet FromWire(JsonElement wire)
    {
        var claims = new ZitadelClaims(wire);
        return new ZitadelTokenSet(ZitadelAccessToken.From(claims.String("access_token") ?? ""))
        {
            ExpiresAt = claims.Time("expires_at") is { } at and > 0 ? DateTimeOffset.FromUnixTimeSeconds(at) : null,
            RefreshToken = claims.String("refresh_token") is { Length: > 0 } refresh ? ZitadelRefreshToken.From(refresh) : null,
            IdToken = claims.String("id_token") is { Length: > 0 } id ? ZitadelIdToken.From(id) : null,
            Scopes = [.. claims.Strings("scopes").Select(ZitadelScope.From)],
        };
    }
}

/// <summary>Calls the token, introspection and revocation endpoints.</summary>
public sealed class ZitadelTokenClient
{
    private readonly Func<CancellationToken, Task<ZitadelServerMetadata>> _metadata;
    private readonly IZitadelCredential _credential;
    private readonly ZitadelClientId? _clientId;
    private readonly ZitadelDPoPSender? _dpop;
    private readonly ConcurrentDictionary<string, string> _nonces;

    public ZitadelTokenClient(Func<CancellationToken, Task<ZitadelServerMetadata>> metadata, IZitadelCredential credential,
        ZitadelServices services, ZitadelClientId? clientId = null) : this(metadata, credential, services, clientId, null, new()) { }

    private ZitadelTokenClient(Func<CancellationToken, Task<ZitadelServerMetadata>> metadata, IZitadelCredential credential,
        ZitadelServices services, ZitadelClientId? clientId, ZitadelDPoPSender? dpop, ConcurrentDictionary<string, string> nonces)
    {
        _metadata = metadata;
        _credential = credential;
        Services = services;
        _clientId = clientId;
        _dpop = dpop;
        _nonces = nonces;
    }

    public ZitadelServices Services { get; }

    public ZitadelTokenClient WithCredential(IZitadelCredential credential) => new(_metadata, credential, Services, _clientId, _dpop, _nonces);
    public ZitadelTokenClient WithDpop(ZitadelDPoPSender sender) => new(_metadata, _credential, Services, _clientId, sender, new());

    public Task<ZitadelTokenSet> RequestAsync(IZitadelGrant grant, CancellationToken cancellationToken = default) =>
        Telemetry.Observe(ZitadelAttributes.SpanTokenRequest, async activity =>
        {
            try
            {
                var metadata = await _metadata(cancellationToken).ConfigureAwait(false);
                var started = Services.Clock.Now();
                var parameters = await grant.ParametersAsync(cancellationToken).ConfigureAwait(false);
                var type = parameters.FirstOrDefault(p => p.Key == "grant_type").Value;
                activity?.SetTag(ZitadelAttributes.GrantType, type);
                activity?.SetTag(ZitadelAttributes.ServerAddress, Telemetry.Host(metadata.Issuer));
                Telemetry.Count(ZitadelAttributes.MetricTokenRequests, (ZitadelAttributes.GrantType, type));
                var body = await TokenAsync(metadata, grant, parameters, cancellationToken).ConfigureAwait(false);
                var access = body.String("access_token");
                if (string.IsNullOrEmpty(access)
                    || !string.Equals(body.String("token_type"), _dpop is null ? "bearer" : "dpop", StringComparison.OrdinalIgnoreCase))
                {
                    throw _dpop is null ? new ZitadelAuthException(ZitadelErrorCode.TokenInvalid)
                        : new ZitadelAuthException(ZitadelErrorCode.ProofInvalid, standard: "RFC 9449");
                }
                var expires = body.Get("expires_in") switch
                {
                    { ValueKind: JsonValueKind.Number } n => n.GetDouble(),
                    { ValueKind: JsonValueKind.String } s when double.TryParse(s.GetString(), CultureInfo.InvariantCulture, out var v) => v,
                    _ => double.NaN,
                };
                return new ZitadelTokenSet(ZitadelAccessToken.From(access))
                {
                    ExpiresAt = double.IsFinite(expires) && Math.Abs(expires) < 1e10 ? started.AddSeconds(expires) : null,
                    RefreshToken = body.String("refresh_token") is { Length: > 0 } refresh ? ZitadelRefreshToken.From(refresh) : null,
                    IdToken = body.String("id_token") is { Length: > 0 } id ? ZitadelIdToken.From(id) : null,
                    Scopes = [.. (body.String("scope") ?? "").Split(' ', StringSplitOptions.RemoveEmptyEntries).Select(ZitadelScope.From)],
                };
            }
            catch (ZitadelAuthException error) when (error.ServerError is not null)
            {
                activity?.SetTag(ZitadelAttributes.ServerError, error.ServerError);
                throw;
            }
        });

    private async Task<ZitadelClaims> TokenAsync(ZitadelServerMetadata metadata, IZitadelGrant grant,
        IReadOnlyList<KeyValuePair<string, string>> parameters, CancellationToken cancellationToken)
    {
        if (_dpop is not null && metadata.DpopSigningAlgValuesSupported?.Contains(_dpop.Algorithm) != true)
            throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused, standard: "RFC 9449");
        return await SendAsync(metadata.TokenEndpoint, parameters, false,
            () => grant.ParametersAsync(cancellationToken), cancellationToken).ConfigureAwait(false);
    }

    public async Task<ZitadelClaims> IntrospectAsync(ZitadelAccessToken token, CancellationToken cancellationToken = default)
    {
        var metadata = await _metadata(cancellationToken).ConfigureAwait(false);
        var endpoint = metadata.IntrospectionEndpoint ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        var form = Form.Of(null, null, ("token", token.Reveal()));
        return await SendAsync(endpoint, form, false, () => new(form), cancellationToken).ConfigureAwait(false);
    }

    /// <summary>Revokes a refresh token or an access token (RFC 7009).</summary>
    public async Task RevokeAsync(ZitadelSecret token, CancellationToken cancellationToken = default)
    {
        var metadata = await _metadata(cancellationToken).ConfigureAwait(false);
        var endpoint = metadata.RevocationEndpoint ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        var hint = token is ZitadelRefreshToken ? "refresh_token" : "access_token";
        var form = Form.Of(null, null, ("token", token.Reveal()), ("token_type_hint", hint));
        await SendAsync(endpoint, form, true, () => new(form), cancellationToken).ConfigureAwait(false);
    }

    private async Task<ZitadelClaims> SendAsync(string url, IReadOnlyList<KeyValuePair<string, string>> form, bool empty,
        Func<ValueTask<IReadOnlyList<KeyValuePair<string, string>>>> again, CancellationToken cancellationToken)
    {
        var before = _nonces.GetValueOrDefault(url);
        try
        {
            return await AttemptAsync(url, form, empty, cancellationToken).ConfigureAwait(false);
        }
        catch (ZitadelAuthException error) when (error.ServerError == "use_dpop_nonce" && _nonces.GetValueOrDefault(url) != before)
        {
            var fresh = await again().ConfigureAwait(false);
            return await AttemptAsync(url, fresh, empty, cancellationToken).ConfigureAwait(false);
        }
    }

    private async Task<ZitadelClaims> AttemptAsync(string url, IReadOnlyList<KeyValuePair<string, string>> form, bool empty,
        CancellationToken cancellationToken)
    {
        // A credential adds or replaces single values; repeated resource values are kept beside them.
        var single = form.Where(p => p.Key != "resource").ToDictionary(p => p.Key, p => p.Value, StringComparer.Ordinal);
        var issuer = (await _metadata(cancellationToken).ConfigureAwait(false)).Issuer;
        var initial = new ZitadelTokenRequest(url,
            new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase) { ["accept"] = "application/json" }, single, issuer, _clientId);
        var prepared = await _credential.AuthenticateAsync(initial, cancellationToken).ConfigureAwait(false);
        using var request = new HttpRequestMessage(HttpMethod.Post, prepared.Url);
        request.Content = new FormUrlEncodedContent(prepared.Body.Concat(form.Where(p => p.Key == "resource")));
        foreach (var (name, value) in prepared.Headers) request.Headers.TryAddWithoutValidation(name, value);
        if (_dpop is not null)
        {
            var proof = await _dpop.ProofAsync("POST", prepared.Url, null, _nonces.GetValueOrDefault(url), cancellationToken).ConfigureAwait(false);
            request.Headers.TryAddWithoutValidation("dpop", proof);
        }
        HttpResponseMessage response;
        string text;
        try
        {
            (response, text) = await Services.SendAsync(request, cancellationToken).ConfigureAwait(false);
        }
        catch (Exception cause)
        {
            cancellationToken.ThrowIfCancellationRequested();
            throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
        }
        if (_dpop is not null && response.Headers.TryGetValues("dpop-nonce", out var nonces)) _nonces[url] = nonces.First();
        ZitadelClaims? parsed = null;
        try
        {
            using var document = JsonDocument.Parse(text);
            if (document.RootElement.ValueKind == JsonValueKind.Object) parsed = new ZitadelClaims(document.RootElement);
        }
        catch (JsonException)
        {
            // Not a JSON answer.
        }
        if (response.IsSuccessStatusCode && (parsed is not null || empty)) return parsed ?? new ZitadelClaims(default);
        var status = (int)response.StatusCode;
        var down = status >= 500 || status == 429 || response.IsSuccessStatusCode;
        var consent = parsed?.String("error") == "consent_required";
        var consentUrl = consent && parsed?.String("consent_url") is { } raw && Uri.TryCreate(raw, UriKind.Absolute, out var link) ? link : null;
        throw new ZitadelAuthException(down ? ZitadelErrorCode.ServerUnavailable : ZitadelErrorCode.ServerRefused,
            serverError: parsed?.String("error"), serverDescription: parsed?.String("error_description"),
            consentUrl: consentUrl, consentCause: consent ? parsed?.String("cause") : null);
    }
}

public sealed class ZitadelRevocation(ZitadelTokenClient client)
{
    public Task RevokeAsync(ZitadelSecret token, CancellationToken cancellationToken = default) => client.RevokeAsync(token, cancellationToken);
}

/// <summary>Renews tokens with the refresh token, one time for parallel callers and across instances.</summary>
public sealed class ZitadelTokenRenewer(ZitadelTokenClient client, ZitadelSealer sealer, ZitadelServices services)
{
    private const string NoTime = "0001-01-01T00:00:00Z";
    private readonly ConcurrentDictionary<string, Lazy<Task<ZitadelTokenSet>>> _running = new(StringComparer.Ordinal);

    public Task<ZitadelTokenSet> RenewAsync(ZitadelTokenSet set, ZitadelResourceUrl? resource = null,
        CancellationToken cancellationToken = default)
    {
        var refresh = set.RefreshToken ?? throw new ZitadelAuthException(ZitadelErrorCode.RenewalRefused);
        cancellationToken.ThrowIfCancellationRequested();
        var key = $"zitadel:renewal:{Crypto.Sha256(refresh.Reveal())}";
        var slot = resource?.Value ?? "";
        var job = $"{key} {slot}";
        // The job does not end with the caller that started it: others wait for it, and the refresh token is used once.
        var work = _running.GetOrAdd(job, _ => new(() => Task.Run(() => Telemetry.Observe(ZitadelAttributes.SpanSessionRenew, async activity =>
        {
            var result = "temporary_failure";
            try
            {
                var next = await RenewSlotAsync(key, set, refresh, slot).ConfigureAwait(false);
                result = "renewed";
                return next;
            }
            catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.RenewalRefused)
            {
                result = "refused";
                throw;
            }
            finally
            {
                activity?.SetTag(ZitadelAttributes.RenewalResult, result);
                Telemetry.Count(ZitadelAttributes.MetricSessionRenewals, (ZitadelAttributes.RenewalResult, result));
                _running.TryRemove(job, out var _);
            }
        })))).Value;
        return work.WaitAsync(cancellationToken);
    }

    private Task<ZitadelTokenSet> RenewSlotAsync(string key, ZitadelTokenSet old, ZitadelRefreshToken refresh, string slot)
    {
        var lease = TimeSpan.FromSeconds(Math.Ceiling(services.Timeout.TotalSeconds) * 2);
        return services.Locker.WithLockAsync(key, async token =>
        {
            var cached = await CachedAsync(key).ConfigureAwait(false);
            if (cached?.GetValueOrDefault(slot) is { } found) return found;
            var current = cached?.Values.LastOrDefault()?.RefreshToken ?? refresh;
            ZitadelTokenSet next;
            try
            {
                next = await client.RequestAsync(new ZitadelRefreshGrant(current,
                    resources: slot.Length == 0 ? null : [ZitadelResourceUrl.From(slot)]), token).ConfigureAwait(false);
            }
            catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.ServerRefused
                && error.ServerError is "invalid_grant" or "invalid_request")
            {
                if ((await CachedAsync(key).ConfigureAwait(false))?.GetValueOrDefault(slot) is { } other) return other;
                throw new ZitadelAuthException(ZitadelErrorCode.RenewalRefused, cause: error);
            }
            var full = next with
            {
                RefreshToken = next.RefreshToken ?? current,
                IdToken = next.IdToken ?? old.IdToken,
                Scopes = next.Scopes.Count > 0 ? next.Scopes : old.Scopes,
            };
            var sets = new Dictionary<string, ZitadelTokenSet>(cached ?? [], StringComparer.Ordinal);
            sets.Remove(slot);
            sets[slot] = full;
            await RememberAsync(key, sets, full.RefreshToken!).ConfigureAwait(false);
            if (!current.Equals(refresh))
                await RememberAsync($"zitadel:renewal:{Crypto.Sha256(current.Reveal())}", sets, full.RefreshToken!).ConfigureAwait(false);
            return full;
        }, lease, lease);
    }

    private async Task RememberAsync(string key, Dictionary<string, ZitadelTokenSet> sets, ZitadelRefreshToken latest)
    {
        var wire = new JsonObject();
        foreach (var (slot, set) in sets)
        {
            wire[slot] = new JsonObject
            {
                ["AccessToken"] = set.AccessToken.Reveal(),
                ["ExpiresAt"] = set.ExpiresAt?.UtcDateTime.ToString("yyyy-MM-dd'T'HH:mm:ss.fff'Z'", CultureInfo.InvariantCulture) ?? NoTime,
                ["IDToken"] = set.IdToken?.Reveal() ?? "",
                ["Scopes"] = set.Scopes.Count > 0 ? new JsonArray([.. set.Scopes.Select(s => (JsonNode)s.Value)]) : null,
            };
        }
        var sealedValue = sealer.Seal("renewal", new JsonObject { ["RefreshToken"] = latest.Reveal(), ["Sets"] = wire }.ToJsonString());
        try { await services.Cache.PutAsync(key, sealedValue, TimeSpan.FromSeconds(60)).ConfigureAwait(false); }
        catch (Exception) { /* The renewal itself worked. */ }
    }

    private async Task<Dictionary<string, ZitadelTokenSet>?> CachedAsync(string key)
    {
        string? sealedValue;
        try { sealedValue = await services.Cache.GetAsync(key).ConfigureAwait(false); }
        catch (Exception) { return null; }
        if (sealedValue is null || sealer.Open("renewal", sealedValue) is not { } plain) return null;
        using var document = JsonDocument.Parse(plain);
        var renewal = new ZitadelClaims(document.RootElement);
        var sets = new Dictionary<string, ZitadelTokenSet>(StringComparer.Ordinal);
        if (renewal.Get("Sets") is { ValueKind: JsonValueKind.Object } stored)
        {
            foreach (var entry in stored.EnumerateObject())
            {
                var set = new ZitadelClaims(entry.Value);
                var expires = set.String("ExpiresAt") ?? NoTime;
                sets[entry.Name] = new ZitadelTokenSet(ZitadelAccessToken.From(set.String("AccessToken") ?? ""))
                {
                    ExpiresAt = expires.StartsWith("0001-", StringComparison.Ordinal) ? null
                        : DateTimeOffset.Parse(expires, CultureInfo.InvariantCulture),
                    RefreshToken = ZitadelRefreshToken.From(renewal.String("RefreshToken") ?? ""),
                    IdToken = set.String("IDToken") is { Length: > 0 } id ? ZitadelIdToken.From(id) : null,
                    Scopes = [.. set.Strings("Scopes").Select(ZitadelScope.From)],
                };
            }
        }
        return sets;
    }
}
