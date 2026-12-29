using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth.Mcp;

public sealed record ZitadelMcpClientOptions
{
    public IReadOnlyList<IZitadelRegistration>? Registrations { get; init; }
    public IZitadelTokenStore? Store { get; init; }
    public string? RedirectUrl { get; init; }
    public IReadOnlyList<ZitadelScope>? Scopes { get; init; }
    public IReadOnlyList<ZitadelScope>? ServerScopes { get; init; }
    public IReadOnlyList<ZitadelIssuer>? AllowedIssuers { get; init; }
    public int MaxStepUps { get; init; } = 2;
    /// <summary>
    /// The origins of the MCP servers, such as https://mcp.example.com, that get the client ID and credential of
    /// the application. http is accepted on the own machine only. Default: none. It does not apply to Registrations.
    /// </summary>
    public IReadOnlyList<string>? AppClientServers { get; init; }
}

/// <summary>Calls MCP servers with the authorization of a user or of the application.</summary>
public sealed class ZitadelMcpClient
{
    private const int AttemptSeconds = 600;
    private const int RecordSeconds = 30 * 86_400;
    private static readonly string[] ReservedScopes = ["urn:zitadel:", "team:", "idp:"];

    private sealed record Stored
    {
        public required string Owner { get; init; }
        public required string Server { get; init; }
        public required string Issuer { get; init; }
        public required string ClientId { get; init; }
        public IReadOnlyList<string>? Scopes { get; init; }
        public string? Verifier { get; init; }
        public string? Access { get; init; }
        public string? Refresh { get; init; }
        public long? Expires { get; init; }
        public int? StepUps { get; init; }
        public override string ToString() => "Stored";
    }

