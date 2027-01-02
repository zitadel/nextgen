using System.Net;
using System.Text;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Mcp;

public sealed record ZitadelRegisteredClient(ZitadelClientId ClientId, IZitadelCredential Credential);

/// <summary>How the MCP client is known to an authorization server.</summary>
public interface IZitadelRegistration
{
    Task<ZitadelRegisteredClient?> ClientAsync(ZitadelServerMetadata server, CancellationToken cancellationToken = default);
}

/// <summary>A client that was registered at one issuer beforehand.</summary>
public sealed class ZitadelFixedRegistration(ZitadelIssuer issuer, ZitadelClientId clientId, IZitadelCredential? credential = null) : IZitadelRegistration
{
    private readonly ZitadelRegisteredClient _client = new(clientId, credential ?? new ZitadelPublicCredential(clientId));

    public Task<ZitadelRegisteredClient?> ClientAsync(ZitadelServerMetadata server, CancellationToken cancellationToken = default) =>
        Task.FromResult(server.Issuer == issuer.Value ? _client : null);
}

public sealed record ZitadelClientInfo(string Name, IReadOnlyList<Uri> RedirectUrls)
{
    public string? ApplicationType { get; init; }
    public Uri? ClientUrl { get; init; }
    public Uri? LogoUrl { get; init; }
    public IReadOnlyList<string>? GrantTypes { get; init; }
    public IReadOnlyList<string>? ResponseTypes { get; init; }
}

/// <summary>A client ID metadata document: its address is the client ID.</summary>
public sealed class ZitadelClientDocument : IZitadelRegistration
{
    private readonly Uri _url;
    private readonly JsonObject _fields;
    private readonly IZitadelSigner? _signer;
    private readonly int _cacheForSeconds;

    public ZitadelClientDocument(Uri url, ZitadelClientInfo info, IZitadelSigner? signer = null, int cacheForSeconds = 3600)
    {
        if (url.Scheme != "https" || url.AbsolutePath == "/" || url.Fragment.Length > 0 || url.UserInfo.Length > 0
            || string.IsNullOrEmpty(info.Name) || info.RedirectUrls.Count == 0 || cacheForSeconds < 0)
            throw ZitadelAuthException.Config("clientDocument");
        _url = url;
        _signer = signer;
        _cacheForSeconds = cacheForSeconds;
        static JsonArray Array(IEnumerable<string> values) => new([.. values.Select(v => (JsonNode)v)]);
        static bool Local(Uri u) => u.Scheme is not ("http" or "https") || u.Host is "localhost" or "127.0.0.1" or "[::1]";
        var key = signer?.PublicKey();
        _fields = new JsonObject
        {
            ["client_id"] = url.AbsoluteUri,
            ["client_name"] = info.Name,
            ["redirect_uris"] = Array(info.RedirectUrls.Select(u => u.AbsoluteUri)),
            ["application_type"] = info.ApplicationType ?? (info.RedirectUrls.All(Local) ? "native" : "web"),
        };
        if (info.ClientUrl is not null) _fields["client_uri"] = info.ClientUrl.AbsoluteUri;
        if (info.LogoUrl is not null) _fields["logo_uri"] = info.LogoUrl.AbsoluteUri;
        _fields["grant_types"] = Array(info.GrantTypes ?? ["authorization_code", "refresh_token"]);
        _fields["response_types"] = Array(info.ResponseTypes ?? ["code"]);
        _fields["token_endpoint_auth_method"] = key is not null ? "private_key_jwt" : "none";
        if (key is not null)
        {
            var jwk = key.Jwk.DeepClone().AsObject();
            jwk["alg"] = key.Algorithm;
            jwk["use"] = "sig";
            if (key.KeyId is { } id) jwk["kid"] = id.Value;
            _fields["jwks"] = new JsonObject { ["keys"] = new JsonArray(jwk) };
        }
    }

    public string ToJson() => _fields.ToJsonString();

    /// <summary>Serves the document at its own address.</summary>
    public HttpResponseMessage Handle(HttpRequestMessage request)
    {
        static HttpResponseMessage Status(HttpStatusCode code) => new(code) { Content = new ByteArrayContent([]) };
        if (request.RequestUri!.AbsolutePath != _url.AbsolutePath) return Status(HttpStatusCode.NotFound);
        if (request.Method != HttpMethod.Get && request.Method != HttpMethod.Head)
        {
            var refused = Status(HttpStatusCode.MethodNotAllowed);
            refused.Content.Headers.TryAddWithoutValidation("allow", "GET, HEAD");
            return refused;
        }
        var response = new HttpResponseMessage { Content = new ByteArrayContent(request.Method == HttpMethod.Head ? [] : Encoding.UTF8.GetBytes(ToJson())) };
        response.Content.Headers.TryAddWithoutValidation("content-type", "application/json");
        response.Headers.TryAddWithoutValidation("cache-control", $"public, max-age={_cacheForSeconds}");
        return response;
    }

    public Task<ZitadelRegisteredClient?> ClientAsync(ZitadelServerMetadata server, CancellationToken cancellationToken = default)
    {
        if (!server.ClientIdMetadataDocumentSupported) return Task.FromResult<ZitadelRegisteredClient?>(null);
        var clientId = ZitadelClientId.From(_url.AbsoluteUri);
        IZitadelCredential credential = _signer is null ? new ZitadelPublicCredential(clientId) : new ZitadelSignedCredential(_signer, clientId);
        return Task.FromResult<ZitadelRegisteredClient?>(new(clientId, credential));
    }
}
