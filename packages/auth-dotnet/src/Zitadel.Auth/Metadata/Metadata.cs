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

public sealed class ZitadelDiscovery(ZitadelServices services)
{
    public async Task<ZitadelServerMetadata> DiscoverAsync(string issuer, CancellationToken cancellationToken = default)
    {
        var key = $"zitadel:metadata:{issuer}";
        var cached = await services.Cache.GetAsync(key, cancellationToken).ConfigureAwait(false);
        if (cached is not null)
        {
            using var stored = JsonDocument.Parse(cached);
            return ZitadelServerMetadata.Parse(stored.RootElement, issuer);
        }
        return await Telemetry.Observe(ZitadelAttributes.SpanMetadataFetch, async activity =>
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
                JsonDocument? document = null;
                string body;
                try
                {
                    using var request = new HttpRequestMessage(HttpMethod.Get, address);
                    request.Headers.Add("accept", "application/json");
                    (response, body) = await services.SendAsync(request, cancellationToken).ConfigureAwait(false);
                    activity?.SetTag(ZitadelAttributes.StatusCode, (int)response.StatusCode);
                    if (response.IsSuccessStatusCode) document = JsonDocument.Parse(body);
                }
                catch (Exception cause)
                {
                    cancellationToken.ThrowIfCancellationRequested();
                    throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
                }
                if (document is not null)
                {
                    using (document)
                    {
                        var metadata = ZitadelServerMetadata.Parse(document.RootElement, issuer);
                        await services.Cache.PutAsync(key, body, TimeSpan.FromHours(1), cancellationToken).ConfigureAwait(false);
                        return metadata;
                    }
                }
                down |= (int)response.StatusCode >= 500;
            }
            throw new ZitadelAuthException(down ? ZitadelErrorCode.ServerUnavailable : ZitadelErrorCode.ServerRefused);
        }, (ZitadelAttributes.ServerAddress, Telemetry.Host(issuer))).ConfigureAwait(false);
    }
}