    private static readonly JsonSerializerOptions Wire = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.CamelCase,
        DefaultIgnoreCondition = System.Text.Json.Serialization.JsonIgnoreCondition.WhenWritingNull,
    };

    private sealed record Discovered(ZitadelServerMetadata Metadata, IReadOnlyList<string> ScopesSupported);

    private readonly ZitadelAuth _auth;
    private readonly ZitadelMcpClientOptions _options;
    private readonly IZitadelTokenStore _store;
    private readonly string _redirectUrl;
    private readonly IReadOnlyList<IZitadelRegistration> _registrations;
    private readonly ZitadelSealer _sealer;
    private readonly ZitadelServices _services;
    private readonly HttpMessageInvoker _checked;
    private readonly IReadOnlySet<string> _appClientServers;

    public ZitadelMcpClient(ZitadelAuth auth, ZitadelMcpClientOptions? options = null)
    {
        options ??= new();
        var redirectUrl = options.RedirectUrl ?? auth.Config.RedirectUrl;
        if (!Uri.TryCreate(redirectUrl, UriKind.Absolute, out var url) || (url.Scheme != "https" && url.Host is not ("localhost" or "127.0.0.1" or "[::1]")) || redirectUrl.Contains('#'))
            throw ZitadelAuthException.Config("redirectUrl");
        if (options.Registrations is { Count: 0 }) throw ZitadelAuthException.Config("registrations");
        if (options.Store is null) auth.Options.Warn?.Invoke(ZitadelAuthException.Config("store"));
        // Nobody else could open what this process seals with its own key.
        else if (auth.Config.Secrets is not { Count: > 0 } && options.Store is not ZitadelMemoryTokenStore)
            throw ZitadelAuthException.Config("secrets");
        _auth = auth;
        _appClientServers = (options.AppClientServers ?? []).Select(ServerOrigin).ToHashSet(StringComparer.Ordinal);
        _options = options;
        _redirectUrl = redirectUrl!;
        _store = options.Store ?? new ZitadelMemoryTokenStore(auth.Services.Clock);
        _registrations = options.Registrations ??
        [
            new ZitadelFixedRegistration(ZitadelIssuer.From(auth.Config.Issuer), ZitadelClientId.From(auth.Config.ClientId ?? ""), auth.Credential),
        ];
        _sealer = new(auth.Config.Secrets ?? [ZitadelSecret.From(Base64Url.Encode(RandomNumberGenerator.GetBytes(32)))]);
        _checked = new(new Http2Negotiation(ZitadelAddresses.CheckedHandler()));
        var services = auth.Services;
        _services = new ZitadelServices(new Guarded(this), services.Clock, services.Random, services.Cache, services.Locker, services.Timeout);
    }

    private sealed class Guarded(ZitadelMcpClient client) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken) =>
            client.GuardedAsync(request, null, cancellationToken);
    }

    /// <summary>Every request of this client: never to a private address, never following a redirect.</summary>
    private async Task<HttpResponseMessage> GuardedAsync(HttpRequestMessage request, string? named, CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        if (AllowedPrivate(url.Host)) return await _auth.Services.Http.SendAsync(request, cancellationToken).ConfigureAwait(false);
        var host = url.Host.Trim('[', ']');
        var literal = url.HostNameType is UriHostNameType.IPv4 or UriHostNameType.IPv6;
        if (url.Scheme != "https" || host == "localhost" || (literal && ZitadelAddresses.IsPrivate(host)))
            throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        try
        {
            if (_auth.Options.Http is null) return await _checked.SendAsync(request, cancellationToken).ConfigureAwait(false);
            var found = literal ? [IPAddress.Parse(host)] : await Dns.GetHostAddressesAsync(host, cancellationToken).ConfigureAwait(false);
            if (found.Length == 0 || found.Any(a => ZitadelAddresses.IsPrivate(a.ToString()))) throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
            request.Options.Set(ZitadelPinnedAddress.Option, found[0]);
            return await _auth.Services.Http.SendAsync(request, cancellationToken).ConfigureAwait(false);
        }
        catch (HttpRequestException error) when (error.InnerException is ZitadelAuthException refused)
        {
            throw refused;
        }
        catch (System.Net.Sockets.SocketException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        }
    }

    private bool AllowedPrivate(string host) => _auth.Options.AllowedPrivateHosts?.Contains(host) ?? false;

    /// <summary>A client for one user. Throws login_required with the address to send them to.</summary>
    public async Task<HttpClient> ConnectAsync(ZitadelResourceUrl server, string owner, CancellationToken cancellationToken = default)
    {
        if (string.IsNullOrEmpty(owner)) throw ZitadelAuthException.Config("owner");
        var address = Address(server);
        if (await GrantAsync(server.Value, owner, cancellationToken).ConfigureAwait(false) is null)
        {
            var challenge = await ProbeAsync(server.Value, cancellationToken).ConfigureAwait(false);
            await LoginAsync(server.Value, owner, challenge, null, null, cancellationToken).ConfigureAwait(false);
        }
        return new HttpClient(new Sender((request, token) => CallAsync(server, address, owner, request, token)));
    }

    /// <summary>A client with the application's own token.</summary>
    public async Task<HttpClient> ConnectServiceAsync(ZitadelResourceUrl server, CancellationToken cancellationToken = default)
    {
        var address = Address(server);
        (string Token, long Until)? held = null;
        var found = await ResourceAsync(server.Value, await ProbeAsync(server.Value, cancellationToken).ConfigureAwait(false), cancellationToken).ConfigureAwait(false);
        var gate = new SemaphoreSlim(1, 1);

        async Task<string> TokenAsync(string? rejected, CancellationToken token)
        {
            await gate.WaitAsync(token).ConfigureAwait(false);
            try
            {
                var soon = _services.Clock.Now().ToUnixTimeSeconds() + 30;
                if (held is { } current && current.Token != rejected && current.Until > soon) return current.Token;
                found = await ResourceAsync(server.Value, null, token).ConfigureAwait(false);
                var (_, tokens) = await TokenClientAsync(found.Issuer, server.Value, token).ConfigureAwait(false);
                var set = await tokens.RequestAsync(new ZitadelServiceGrant(
                    [.. FromServer(found.Scopes).Select(ZitadelScope.From), .. _options.Scopes ?? []], [server]), token).ConfigureAwait(false);
                held = (set.AccessToken.Reveal(), set.ExpiresAt?.ToUnixTimeSeconds() ?? 0);
                return held.Value.Token;
            }
            finally
            {
                gate.Release();
            }
        }

        return new HttpClient(new Sender(async (request, token) =>
        {
            var origin = Covered(address, request);
            await BufferAsync(request, token).ConfigureAwait(false);
            var first = await TokenAsync(null, token).ConfigureAwait(false);
            var response = await WithTokenAsync(request, first, origin, token).ConfigureAwait(false);
            var error = Challenge(response)?.Error;
            if (response.StatusCode == HttpStatusCode.Unauthorized && error == "invalid_token")
                response = await WithTokenAsync(request, await TokenAsync(first, token).ConfigureAwait(false), origin, token).ConfigureAwait(false);
            else if (error is "insufficient_scope" or "insufficient_user_authentication")
                throw new ZitadelAuthException(ZitadelErrorCode.PermissionMissing);
            return response;
        }));
    }

    private sealed class Sender(Func<HttpRequestMessage, CancellationToken, Task<HttpResponseMessage>> send) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken) =>
            send(request, cancellationToken);
    }

    private static ZitadelChallenge? Challenge(HttpResponseMessage response) =>
        response.Headers.NonValidated.TryGetValues("www-authenticate", out var values) ? ZitadelChallenge.Parse(values.ToArray()) : null;

    private static async Task BufferAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        if (request.Content is not null) await request.Content.LoadIntoBufferAsync(cancellationToken).ConfigureAwait(false);
    }

    private Task<HttpResponseMessage> WithTokenAsync(HttpRequestMessage request, string token, string origin, CancellationToken cancellationToken)
    {
        var copy = new HttpRequestMessage(request.Method, request.RequestUri) { Content = request.Content, Version = request.Version };
        foreach (var header in request.Headers.NonValidated) copy.Headers.TryAddWithoutValidation(header.Key, header.Value);
        Messages.SetHeader(copy, "authorization", $"Bearer {token}");
        return GuardedAsync(copy, origin, cancellationToken);
    }

    private Uri Address(ZitadelResourceUrl server)
    {
        if (!Uri.TryCreate(server.Value, UriKind.Absolute, out var address) || address.Fragment.Length > 0
            || (address.Scheme != "https" && !AllowedPrivate(address.Host)))
            throw ZitadelAuthException.Config("server");
        return address;
    }

    /// <summary>The origin of an entry of AppClientServers, which names nothing but a server.</summary>
    private static string ServerOrigin(string entry)
    {
        if (!Uri.TryCreate(entry, UriKind.Absolute, out var url)
            || !(url.Scheme == "https" || (url.Scheme == "http" && url.Host is "localhost" or "127.0.0.1" or "[::1]"))
            || url.AbsolutePath != "/" || url.UserInfo.Length > 0 || entry.AsSpan().IndexOfAny("?#*") >= 0)
            throw ZitadelAuthException.Config("appClientServers");
        return url.GetLeftPart(UriPartial.Authority);
    }

    /// <summary>A token goes only to addresses below the server it was issued for.</summary>
    private static string Covered(Uri basis, HttpRequestMessage request)
    {
        var target = request.RequestUri!;
        var origin = basis.GetLeftPart(UriPartial.Authority);
        var path = target.AbsolutePath;
        var under = target.GetLeftPart(UriPartial.Authority) == origin
            && !path.Contains("%2f", StringComparison.OrdinalIgnoreCase) && !path.Contains("%5c", StringComparison.OrdinalIgnoreCase)
            && (path == basis.AbsolutePath || path.StartsWith($"{basis.AbsolutePath.TrimEnd('/')}/", StringComparison.Ordinal));
        return under ? origin : throw ZitadelAuthException.Config("url");
    }

    public async Task<ZitadelResourceUrl> FinishAsync(HttpRequestMessage request, string owner, CancellationToken cancellationToken = default)
    {
        static ZitadelAuthException Invalid() => new(ZitadelErrorCode.CallbackInvalid);
        var parameters = Query.Parse(request.RequestUri!.Query);
        var state = parameters.Get("state");
        var attempt = string.IsNullOrEmpty(state) ? null
            : Open(await _store.TakeAsync(Key("attempt", state), cancellationToken).ConfigureAwait(false));
        if (attempt?.Verifier is not { } verifier || attempt.Owner != owner) throw Invalid();
        var metadata = (await DiscoverAsync(attempt.Issuer, cancellationToken).ConfigureAwait(false)).Metadata;
        var answer = new ZitadelAuthorizeAnswer(parameters, state!, "", verifier, attempt.Issuer, metadata.AuthorizationResponseIssParameterSupported);
        await new ZitadelStateStep().AcceptAsync(answer, cancellationToken).ConfigureAwait(false);
        await new ZitadelIssuerStep().AcceptAsync(answer, cancellationToken).ConfigureAwait(false);
        var code = parameters.Get("code");
        if (parameters.Get("error") is not null) throw new ZitadelAuthException(ZitadelErrorCode.LoginRefused);
        if (string.IsNullOrEmpty(code)) throw Invalid();
        var server = ZitadelResourceUrl.From(attempt.Server);
        var (clientId, client) = await TokenClientAsync(attempt.Issuer, attempt.Server, cancellationToken).ConfigureAwait(false);
        if (clientId != attempt.ClientId) throw Invalid();
        var set = await client.RequestAsync(new ZitadelCodeGrant(code, verifier, _redirectUrl, [server]), cancellationToken).ConfigureAwait(false);
        await LockedAsync(attempt.Server, owner, _ => SaveAsync(attempt with { Verifier = null }, set, cancellationToken), cancellationToken).ConfigureAwait(false);
        return server;
    }

    private async Task<JsonObject?> JsonAsync(string url, CancellationToken cancellationToken)
    {
        try
        {
            using var request = new HttpRequestMessage(HttpMethod.Get, url);
            request.Headers.TryAddWithoutValidation("accept", "application/json");
            using var timeout = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
            timeout.CancelAfter(_services.Timeout);
            using var response = await GuardedAsync(request, null, timeout.Token).ConfigureAwait(false);
            if (!response.IsSuccessStatusCode) return null;
            try { await response.Content.LoadIntoBufferAsync(1 << 20, timeout.Token).ConfigureAwait(false); }
            catch (HttpRequestException) { throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused); }
            var text = await response.Content.ReadAsStringAsync(timeout.Token).ConfigureAwait(false);
            if (text.Length > 1 << 20) throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
            try { return JsonNode.Parse(text) as JsonObject; }
            catch (JsonException) { return null; }
        }
        catch (Exception cause) when (cause is not ZitadelAuthException && !cancellationToken.IsCancellationRequested)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
        }
    }

    private static List<string> Texts(JsonNode? value) =>
        value is JsonArray a ? [.. a.OfType<JsonValue>().Where(v => v.GetValueKind() == JsonValueKind.String).Select(v => v.GetValue<string>())] : [];

    private async Task<Discovered> DiscoverAsync(string issuer, CancellationToken cancellationToken)
    {
        var url = new Uri(issuer);
        var origin = url.GetLeftPart(UriPartial.Authority);
        var path = url.AbsolutePath.TrimEnd('/');
        var urls = new List<string> { $"{origin}/.well-known/oauth-authorization-server{path}", $"{origin}/.well-known/openid-configuration{path}" };
        if (path.Length > 0) urls.Add($"{origin}{path}/.well-known/openid-configuration");
        foreach (var address in urls)
        {
            if (await JsonAsync(address, cancellationToken).ConfigureAwait(false) is not { } document) continue;
            if (!Texts(document["code_challenge_methods_supported"]).Contains("S256")) break;
            using var parsed = JsonDocument.Parse(document.ToJsonString());
            return new(ZitadelServerMetadata.Parse(parsed.RootElement, issuer), Texts(document["scopes_supported"]));
        }
        throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
    }

    private async Task<ZitadelRegisteredClient> ClientForAsync(ZitadelServerMetadata metadata, string server, CancellationToken cancellationToken)
    {
        // The own client is only for a server that the developer listed.
        var applies = _options.Registrations is not null || _appClientServers.Contains(new Uri(server).GetLeftPart(UriPartial.Authority));
        foreach (var registration in applies ? _registrations : [])
            if (await registration.ClientAsync(metadata, cancellationToken).ConfigureAwait(false) is { } found) return found;
        throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
    }

    private async Task<(string ClientId, ZitadelTokenClient Tokens)> TokenClientAsync(string issuer, string server, CancellationToken cancellationToken)
    {
        var metadata = (await DiscoverAsync(issuer, cancellationToken).ConfigureAwait(false)).Metadata;
        var client = await ClientForAsync(metadata, server, cancellationToken).ConfigureAwait(false);
        return (client.ClientId.Value, new ZitadelTokenClient(_ => Task.FromResult(metadata), client.Credential, _services, client.ClientId));
    }

    private async Task<ZitadelChallenge?> ProbeAsync(string server, CancellationToken cancellationToken)
    {
        try
        {
            using var request = new HttpRequestMessage(HttpMethod.Get, server);
            using var timeout = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
            timeout.CancelAfter(_services.Timeout);
            using var response = await GuardedAsync(request, null, timeout.Token).ConfigureAwait(false);
            return Challenge(response);
        }
        catch (Exception cause) when (cause is not ZitadelAuthException && !cancellationToken.IsCancellationRequested)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
        }
    }

    private async Task<(string Issuer, IReadOnlyList<string> Scopes)> ResourceAsync(string server, ZitadelChallenge? challenge, CancellationToken cancellationToken)
    {
        var url = new Uri(server);
        var origin = url.GetLeftPart(UriPartial.Authority);
        var known = $"{origin}/.well-known/oauth-protected-resource";
        (string, string)[] lookups = challenge?.ResourceMetadata is { Length: > 0 } named
            ? [(named, server)]
            : [($"{known}{(url.AbsolutePath == "/" ? "" : url.AbsolutePath)}", server), (known, origin)];
        foreach (var (address, expected) in lookups)
        {
            if (await JsonAsync(address, cancellationToken).ConfigureAwait(false) is not { } document) continue;
            if (document["resource"] is not JsonValue r || !r.TryGetValue(out string? resource)
                || Text.WithoutDefaultPort(resource) != Text.WithoutDefaultPort(expected)) break;
            var issuer = Texts(document["authorization_servers"])
                .FirstOrDefault(one => _options.AllowedIssuers is not { } allowed || allowed.Any(a => a.Value == one))
                ?? throw new ZitadelAuthException(ZitadelErrorCode.IssuerNotAllowed);
            return (issuer, Texts(document["scopes_supported"]));
        }
        throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
    }

    /// <summary>A server cannot ask for scopes that widen what the token means at ZITADEL.</summary>
    private IEnumerable<string> FromServer(params IEnumerable<string>?[] lists)
    {
        var accepted = _options.ServerScopes?.Select(s => s.Value).ToList();
        return lists.SelectMany(l => l ?? []).SelectMany(e => e.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries))
            .Where(scope => accepted?.Contains(scope) ?? !ReservedScopes.Any(start => scope.StartsWith(start, StringComparison.OrdinalIgnoreCase)));
    }

    /// <summary>Always throws login_required with the authorization address.</summary>
    private async Task LoginAsync(string server, string owner, ZitadelChallenge? challenge, IReadOnlyList<string>? earlier, int? stepUps,
        CancellationToken cancellationToken)
    {
        var resource = await ResourceAsync(server, challenge, cancellationToken).ConfigureAwait(false);
        var discovered = await DiscoverAsync(resource.Issuer, cancellationToken).ConfigureAwait(false);
        var endpoint = discovered.Metadata.AuthorizationEndpoint ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        var clientId = (await ClientForAsync(discovered.Metadata, server, cancellationToken).ConfigureAwait(false)).ClientId.Value;
        var asked = challenge?.Scope ?? resource.Scopes;
        var scopes = FromServer(earlier, asked)
            .Concat((_options.Scopes ?? []).Select(s => s.Value))
            .Concat(discovered.ScopesSupported.Contains("offline_access") ? ["offline_access"] : [])
            .Distinct().ToList();
        var request = await new ZitadelStateStep(_services.Random).PrepareAsync(new([]), cancellationToken).ConfigureAwait(false);
        request = await new ZitadelPkceStep(_services.Random).PrepareAsync(request, cancellationToken).ConfigureAwait(false);
        var attempt = new Stored
        {
            Owner = owner,
            Server = server,
            Issuer = resource.Issuer,
            ClientId = clientId,
            Scopes = scopes,
            Verifier = request.Verifier,
            StepUps = stepUps,
        };
        await KeepAsync(owner, Key("attempt", request.State), attempt, AttemptSeconds, cancellationToken).ConfigureAwait(false);
        var values = request.Params.Where(p => p.Key != "nonce").ToList();
        values.Add(new("response_type", "code"));
        values.Add(new("client_id", clientId));
        values.Add(new("redirect_uri", _redirectUrl));
        values.Add(new("resource", server));
        if (scopes.Count > 0) values.Add(new("scope", string.Join(' ', scopes)));
        if (challenge?.AcrValues is { } acr) values.Add(new("acr_values", string.Join(' ', acr)));
        if (challenge?.MaxAgeSeconds is { } age) values.Add(new("max_age", age.ToString(System.Globalization.CultureInfo.InvariantCulture)));
        throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired, loginUrl: new Uri(Query.Append(endpoint, values)));
    }

    private async Task<HttpResponseMessage> CallAsync(ZitadelResourceUrl server, Uri address, string owner, HttpRequestMessage request,
        CancellationToken cancellationToken)
    {
        var origin = Covered(address, request);
        await BufferAsync(request, cancellationToken).ConfigureAwait(false);
        var grant = await GrantAsync(server.Value, owner, cancellationToken).ConfigureAwait(false);
        if (grant is null)
        {
            await LoginAsync(server.Value, owner, null, null, null, cancellationToken).ConfigureAwait(false);
        }
        if (grant!.Expires is { } expires && expires <= _services.Clock.Now().ToUnixTimeSeconds() + 30)
            grant = await RenewAsync(server, owner, grant, cancellationToken).ConfigureAwait(false);
        var response = await WithTokenAsync(request, grant.Access!, origin, cancellationToken).ConfigureAwait(false);
        var challenge = Challenge(response);
        var error = challenge?.Error;
        if (response.StatusCode == HttpStatusCode.Unauthorized && error == "invalid_token")
        {
            grant = await RenewAsync(server, owner, grant, cancellationToken).ConfigureAwait(false);
            response = await WithTokenAsync(request, grant.Access!, origin, cancellationToken).ConfigureAwait(false);
        }
        else if (response.StatusCode == HttpStatusCode.Forbidden && error == "insufficient_scope")
        {
            var stepUps = (grant.StepUps ?? 0) + 1;
            if (stepUps > _options.MaxStepUps) throw new ZitadelAuthException(ZitadelErrorCode.PermissionMissing);
            await CountAsync(server.Value, owner, stepUps, cancellationToken).ConfigureAwait(false);
            await LoginAsync(server.Value, owner, challenge, grant.Scopes, stepUps, cancellationToken).ConfigureAwait(false);
        }
        else if (response.StatusCode == HttpStatusCode.Unauthorized && error == "insufficient_user_authentication")
        {
            await LoginAsync(server.Value, owner, challenge, grant.Scopes, grant.StepUps, cancellationToken).ConfigureAwait(false);
        }
        else if (response.IsSuccessStatusCode && grant.StepUps is > 0)
        {
            await CountAsync(server.Value, owner, null, cancellationToken).ConfigureAwait(false);
        }
        return response;
    }

    private static string Canonical(string server)
    {
        var url = new Uri(server);
        var path = url.AbsolutePath.EndsWith('/') ? url.AbsolutePath[..^1] : url.AbsolutePath;
        return $"{url.GetLeftPart(UriPartial.Authority)}{path}{url.Query}";
    }

    private Task<T> LockedAsync<T>(string server, string owner, Func<CancellationToken, Task<T>> work, CancellationToken cancellationToken)
    {
        var time = TimeSpan.FromSeconds(Math.Ceiling(_services.Timeout.TotalSeconds) * 2);
        return _services.Locker.WithLockAsync(Key("token", owner, Canonical(server)), work, time, time, cancellationToken);
    }

    private Task CountAsync(string server, string owner, int? stepUps, CancellationToken cancellationToken) =>
        LockedAsync(server, owner, async lease =>
        {
            if (await GrantAsync(server, owner, lease).ConfigureAwait(false) is { } current)
                await PutAsync(current with { StepUps = stepUps }, lease).ConfigureAwait(false);
            return true;
        }, cancellationToken);

    private async Task<Stored> RenewAsync(ZitadelResourceUrl server, string owner, Stored old, CancellationToken cancellationToken)
    {
        var renewed = await LockedAsync(server.Value, owner, async lease =>
        {
            var current = await GrantAsync(server.Value, owner, lease).ConfigureAwait(false);
            if (current is null || current.Access != old.Access) return current;
            if (current.Refresh is null) return null;
            try
            {
                var (clientId, client) = await TokenClientAsync(current.Issuer, server.Value, lease).ConfigureAwait(false);
                if (clientId != current.ClientId) return null;
                var next = await client.RequestAsync(new ZitadelRefreshGrant(ZitadelRefreshToken.From(current.Refresh), resources: [server]), lease).ConfigureAwait(false);
                return await SaveAsync(current, next, lease).ConfigureAwait(false);
            }
            catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.ServerRefused && error.ServerError is not null)
            {
                return null;
            }
        }, cancellationToken).ConfigureAwait(false);
        if (renewed is null) await LoginAsync(server.Value, owner, null, old.Scopes, null, cancellationToken).ConfigureAwait(false);
        return renewed!;
    }

    private static string Key(params string[] parts) =>
        $"zitadel:mcp:{Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(string.Join('\0', parts))))}";

    private string Seal(Stored value) => _sealer.Seal("mcp-client", JsonSerializer.Serialize(value, Wire));

    private Stored? Open(string? value)
    {
        var plain = value is null ? null : _sealer.Open("mcp-client", value);
        return plain is null ? null : JsonSerializer.Deserialize<Stored>(plain, Wire);
    }

    private async Task<Stored?> GrantAsync(string server, string owner, CancellationToken cancellationToken)
    {
        var found = Open(await _store.GetAsync(Key("token", owner, Canonical(server)), cancellationToken).ConfigureAwait(false));
        return found?.Access is null ? null : found;
    }

    private Task PutAsync(Stored grant, CancellationToken cancellationToken) =>
        KeepAsync(grant.Owner, Key("token", grant.Owner, Canonical(grant.Server)), grant, RecordSeconds, cancellationToken);

    private Task KeepAsync(string owner, string key, Stored record, int lifeSeconds, CancellationToken cancellationToken) =>
        _store is ZitadelMemoryTokenStore memory
            ? memory.PutOwnedAsync(owner, key, Seal(record), TimeSpan.FromSeconds(lifeSeconds))
            : _store.PutAsync(key, Seal(record), TimeSpan.FromSeconds(lifeSeconds), cancellationToken);

    private async Task<Stored> SaveAsync(Stored record, ZitadelTokenSet tokens, CancellationToken cancellationToken)
    {
        var now = _services.Clock.Now();
        var grant = record with
        {
            Access = tokens.AccessToken.Reveal(),
            Refresh = tokens.RefreshToken?.Reveal() ?? record.Refresh,
            Expires = (tokens.ExpiresAt ?? now.AddSeconds(3600)).ToUnixTimeSeconds(),
        };
        await PutAsync(grant, cancellationToken).ConfigureAwait(false);
        return grant;
    }
}
