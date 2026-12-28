using System.Text.Json;

namespace Zitadel.Auth;

/// <summary>Addresses and abilities of one login server, from discovery or passed by hand.</summary>
public sealed record ZitadelServerMetadata(string Issuer, string TokenEndpoint)
{
    public string? AuthorizationEndpoint { get; init; }
    public string? KeysUrl { get; init; }
    public string? IntrospectionEndpoint { get; init; }
    public string? RevocationEndpoint { get; init; }
    public string? EndSessionEndpoint { get; init; }
    public string? UserinfoEndpoint { get; init; }
    public bool AuthorizationResponseIssParameterSupported { get; init; }
    public bool ClientIdMetadataDocumentSupported { get; init; }
    public IReadOnlyList<string>? DpopSigningAlgValuesSupported { get; init; }

    internal static bool IsSecureUrl(string value) => Uri.TryCreate(value, UriKind.Absolute, out var url) && Text.IsSecure(url);

    public static ZitadelServerMetadata Parse(JsonElement document, string issuer)
    {
        if (document.ValueKind != JsonValueKind.Object) throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        var source = new ZitadelClaims(document);
        if (source.String("issuer") != issuer) throw new ZitadelAuthException(ZitadelErrorCode.IssuerMismatch);
        string? Address(string name) => source.String(name) is { } value && IsSecureUrl(value) ? value : null;
        var token = Address("token_endpoint") ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        return new ZitadelServerMetadata(issuer, token)
        {
            AuthorizationEndpoint = Address("authorization_endpoint"),
            KeysUrl = Address("jwks_uri"),
            IntrospectionEndpoint = Address("introspection_endpoint"),
            RevocationEndpoint = Address("revocation_endpoint"),
            EndSessionEndpoint = Address("end_session_endpoint"),
            UserinfoEndpoint = Address("userinfo_endpoint"),
            AuthorizationResponseIssParameterSupported = source.Get("authorization_response_iss_parameter_supported")?.ValueKind == JsonValueKind.True,
            ClientIdMetadataDocumentSupported = source.Get("client_id_metadata_document_supported")?.ValueKind == JsonValueKind.True,
            DpopSigningAlgValuesSupported = source.Get("dpop_signing_alg_values_supported") is { ValueKind: JsonValueKind.Array } ? source.Strings("dpop_signing_alg_values_supported") : null,
        };
    }
}

/// <summary>
/// Reads and caches the metadata of an issuer. While the server fails for a short time, the old copy is used for
/// 24 hours at most, and the server is asked again after 30 seconds. An invalid answer is an error.
/// </summary>
public sealed class ZitadelDiscovery(ZitadelServices services)
{
    private const long FreshSeconds = 3600;
    private static readonly TimeSpan Retry = TimeSpan.FromSeconds(30);
    private static readonly TimeSpan Kept = TimeSpan.FromHours(24);

    private sealed class Outcome
    {
        public bool Temporary { get; set; }
        public bool Invalid { get; set; }
    }

    public async Task<ZitadelServerMetadata> DiscoverAsync(string issuer, CancellationToken cancellationToken = default)
    {
        var key = $"zitadel:metadata:{issuer}";
        var cached = await Tolerate(async () => await services.Cache.GetAsync(key, cancellationToken).ConfigureAwait(false), null, cancellationToken).ConfigureAwait(false);
        var (old, freshUntil) = Read(cached, issuer);
        if (old is not null && freshUntil > services.Seconds) return old;
        if (old is not null && !await Tolerate(async () => await services.Cache.AddIfAbsentAsync($"zitadel:metadata-retry:{issuer}", Retry, cancellationToken).ConfigureAwait(false), true, cancellationToken).ConfigureAwait(false))
            return old;
        var outcome = new Outcome();
        try
        {
            return await FetchAsync(issuer, key, outcome, cancellationToken).ConfigureAwait(false);
        }
        catch (ZitadelAuthException) when (old is not null && outcome.Temporary)
        {
            return old;
        }
        catch (ZitadelAuthException) when (old is not null && outcome.Invalid)
        {
            await PutAsync(key, "{}", TimeSpan.FromSeconds(1), cancellationToken).ConfigureAwait(false);
            throw;
        }
    }

    private static (ZitadelServerMetadata? Metadata, long Until) Read(string? cached, string issuer)
    {
        if (cached is null) return default;
        try
        {
            using var stored = JsonDocument.Parse(cached);
            var until = stored.RootElement.GetProperty("until").GetInt64();
            return (ZitadelServerMetadata.Parse(stored.RootElement.GetProperty("document"), issuer), until);
        }
        catch (Exception error) when (error is JsonException or KeyNotFoundException or InvalidOperationException or FormatException or ZitadelAuthException)
        {
            return default;
        }
    }

    /// <summary>A cache that fails holds nothing and takes nothing.</summary>
    private static async Task<T> Tolerate<T>(Func<Task<T>> work, T otherwise, CancellationToken cancellationToken)
    {
        try { return await work().ConfigureAwait(false); }
        catch (Exception) when (!cancellationToken.IsCancellationRequested) { return otherwise; }
    }

    private Task<bool> PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken) =>
        Tolerate(async () =>
        {
            await services.Cache.PutAsync(key, value, life, cancellationToken).ConfigureAwait(false);
            return true;
        }, false, cancellationToken);

    private Task<ZitadelServerMetadata> FetchAsync(string issuer, string key, Outcome outcome, CancellationToken cancellationToken) =>
        Telemetry.Observe(ZitadelAttributes.SpanMetadataFetch, async activity =>
        {
            var url = new Uri(issuer);
            var path = url.AbsolutePath.EndsWith('/') ? url.AbsolutePath[..^1] : url.AbsolutePath;
            var trimmed = issuer.EndsWith('/') ? issuer[..^1] : issuer;
            var down = false;
            foreach (var address in new[]
            {
                $"{trimmed}/.well-known/openid-configuration",
                $"{url.GetLeftPart(UriPartial.Authority)}/.well-known/oauth-authorization-server{path}",
            })
            {
                HttpResponseMessage response;
                string body;
                try
                {
                    using var request = new HttpRequestMessage(HttpMethod.Get, address);
                    request.Headers.Add("accept", "application/json");
                    (response, body) = await services.SendAsync(request, cancellationToken).ConfigureAwait(false);
                    activity?.SetTag(ZitadelAttributes.StatusCode, (int)response.StatusCode);
                }
                catch (Exception cause)
                {
                    cancellationToken.ThrowIfCancellationRequested();
                    outcome.Temporary = true;
                    throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
                }
                if (response.IsSuccessStatusCode)
                {
                    try
                    {
                        using var document = JsonDocument.Parse(body);
                        var metadata = ZitadelServerMetadata.Parse(document.RootElement, issuer);
                        var entry = $$"""{"until":{{services.Seconds + FreshSeconds}},"document":{{body}}}""";
                        await PutAsync(key, entry, Kept, cancellationToken).ConfigureAwait(false);
                        return metadata;
                    }
                    catch (JsonException cause)
                    {
                        outcome.Invalid = true;
                        throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
                    }
                    catch (ZitadelAuthException)
                    {
                        outcome.Invalid = true;
                        throw;
                    }
                }
                down |= (int)response.StatusCode >= 500 || (int)response.StatusCode == 429;
            }
            outcome.Temporary = down;
            outcome.Invalid = !down;
            throw new ZitadelAuthException(down ? ZitadelErrorCode.ServerUnavailable : ZitadelErrorCode.ServerRefused);
        }, (ZitadelAttributes.ServerAddress, Telemetry.Host(issuer)));
}
