using System.Collections.Concurrent;
using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;
using ModelContextProtocol.Server;

namespace Zitadel.Auth.Mcp;

/// <summary>What the endpoint verified, set on the request that reaches the MCP server.</summary>
public sealed record ZitadelMcpAuthInfo(ZitadelPrincipal Principal, ZitadelAccessToken Token,
    IReadOnlyDictionary<string, JsonObject> Calls)
{
    public static readonly HttpRequestOptionsKey<ZitadelMcpAuthInfo> Key = new("zitadel.auth.mcp");
}

public sealed record ZitadelMcpEndpointOptions
{
    public required ZitadelResourceUrl ResourceUrl { get; init; }
    public string? MetadataUrl { get; init; }
    public IZitadelTokenVerifier? Verifier { get; init; }
    public IReadOnlyList<ZitadelAudience>? Audiences { get; init; }
    public IReadOnlyList<ZitadelScope>? Scopes { get; init; }
    public IReadOnlyList<ZitadelPrincipalKind>? Callers { get; init; }
    public int? BodyLimit { get; init; }
    public IReadOnlyList<string>? Hosts { get; init; }
    public IReadOnlyList<string>? Origins { get; init; }
    public bool AnonymousListing { get; init; } = true;
    public IReadOnlyList<string>? ConsentOrigins { get; init; }
    public bool VisibleToEveryone { get; init; }
    public bool RulesPerRequest { get; init; }
    public IReadOnlyList<string>? MfaAcrValues { get; init; }
    public IReadOnlyList<IZitadelProofChecker>? Proofs { get; init; }
    public IZitadelCoazEvaluator? Decider { get; init; }
    /// <summary>The address of an AuthZEN decision point, instead of <see cref="Decider"/>.</summary>
    public string? AuthZen { get; init; }
    public IZitadelExpressionEvaluator? ExpressionEvaluator { get; init; }
}

/// <summary>Stands in front of an MCP server: verifies the caller, applies the rules and filters lists.</summary>
public sealed partial class ZitadelMcpEndpoint : IListSource
{
    private const int MaxSubscriptions = 19;
    private const string ExposedHeaders = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce";
    private const string AllowedHeaders =
        "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name";
    private const int SessionSeconds = 24 * 60 * 60;
    private const int MaxAnonymous = 1000;
    private const int IdleSeconds = 30 * 60;
    private const int MaxSessionRules = 100;
    private const string ModernProtocol = "2026-07-28";

    private sealed class Seen(string session, DateTimeOffset at, long order)
    {
        public string Session { get; } = session;
        public DateTimeOffset At { get; set; } = at;
        /// <summary>The order of use, for two uses at the same instant.</summary>
        public long Order { get; set; } = order;
    }

    private readonly ZitadelAuth _auth;

    /// <summary>The instance whose guards share the caller of this endpoint.</summary>
    internal object? GuardOwner => GuardChain.OwnerOf(_auth.Guards.Login());
    private readonly Func<HttpRequestMessage, CancellationToken, Task<HttpResponseMessage>> _handler;
    private readonly ZitadelMcpEndpointOptions _options;
    private readonly Uri _resource;
    private readonly string _metadataUrl;
    private readonly int _bodyLimit;
    private readonly HashSet<string> _hosts;
    private readonly IReadOnlyList<ZitadelPrincipalKind> _callers;
    private readonly HashSet<string> _origins;
    private readonly IReadOnlyList<IZitadelProofChecker> _proofs;
    private readonly IZitadelCoazEvaluator? _decider;
    private readonly UrlQuestions _questions;
    private readonly ListFilter _lists;
    private Task<Rules>? _rules;
    private readonly ConditionalRefusals _refusals = new();
    private readonly ConcurrentDictionary<string, Seen> _anonymous = new();
    private readonly object _anonymousGate = new();
    private long _uses;
    private DateTimeOffset _relisted = DateTimeOffset.MinValue;
    private readonly ConcurrentDictionary<string, CancellationTokenSource> _streams = new();
    private readonly ConcurrentDictionary<string, Task<Rules>> _sessions = new();

    private sealed class ConditionalRefusals
    {
        private readonly System.Runtime.CompilerServices.ConditionalWeakTable<HttpResponseMessage, string> _codes = new();
        public void Set(HttpResponseMessage response, string code) => _codes.AddOrUpdate(response, code);
        public string? Get(HttpResponseMessage response) => _codes.TryGetValue(response, out var code) ? code : null;
    }

    [GeneratedRegex(@"^mcp-param-[!#$%&'*+.^_`|~0-9a-z-]+\z", RegexOptions.IgnoreCase)]
    private static partial Regex ParameterHeader();
    [GeneratedRegex(@"^[a-z][a-z0-9+.-]*://[^/?#@\\]+\z", RegexOptions.IgnoreCase)]
    private static partial Regex BareOrigin();
    [GeneratedRegex("""arguments((?:\??\.\??[A-Za-z_]\w*|\[\s*\\?(?:["']|\\u0022|\\u0027)[^"'\\]*\\?(?:["']|\\u0022|\\u0027)\s*\])+)""")]
    private static partial Regex ArgumentPath();
    [GeneratedRegex(@"[A-Za-z_]\w*")]
    private static partial Regex Word();

    public ZitadelMcpEndpoint(ZitadelAuth auth, Func<HttpRequestMessage, CancellationToken, Task<HttpResponseMessage>> handler,
        ZitadelMcpEndpointOptions options)
    {
        static ZitadelAuthException Invalid(string field) => ZitadelAuthException.Config(field);
        if (!Uri.TryCreate(options.ResourceUrl.Value, UriKind.Absolute, out var resource)
            || (resource.Scheme != "https" && resource.Host is not ("localhost" or "127.0.0.1" or "[::1]")))
            throw Invalid("resourceUrl");
        var metadataUrl = options.MetadataUrl ?? new ZitadelResourceDocument(options.ResourceUrl, []).Url;
        if (!Uri.TryCreate(metadataUrl, UriKind.Absolute, out var metadata) || Origin(metadata) != Origin(resource)) throw Invalid("metadataUrl");
        var limit = options.BodyLimit ?? 1024 * 1024;
        if (limit < 64 * 1024 || limit > 16 * 1024 * 1024) throw Invalid("bodyLimit");
        if (options.Callers is { Count: 0 }) throw Invalid("callers");
        _proofs = options.Proofs ?? [];
        if (Binding.SchemeChecker(_proofs) is not null && !Binding.AllowsBearer(_proofs) && options.AnonymousListing)
            throw Invalid("anonymousListing");
        _auth = auth;
        _origins = [Origin(resource)];
        foreach (var one in options.Origins ?? [])
        {
            if (!Uri.TryCreate(one, UriKind.Absolute, out var origin) || origin.Host.Length == 0) throw Invalid("origins");
            _origins.Add(Origin(origin));
        }
        if (options.AuthZen is not null)
        {
            if (options.Decider is not null) throw Invalid("decider");
            if (options.AuthZen.Length == 0) throw Invalid("authzen");
            _decider = new ZitadelAuthZenDecider(auth, options.AuthZen);
        }
        else
        {
            _decider = options.Decider;
        }
        _resource = resource;
        _handler = handler;
        _options = options;
        // Every token for a shared audience works at each server that accepts it.
        if (options.Audiences?.Any(a => a.Value != options.ResourceUrl.Value) == true) auth.Options.Warn?.Invoke(Invalid("audiences"));
        _metadataUrl = metadataUrl;
        _bodyLimit = limit;
        _hosts = [.. (options.Hosts ?? [resource.Authority]).Select(HostOf)];
        _callers = options.Callers ?? [ZitadelPrincipalKind.User];
        _questions = new(auth, options.ResourceUrl.Value);
        _lists = new(this);
    }

    private static string Origin(Uri url) => url.GetLeftPart(UriPartial.Authority).ToLowerInvariant();

    /// <summary>The principal of the call that the MCP server handles.</summary>
    public static ZitadelPrincipal? Caller(HttpRequestMessage request) =>
        request.Options.TryGetValue(ZitadelMcpAuthInfo.Key, out var info) ? info.Principal : null;

    public Func<HttpRequestMessage, HttpResponseMessage> ServerCard(ZitadelServerCard card) =>
        ZitadelServerCards.ServerCard(_options.ResourceUrl.Value, card);

    public Func<HttpRequestMessage, HttpResponseMessage> AiCatalog(IReadOnlyList<Uri>? cards = null)
    {
        var own = new UriBuilder(_resource);
        own.Path = $"{own.Path.TrimEnd('/')}/server-card";
        return ZitadelServerCards.AiCatalog(cards ?? [own.Uri]);
    }

    public Task<ZitadelUrlQuestionState> AskUrlAsync(ZitadelToolContext context, ZitadelUrlQuestion question, CancellationToken cancellationToken = default) =>
        _questions.AskAsync(context, question, cancellationToken);

    public Task<ZitadelUrlQuestionState> AskConsentAsync(ZitadelToolContext context, ZitadelAuthException error) =>
        Task.FromResult(_questions.AskConsent(context, error, _options.ConsentOrigins ?? []));

    public Task<ZitadelUrlAnswer> UrlAnswerAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) =>
        _questions.AnswerAsync(request, cancellationToken);

    public async Task<HttpResponseMessage> MetadataAsync(CancellationToken cancellationToken = default)
    {
        var scopes = (await ScopesAsync(cancellationToken).ConfigureAwait(false)).Select(ZitadelScope.From).ToList();
        var document = new ZitadelResourceDocument(_options.ResourceUrl, [_auth.Issuer], scopes, _options.Proofs);
        var response = new HttpResponseMessage { Content = new StringContent(document.ToJson(), null, "application/json") };
        response.Headers.TryAddWithoutValidation("access-control-allow-origin", "*");
        return response;
    }

    private async Task<List<string>> ScopesAsync(CancellationToken cancellationToken)
    {
        Rules? rules = null;
        try { rules = await LoadRulesAsync(null, null, cancellationToken).ConfigureAwait(false); }
        catch (Exception) when (!cancellationToken.IsCancellationRequested) { /* The configured scopes are enough then. */ }
        var scopes = new List<string>((_options.Scopes ?? []).Select(s => s.Value));
        foreach (var entry in rules is null ? [] : rules.Tools.Concat(rules.Prompts).Concat(rules.Resources))
            if (entry.Meta?[ZitadelPolicy.AccessKey] is JsonObject access && access["scopes"] is JsonArray found)
                scopes.AddRange(found.Select(Json.Text).OfType<string>());
        return [.. scopes.Distinct()];
    }

    public async Task<HttpResponseMessage> HandleAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        var response = await ServeAsync(request, cancellationToken).ConfigureAwait(false);
        var challenge = string.Join(", ", response.Headers.NonValidated.TryGetValues("www-authenticate", out var values) ? values.ToArray() : []);
        if (response.StatusCode == HttpStatusCode.Unauthorized && challenge.Length > 0 && !challenge.Contains("scope=\"", StringComparison.Ordinal))
        {
            var scopes = await ScopesAsync(cancellationToken).ConfigureAwait(false);
            if (scopes.Count > 0)
            {
                var all = response.Headers.NonValidated["www-authenticate"].ToArray();
                response.Headers.Remove("www-authenticate");
                foreach (var one in all)
                    response.Headers.TryAddWithoutValidation("www-authenticate",
                        one.Replace("resource_metadata=", $"scope=\"{string.Join(' ', scopes)}\", resource_metadata=", StringComparison.Ordinal));
            }
        }
        var origin = Messages.Header(request, "origin");
        if (origin is null || !AllowsOrigin(origin) || request.RequestUri!.AbsolutePath == new Uri(_metadataUrl).AbsolutePath) return response;
        response.Headers.TryAddWithoutValidation("access-control-allow-origin", origin);
        response.Headers.TryAddWithoutValidation("access-control-expose-headers", ExposedHeaders);
        response.Headers.TryAddWithoutValidation("vary", "Origin");
        return response;
    }

    private bool AllowsOrigin(string header) =>
        BareOrigin().IsMatch(header) && Uri.TryCreate(header, UriKind.Absolute, out var url) && _origins.Contains(Origin(url));

    private string HostOf(string host)
    {
        var port = _resource.Scheme == "https" ? ":443" : ":80";
        var lower = host.ToLowerInvariant();
        return lower.EndsWith(port, StringComparison.Ordinal) ? lower[..^port.Length] : lower;
    }

    private static HttpResponseMessage Status(int status) => new((HttpStatusCode)status) { Content = new ByteArrayContent([]) };

    private async Task<HttpResponseMessage> ServeAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        if (request.Method == HttpMethod.Get && url.AbsolutePath == new Uri(_metadataUrl).AbsolutePath)
            return await MetadataAsync(cancellationToken).ConfigureAwait(false);
        var host = Messages.Header(request, "host") ?? url.Authority;
        if (!_hosts.Contains(HostOf(host))) return Status(421);
        var origin = Messages.Header(request, "origin");
        if (origin is not null && !AllowsOrigin(origin)) return Status(403);
        if (origin is not null && request.Method == HttpMethod.Options && Messages.Header(request, "access-control-request-method") is not null)
        {
            var asked = (Messages.Header(request, "access-control-request-headers") ?? "").Split(',', StringSplitOptions.TrimEntries)
                .Where(n => ParameterHeader().IsMatch(n));
            var preflight = Status(204);
            preflight.Headers.TryAddWithoutValidation("access-control-allow-methods", "GET, POST, DELETE");
            preflight.Headers.TryAddWithoutValidation("access-control-allow-headers", string.Join(", ", [AllowedHeaders, .. asked]));
            preflight.Headers.TryAddWithoutValidation("access-control-max-age", "600");
            return preflight;
        }
        byte[]? body = null;
        JsonNode? parsed = null;
        if (request.Method == HttpMethod.Post)
        {
            body = [];
            if (request.Content is not null)
            {
                try { await request.Content.LoadIntoBufferAsync(_bodyLimit, cancellationToken).ConfigureAwait(false); }
                catch (HttpRequestException) { return Status(413); }
                body = await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
                if (body.Length > _bodyLimit) return Status(413);
            }
            try { parsed = Protocol.ParseStrict(body); }
            catch (Exception error) when (error is JsonException or ArgumentException or InvalidOperationException) { return Status(400); }
        }
        var added = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        HttpResponseMessage Answered(HttpResponseMessage response)
        {
            foreach (var (name, value) in added) response.Headers.TryAddWithoutValidation(name, value);
            return response;
        }
        var method = Json.Text((parsed as JsonObject)?["method"]);
        if (method != "tools/call") return Answered(await RouteAsync(request, body, parsed, null, added, cancellationToken).ConfigureAwait(false));
        return Answered(await Telemetry.Observe(ZitadelAttributes.SpanMcpCall, async activity =>
        {
            var response = await RouteAsync(request, body, parsed, activity, added, cancellationToken).ConfigureAwait(false);
            var code = _refusals.Get(response) ?? ((int)response.StatusCode >= 500 ? ZitadelErrorCode.ServerUnavailable
                : (int)response.StatusCode >= 400 ? ZitadelErrorCode.TokenInvalid : null);
            if (code is not null) activity?.SetTag(ZitadelAttributes.ErrorCode, code);
            return response;
        }, (ZitadelAttributes.McpMethod, method), (ZitadelAttributes.ServerAddress, Telemetry.Host(_auth.Issuer))).ConfigureAwait(false));
    }

    private async Task<HttpResponseMessage> RouteAsync(HttpRequestMessage request, byte[]? body, JsonNode? parsed,
        System.Diagnostics.Activity? activity, Dictionary<string, string> added, CancellationToken cancellationToken)
    {
        var sent = Binding.ReadToken(request);
        var (scheme, token) = (sent.Scheme, sent.Token);
        if (sent.Invalid) return Refuse(400, ZitadelErrorCode.TokenInvalid, new() { Error = "invalid_request" }, scheme);
        ZitadelPrincipal? principal = null;
        if (token is not null)
        {
            try
            {
                IReadOnlyList<ZitadelAudience> audiences = _options.Audiences is { Count: > 0 } given ? given : [ZitadelAudience.From(_options.ResourceUrl.Value)];
                principal = await (_options.Verifier ?? _auth.TokenVerifier).VerifyAsync(ZitadelAccessToken.From(token),
                    new ZitadelExpectation(ZitadelIssuer.From(_auth.Issuer), audiences, null), cancellationToken).ConfigureAwait(false);
            }
            catch (ZitadelAuthException error)
            {
                return error.Temporary ? Unavailable(error.Code) : Refuse(401, error.Code, new() { Error = "invalid_token" }, scheme);
            }
            var refused = await CheckProofsAsync(request, body, scheme, principal, added, cancellationToken).ConfigureAwait(false);
            if (refused is not null) return refused;
        }
        else if (!string.IsNullOrEmpty(Messages.Header(request, "authorization")))
        {
            return Refuse(401, ZitadelErrorCode.LoginRequired);
        }
        var session = Messages.Header(request, "mcp-session-id");
        var version = Messages.Header(request, "mcp-protocol-version");
        var calls = new Dictionary<string, JsonObject>(StringComparer.Ordinal);
        RpcContext? context = null;
        var bearer = token is null ? null : token;
        if (request.Method == HttpMethod.Post)
        {
            if (parsed is not JsonObject message) return Status(400);
            var method = Json.Text(message["method"]);
            if (method is not null && Protocol.Listings.ContainsKey(method) && message["params"] is JsonObject listed && listed.ContainsKey("cursor"))
            {
                listed.Remove("cursor");
                body = Encoding.UTF8.GetBytes(message.ToJsonString());
            }
            var stranger = session is null ? null : await CheckSessionAsync(session, principal, cancellationToken).ConfigureAwait(false);
            if (session is not null && stranger is null) context = new(session, version);
            var id = message["id"];
            if (method == "tools/call")
            {
                var parameters = Json.Object(message["params"]);
                calls[id?.ToJsonString() ?? "null"] = new JsonObject
                {
                    ["name"] = parameters["name"]?.DeepClone(),
                    ["arguments"] = parameters["arguments"]?.DeepClone(),
                };
                activity?.SetTag(ZitadelAttributes.McpTool, Json.Text(parameters["name"]));
            }
            var targets = Subscribed(message);
            if (targets is null) return Status(400);
            var decisions = new List<(JsonObject Message, List<JsonNode> Mappings)>();
            foreach (var target in targets)
            {
                var mappings = new List<JsonNode>();
                var refused = await CheckAsync(target, principal, bearer, mappings, context, scheme, cancellationToken).ConfigureAwait(false);
                if (refused is not null) return refused.StatusCode == HttpStatusCode.ServiceUnavailable ? stranger ?? refused : refused;
                foreach (var served in AsServed(target)) decisions.Add((served, mappings));
            }
            if (stranger is not null) return stranger;
            if (principal is not null)
            {
                foreach (var (asked, mappings) in decisions)
                {
                    var refused = await DecideAsync(principal, asked, mappings, cancellationToken).ConfigureAwait(false);
                    if (refused is not null) return refused;
                }
            }
        }
        else if (principal is null && !(_options.AnonymousListing && (request.Method == HttpMethod.Get || request.Method == HttpMethod.Delete)))
        {
            return Refuse(401, ZitadelErrorCode.LoginRequired);
        }
        else
        {
            var refused = principal is null ? null : CheckCaller(principal, scheme);
            if (refused is not null) return refused;
            var stranger = session is null ? null : await CheckSessionAsync(session, principal, cancellationToken).ConfigureAwait(false);
            if (stranger is not null) return stranger;
            context = session is null ? null : new(session, version);
        }

        using var forwarded = new HttpRequestMessage(request.Method, request.RequestUri);
        if (body is not null) forwarded.Content = new ByteArrayContent(body);
        foreach (var header in request.Headers.NonValidated)
            forwarded.Headers.TryAddWithoutValidation(header.Key, header.Value);
        if (request.Content is not null && forwarded.Content is not null)
            foreach (var header in request.Content.Headers.NonValidated)
                if (!header.Key.Equals("content-length", StringComparison.OrdinalIgnoreCase))
                    forwarded.Content.Headers.TryAddWithoutValidation(header.Key, header.Value);
        if (scheme == "DPoP") Messages.SetHeader(forwarded, "authorization", $"Bearer {token}");
        if (principal is not null) forwarded.Options.Set(ZitadelMcpAuthInfo.Key, new(principal, ZitadelAccessToken.From(token!), calls));
        foreach (var option in (IDictionary<string, object?>)request.Options)
            ((IDictionary<string, object?>)forwarded.Options).TryAdd(option.Key, option.Value);

        var key = session is null ? null : SessionKey(session);
        var anonymousStream = request.Method == HttpMethod.Get && principal is null && key is not null;
        var answer = await _handler(forwarded, cancellationToken).ConfigureAwait(false);
        if (anonymousStream && answer.IsSuccessStatusCode && answer.Content is not null)
            answer = await EndWhenClaimedAsync(key!, answer, cancellationToken).ConfigureAwait(false);
        if (request.Method == HttpMethod.Delete && key is not null && answer.IsSuccessStatusCode && _anonymous.TryRemove(key, out _))
            EndStreams(key);
        var made = answer.Headers.NonValidated.TryGetValues("mcp-session-id", out var madeValues) ? madeValues.First() : null;
        if (made is not null && made != session)
        {
            var refused = await BindSessionAsync(made, principal, cancellationToken).ConfigureAwait(false);
            if (refused is not null)
            {
                answer.Dispose();
                return refused;
            }
        }
        var listing = Json.Text((parsed as JsonObject)?["method"]) is { } m && Protocol.Listings.TryGetValue(m, out var found) ? found : null;
        return await _lists.FilteredAsync(answer, new Asked(listing, principal, bearer, context, (parsed as JsonObject)?["id"]), cancellationToken).ConfigureAwait(false);
    }

    private static string SessionKey(string session) =>
        $"zitadel:mcp:session:{Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(session)))}";

    private static string OwnerOf(ZitadelPrincipal? principal) =>
        principal is null ? "anonymous" : new JsonArray(principal.Kind.ToString().ToLowerInvariant(), principal.Claims.String("iss"),
            principal.Claims.String("client_id") ?? principal.Claims.String("azp"), principal.Id.Value).ToJsonString();

    private async Task<HttpResponseMessage?> CheckSessionAsync(string session, ZitadelPrincipal? principal, CancellationToken cancellationToken)
    {
        var mine = OwnerOf(principal);
        HttpResponseMessage Unknown() => Refused(Status(404), ZitadelErrorCode.PermissionMissing);
        try
        {
            var key = SessionKey(session);
            var (cache, locker) = (_auth.Services.Cache, _auth.Services.Locker);
            var owner = await cache.GetAsync(key, cancellationToken).ConfigureAwait(false);
            if (owner == mine && principal is not null)
            {
                _anonymous.TryRemove(key, out _);
                return await BindSessionAsync(session, principal, cancellationToken).ConfigureAwait(false);
            }
            if (owner != "anonymous") return Unknown();
            return await locker.WithLockAsync<HttpResponseMessage?>(key, async lease =>
            {
                var now = await cache.GetAsync(key, lease).ConfigureAwait(false);
                if (now != "anonymous" && now != mine) return Unknown();
                if (principal is null || CheckCaller(principal) is null)
                {
                    await cache.PutAsync(key, mine, TimeSpan.FromSeconds(SessionSeconds), lease).ConfigureAwait(false);
                    if (principal is not null)
                    {
                        _anonymous.TryRemove(key, out _);
                        EndStreams(key);
                    }
                    else if (_anonymous.TryGetValue(key, out var known))
                    {
                        known.At = _auth.Services.Clock.Now();
                        known.Order = Interlocked.Increment(ref _uses);
                    }
                }
                return null;
            }, TimeSpan.FromSeconds(10), TimeSpan.FromSeconds(5), cancellationToken).ConfigureAwait(false);
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            Warn(error);
            return Unavailable(ZitadelErrorCode.ServerUnavailable);
        }
    }

    /// <summary>An anonymous event stream ends as soon as a signed in caller takes the session.</summary>
    private async Task<HttpResponseMessage> EndWhenClaimedAsync(string key, HttpResponseMessage answer, CancellationToken cancellationToken)
    {
        var claimed = _streams.GetOrAdd(key, _ => new CancellationTokenSource());
        try
        {
            if (await _auth.Services.Cache.GetAsync(key, cancellationToken).ConfigureAwait(false) != "anonymous") await claimed.CancelAsync().ConfigureAwait(false);
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            Warn(error);
            await claimed.CancelAsync().ConfigureAwait(false);
        }
        var source = await answer.Content.ReadAsStreamAsync(cancellationToken).ConfigureAwait(false);
        var content = new StreamContent(new EndingStream(source, claimed.Token));
        foreach (var header in answer.Content.Headers.NonValidated) content.Headers.TryAddWithoutValidation(header.Key, header.Value);
        answer.Content = content;
        return answer;
    }

    private void EndStreams(string key)
    {
        if (_streams.TryRemove(key, out var source)) source.Cancel();
    }

    private async Task<HttpResponseMessage?> BindSessionAsync(string session, ZitadelPrincipal? principal, CancellationToken cancellationToken)
    {
        try
        {
            var key = SessionKey(session);
            await _auth.Services.Cache.PutAsync(key, OwnerOf(principal), TimeSpan.FromSeconds(SessionSeconds), cancellationToken).ConfigureAwait(false);
            if (principal is null)
            {
                (string Key, string Session)? evicted;
                var idle = new List<string>();
                lock (_anonymousGate)
                {
                    evicted = MakeRoom(key, idle);
                    _anonymous[key] = new(session, _auth.Services.Clock.Now(), Interlocked.Increment(ref _uses));
                }
                idle.ForEach(EndStreams);
                if (evicted is { } one) await CloseAsync(one.Key, one.Session, cancellationToken).ConfigureAwait(false);
            }
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            Warn(error);
            return Unavailable(ZitadelErrorCode.ServerUnavailable);
        }
        return null;
    }

    private (string, string)? MakeRoom(string next, List<string> ended)
    {
        var idle = _auth.Services.Clock.Now().AddSeconds(-IdleSeconds);
        KeyValuePair<string, Seen>? oldest = null;
        foreach (var entry in _anonymous)
        {
            if (entry.Value.At < idle)
            {
                if (_anonymous.TryRemove(entry.Key, out _)) ended.Add(entry.Key);
            }
            else if (oldest is null || entry.Value.Order < oldest.Value.Value.Order) oldest = entry;
        }
        if (oldest is not { } found || _anonymous.ContainsKey(next) || _anonymous.Count < MaxAnonymous) return null;
        _anonymous.TryRemove(found.Key, out _);
        return (found.Key, found.Value.Session);
    }

    private async Task CloseAsync(string key, string session, CancellationToken cancellationToken)
    {
        var (cache, locker) = (_auth.Services.Cache, _auth.Services.Locker);
        try
        {
            var closed = await locker.WithLockAsync(key, async lease =>
            {
                if (await cache.GetAsync(key, lease).ConfigureAwait(false) != "anonymous") return false;
                await cache.PutAsync(key, "closed", TimeSpan.FromSeconds(SessionSeconds), lease).ConfigureAwait(false);
                return true;
            }, TimeSpan.FromSeconds(10), TimeSpan.FromSeconds(5), cancellationToken).ConfigureAwait(false);
            if (!closed) return;
            EndStreams(key);
            using var request = new HttpRequestMessage(HttpMethod.Delete, _options.ResourceUrl.Value);
            request.Headers.TryAddWithoutValidation("mcp-session-id", session);
            using var answer = await _handler(request, cancellationToken).ConfigureAwait(false);
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            Warn(error);
        }
    }

    public void Warn(Exception error) => _auth.Options.Warn?.Invoke(error);

    private HttpResponseMessage Refused(HttpResponseMessage response, string code)
    {
        _refusals.Set(response, code);
        return response;
    }

    private HttpResponseMessage Response(ZitadelRefuse refuse)
    {
        var response = refuse.Problem?.ToResponse() ?? Status(refuse.Status);
        foreach (var (name, value) in refuse.Headers) response.Headers.TryAddWithoutValidation(name, value);
        return Refused(response, refuse.Code);
    }

    private HttpResponseMessage Unavailable(string code) => RetryLater(503, code);

    private HttpResponseMessage RetryLater(int status, string code) =>
        Response(ZitadelRefuse.Of(status, code, headers: new Dictionary<string, string> { ["retry-after"] = "5" }));

    private HttpResponseMessage Refuse(int status, string code, ZitadelChallenge? values = null, string scheme = "", bool bound = false)
    {
        var fields = (values ?? new ZitadelChallenge()) with { ResourceMetadata = _metadataUrl };
        IReadOnlyList<ZitadelChallenge>? challenge = null;
        if (status == 401 || values is not null)
        {
            var all = Binding.Challenges(fields, scheme, _proofs);
            challenge = bound ? [.. all.Where(c => c.Scheme == "DPoP").Select(c => fields with { Scheme = "DPoP", Algs = c.Algs })] : all;
        }
        return Response(ZitadelRefuse.Of(status, code, challenge, problemDetails: status == 500));
    }

    private HttpResponseMessage? CheckCaller(ZitadelPrincipal principal, string scheme = "", bool bound = false)
    {
        if (!_callers.Contains(principal.Kind)) return Refuse(403, ZitadelErrorCode.PermissionMissing);
        var scopes = _options.Scopes ?? [];
        return scopes.All(principal.HasScope) ? null
            : Refuse(403, ZitadelErrorCode.PermissionMissing, new() { Error = "insufficient_scope", Scope = [.. scopes.Select(s => s.Value)] }, scheme, bound);
    }

    private async Task<HttpResponseMessage?> CheckProofsAsync(HttpRequestMessage request, byte[]? body, string scheme,
        ZitadelPrincipal principal, Dictionary<string, string> added, CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        var path = Binding.SchemeChecker(_proofs) is null ? url.AbsolutePath : _resource.AbsolutePath;
        using var seen = new HttpRequestMessage(request.Method, $"{url.GetLeftPart(UriPartial.Authority)}{path}{url.Query}");
        if (body is not null) seen.Content = new ByteArrayContent(body);
        foreach (var header in request.Headers.NonValidated) seen.Headers.TryAddWithoutValidation(header.Key, header.Value);
        if (request.Content is not null && seen.Content is not null)
            foreach (var header in request.Content.Headers.NonValidated) seen.Content.Headers.TryAddWithoutValidation(header.Key, header.Value);
        var (headers, refusal) = await Binding.CheckAsync(seen, _options.ResourceUrl.Value, scheme, principal.Claims, _proofs, cancellationToken).ConfigureAwait(false);
        foreach (var (name, value) in headers) added[name] = value;
        if (refusal is null) return null;
        return refusal.Status != 401 ? RetryLater(refusal.Status, refusal.Code) : Refuse(401, refusal.Code, new() { Error = refusal.Name }, scheme);
    }

    private static (string List, JsonNode? Name)? EntryOf(string method, JsonObject parameters) => method switch
    {
        "tools/call" => ("tools", parameters["name"]),
        "prompts/get" => ("prompts", parameters["name"]),
        "resources/read" or "resources/subscribe" or "resources/unsubscribe" => ("resources", parameters["uri"]),
        "completion/complete" => Json.Object(parameters["ref"]) is var reference && Json.Text(reference["type"]) == "ref/prompt"
            ? ("prompts", reference["name"]) : ("resources", reference["uri"]),
        _ => null,
    };

    private async Task<HttpResponseMessage?> CheckAsync(JsonObject message, ZitadelPrincipal? principal, string? bearer,
        List<JsonNode> mappings, RpcContext? context, string scheme, CancellationToken cancellationToken)
    {
        var method = Json.Text(message["method"]);
        var parameters = Json.Object(message["params"]);
        var named = method is null ? null : EntryOf(method, parameters);
        if (named is not { } target)
        {
            var unknown = method is not null && !Protocol.Open.Contains(method) && !method.StartsWith("notifications/", StringComparison.Ordinal);
            if (unknown && new[] { "name", "uri", "ref" }.Any(parameters.ContainsKey))
                return principal is null ? Refuse(401, ZitadelErrorCode.LoginRequired) : Refuse(403, ZitadelErrorCode.PermissionMissing);
            var anonymous = method is not null && _options.AnonymousListing
                && (Protocol.Open.Contains(method) || method.StartsWith("notifications/", StringComparison.Ordinal));
            if (principal is not null) return CheckCaller(principal, scheme);
            var decided = _decider is not null && ZitadelCoaz.NeedsDecision(method) && !Protocol.Listings.ContainsKey(method ?? "");
            return anonymous && !decided ? null : Refuse(401, ZitadelErrorCode.LoginRequired);
        }
        var entries = new List<ZitadelPolicy>();
        var names = new List<string>();
        try
        {
            var rules = await LoadRulesAsync(principal is null ? null : bearer, context, cancellationToken).ConfigureAwait(false);
            var forms = new List<string>();
            if (Json.Text(target.Name) is { } first) forms.Add(first);
            var normal = target.List == "resources" && forms.Count > 0 ? Addresses.Normal(forms[0]) : null;
            if (normal is not null) forms.Add(normal);
            List<Entry> Find() => [.. rules.List(target.List).Where(e => forms.Any(e.Match))];
            var matches = Find();
            var now = _auth.Services.Clock.Now();
            if (matches.Count == 0 && !_options.RulesPerRequest && (now - _relisted).TotalMilliseconds >= 1000)
            {
                _relisted = now;
                _rules = null;
                rules = await LoadRulesAsync(principal is null ? null : bearer, context, cancellationToken).ConfigureAwait(false);
                matches = Find();
            }
            var served = method == "completion/complete" ? null : normal;
            var written = target.List == "resources" && method != "completion/complete" && forms.Count > 0 ? forms[0] : null;
            var single = rules.Resources.Select(e => e.Address).OfType<string>().ToList();
            var disguised = written is not null && !single.Contains(written)
                && (!Addresses.ReadAsWritten(written) || single.Any(other => Addresses.Bare(other) == Addresses.Bare(written)));
            if (matches.Count == 0 || disguised || (served is not null && !matches.Any(e => e.Match(served))))
                return principal is null ? Refuse(401, ZitadelErrorCode.LoginRequired) : Refuse(403, ZitadelErrorCode.PermissionMissing);
            foreach (var entry in matches)
            {
                var mapping = entry.Meta?[ZitadelPolicy.CoazKey];
                if (entry.Meta?.ContainsKey(ZitadelPolicy.CoazKey) == true && mapping is null) throw ZitadelAuthException.Config("coaz");
                if (mapping is not null)
                {
                    if (_decider is null) throw ZitadelAuthException.Config("decider");
                    ZitadelCoaz.QuestionsOfMapping(mapping);
                    mappings.Add(mapping);
                }
                var access = entry.Meta?.ContainsKey(ZitadelPolicy.AccessKey) == true
                    ? ZitadelPolicy.Parse(entry.Meta[ZitadelPolicy.AccessKey]) : new ZitadelPolicy();
                names.AddRange(entry.Names);
                if (access.Team?.Argument is { } argument) names.Add(argument);
                if (mapping is not null)
                    names.AddRange(ArgumentPath().Matches(mapping.ToJsonString()).SelectMany(m => Word().Matches(m.Groups[1].Value.Replace("\\u0022", "\"").Replace("\\u0027", "'")).Select(w => w.Value)));
                entries.Add(access);
            }
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            Warn(error);
            return error is ZitadelAuthException { Code: ZitadelErrorCode.ConfigInvalid }
                ? Refuse(500, ZitadelErrorCode.ConfigInvalid)
                : Unavailable(ZitadelErrorCode.ServerUnavailable);
        }
        var unprovable = entries.Any(a => (a.Proof == ZitadelProof.DPoP && Binding.SchemeChecker(_proofs) is null) || (a.Public && !Binding.AllowsBearer(_proofs)));
        if (principal is null && (mappings.Count > 0 || unprovable))
            return Refuse(401, ZitadelErrorCode.LoginRequired, null, scheme, entries.Any(a => a.Proof == ZitadelProof.DPoP));
        if (unprovable)
        {
            Warn(ZitadelAuthException.Config("access"));
            return Refuse(500, ZitadelErrorCode.ConfigInvalid);
        }
        var arguments = Json.Object(parameters["arguments"]);
        foreach (var access in entries)
        {
            var refused = Apply(access, principal, arguments, target.List, scheme);
            if (refused is not null) return refused;
        }
        return method is "tools/call" or "prompts/get" && Misspelled(parameters["arguments"], names) ? Status(400) : null;
    }

    private static bool Misspelled(JsonNode? value, List<string> names) => value switch
    {
        JsonObject o => o.Any(m => (!names.Contains(m.Key) && names.Any(n => Protocol.Fold(n) == Protocol.Fold(m.Key))) || Misspelled(m.Value, names)),
        JsonArray a => a.Any(item => Misspelled(item, names)),
        _ => false,
    };

    private async Task<HttpResponseMessage?> DecideAsync(ZitadelPrincipal principal, JsonObject message, List<JsonNode> mappings, CancellationToken cancellationToken)
    {
        if (_decider is null || !ZitadelCoaz.NeedsDecision(Json.Text(message["method"]))) return null;
        var id = message["id"];
        HttpResponseMessage Error(int code) => Refused(ZitadelCoaz.Error(id, code), code == -32602 ? ZitadelErrorCode.ConfigInvalid : ZitadelErrorCode.PermissionMissing);
        try
        {
            var questions = QuestionsOf(principal, message, mappings);
            if (questions is null) return Error(-32001);
            if (questions.Any(q => q.Resource.Id.Length == 0)) return Error(-32602);
            var answers = await _decider.EvaluateAsync(questions, cancellationToken).ConfigureAwait(false);
            if (answers.Count != questions.Count) return Error(-32603);
            return answers.All(a => a.Allowed) ? null : Error(-32001);
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            Warn(error);
            return Error(error is ZitadelAuthException { Code: ZitadelErrorCode.ConfigInvalid } ? -32602 : -32603);
        }
    }

    private bool IsCaller(ZitadelPolicy access, ZitadelPrincipal principal) =>
        _callers.Contains(principal.Kind) && (access.Callers ?? _callers).Contains(principal.Kind);

    private static bool HasRole(ZitadelPolicy access, ZitadelPrincipal principal) =>
        access.Roles is not { Count: > 0 } roles || roles.All(r => principal.Holds(ZitadelRole.From(r)));

    private HttpResponseMessage? Apply(ZitadelPolicy access, ZitadelPrincipal? principal, JsonObject arguments, string list, string scheme)
    {
        if (access.Public) return principal is null ? null : CheckCaller(principal, scheme);
        var bound = access.Proof == ZitadelProof.DPoP;
        var scopes = (_options.Scopes ?? []).Select(s => s.Value).Concat(access.Scopes ?? []).Distinct().ToList();
        if (principal is null)
            return Refuse(401, ZitadelErrorCode.LoginRequired, scopes.Count == 0 ? null : new() { Scope = scopes }, scheme, bound);
        if (bound && scheme != "DPoP")
            return Refuse(401, ZitadelErrorCode.ProofInvalid, new() { Error = "invalid_token", Scope = scopes.Count > 0 ? scopes : null }, scheme, true);
        if (!IsCaller(access, principal) || !HasRole(access, principal)) return Refuse(403, ZitadelErrorCode.PermissionMissing);
        var team = access.Team;
        if (team?.Argument is not null && list == "resources") return Refuse(500, ZitadelErrorCode.ConfigInvalid);
        if ((team?.Required == true && principal.Team is null)
            || (team?.Argument is { } argument && (principal.Team is not { } own || Json.Text(arguments[argument]) != own.Value)))
            return Refuse(403, ZitadelErrorCode.PermissionMissing);
        if (!scopes.All(s => principal.HasScope(ZitadelScope.From(s))))
            return Refuse(403, ZitadelErrorCode.PermissionMissing, new() { Error = "insufficient_scope", Scope = scopes }, scheme, bound);
        return CheckLogin(access, principal, scopes, scheme);
    }

    private HttpResponseMessage? CheckLogin(ZitadelPolicy access, ZitadelPrincipal principal, IReadOnlyList<string> scopes, string scheme = "")
    {
        if (access.Login is not { } login || (!login.Mfa && login.MaxAgeSeconds is null && login.Acr is not { Count: > 0 })) return null;
        if (principal.Kind == ZitadelPrincipalKind.Service) return Refuse(403, ZitadelErrorCode.PermissionMissing);
        var mfa = _options.MfaAcrValues ?? _auth.Options.MfaAcrValues ?? ["mfa"];
        var assurance = new ZitadelAssurance(login.Mfa, login.MaxAgeSeconds, login.Acr);
        if (assurance.Met(principal.Acr, principal.Amr, principal.AuthTime, _auth.Services.Clock.Now(), _auth.Config.Leeway ?? TimeSpan.FromSeconds(60), mfa))
            return null;
        var acr = login.Acr is { Count: > 0 } wanted ? wanted : login.Mfa ? mfa : [];
        return Refuse(401, ZitadelErrorCode.AssuranceRequired, new()
        {
            Error = "insufficient_user_authentication",
            Scope = scopes.Count > 0 ? scopes : null,
            AcrValues = acr.Count > 0 ? acr : null,
            MaxAgeSeconds = login.MaxAgeSeconds,
        }, scheme, access.Proof == ZitadelProof.DPoP);
    }

    private Task<Rules> LoadRulesAsync(string? token, RpcContext? context, CancellationToken cancellationToken)
    {
        if (_options.RulesPerRequest)
        {
            return context is null ? ListAsync(token, null, cancellationToken) : Fallback(ListAsync(token, null, cancellationToken), () => ListAsync(token, context, cancellationToken));
        }
        var rules = _rules;
        // A failed reading is not kept.
        if (rules is null || rules.IsFaulted || rules.IsCanceled) _rules = rules = ListAsync(null, null, CancellationToken.None);
        return context is null ? rules : Fallback(rules, () => InSessionAsync(context));

        static async Task<Rules> Fallback(Task<Rules> first, Func<Task<Rules>> second)
        {
            try { return await first.ConfigureAwait(false); }
            catch (ZitadelAuthException) { return await second().ConfigureAwait(false); }
        }
    }

    private Task<Rules> InSessionAsync(RpcContext context)
    {
        if (_sessions.TryGetValue(context.Session, out var known) && !known.IsFaulted && !known.IsCanceled) return known;
        if (_sessions.Count >= MaxSessionRules && _sessions.Keys.FirstOrDefault() is { } drop) _sessions.TryRemove(drop, out _);
        return _sessions[context.Session] = ListAsync(null, context, CancellationToken.None);
    }

    private static List<string> Properties(JsonNode? schema)
    {
        var found = new List<string>();
        if (schema is JsonObject o)
        {
            found.AddRange(Json.Object(o["properties"]).Select(p => p.Key));
            foreach (var (_, value) in o) found.AddRange(Properties(value));
        }
        else if (schema is JsonArray a)
        {
            foreach (var value in a) found.AddRange(Properties(value));
        }
        return found;
    }

    private async Task<Rules> ListAsync(string? token, RpcContext? context, CancellationToken cancellationToken)
    {
        async Task<List<Entry>> All(string method, string field, string key)
        {
            var entries = new List<Entry>();
            JsonNode? cursor = null;
            for (var page = 0; page < ListFilter.MaxPages; page++)
            {
                var parameters = cursor is null ? new JsonObject() : new JsonObject { ["cursor"] = cursor.DeepClone() };
                var result = await RpcAsync(method, parameters, token, context, cancellationToken).ConfigureAwait(false);
                foreach (var item in result[field] as JsonArray ?? [])
                {
                    var value = Json.Object(item);
                    var name = Json.Text(value[key]) ?? "";
                    var match = key == "uriTemplate" ? Addresses.Template(name) : other => other == name;
                    var names = value["arguments"] is JsonArray declared
                        ? declared.Select(d => Json.Text(Json.Object(d)["name"]) ?? "").ToList()
                        : Properties(value["inputSchema"]);
                    entries.Add(new(match, value["_meta"]?.DeepClone() as JsonObject, key == "uri" ? name : null, names));
                }
                cursor = result["nextCursor"];
                if (cursor is null) return entries;
            }
            throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
        }
        var tools = All("tools/list", "tools", "name");
        var prompts = All("prompts/list", "prompts", "name");
        var resources = All("resources/list", "resources", "uri");
        var templates = All("resources/templates/list", "resourceTemplates", "uriTemplate");
        await Task.WhenAll(tools, prompts, resources, templates).ConfigureAwait(false);
        return new(await tools, await prompts, [.. await resources, .. await templates]);
    }

    private async Task<JsonObject> RpcAsync(string method, JsonObject parameters, string? token, RpcContext? context, CancellationToken cancellationToken)
    {
        var session = new Dictionary<string, string>();
        if (context is not null)
        {
            session["mcp-session-id"] = context.Session;
            if (context.Version is not null) session["mcp-protocol-version"] = context.Version;
        }
        var answered = await PostAsync(method, parameters, session, token, cancellationToken).ConfigureAwait(false);
        if (answered is null)
        {
            var modern = parameters.DeepClone().AsObject();
            modern["_meta"] = new JsonObject
            {
                ["io.modelcontextprotocol/protocolVersion"] = ModernProtocol,
                ["io.modelcontextprotocol/clientInfo"] = new JsonObject { ["name"] = "zitadel-endpoint", ["version"] = "1" },
                ["io.modelcontextprotocol/clientCapabilities"] = new JsonObject(),
            };
            answered = await PostAsync(method, modern,
                new() { ["mcp-protocol-version"] = ModernProtocol, ["mcp-method"] = method }, token, cancellationToken).ConfigureAwait(false);
        }
        return answered ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
    }

    private async Task<JsonObject?> PostAsync(string method, JsonObject parameters, Dictionary<string, string> headers, string? token, CancellationToken cancellationToken)
    {
        using var request = new HttpRequestMessage(HttpMethod.Post, _options.ResourceUrl.Value);
        var envelope = new JsonObject { ["jsonrpc"] = "2.0", ["id"] = Guid.NewGuid().ToString(), ["method"] = method, ["params"] = parameters.DeepClone() };
        request.Content = new StringContent(envelope.ToJsonString(), null, "application/json");
        request.Headers.TryAddWithoutValidation("accept", "application/json, text/event-stream");
        request.Headers.TryAddWithoutValidation("host", _resource.Authority);
        foreach (var (name, value) in headers) request.Headers.TryAddWithoutValidation(name, value);
        if (token is not null) request.Headers.TryAddWithoutValidation("authorization", $"Bearer {token}");
        using var response = await _handler(request, cancellationToken).ConfigureAwait(false);
        var text = await response.Content.ReadAsStringAsync(cancellationToken).ConfigureAwait(false);
        var data = response.Content.Headers.ContentType?.MediaType == "text/event-stream"
            ? text.Split('\n').Where(l => l.StartsWith("data:", StringComparison.Ordinal)).Select(l => l[5..]).ToArray()
            : [text];
        foreach (var one in data)
        {
            JsonNode? node;
            try { node = JsonNode.Parse(one.Trim() is { Length: > 0 } trimmed ? trimmed : "null"); }
            catch (JsonException) { return null; }
            var answer = Json.Object(node);
            if (answer["result"] is { } result) return Json.Object(result.DeepClone());
            if (Json.Object(answer["error"])["code"] is JsonValue code && code.TryGetValue(out int number) && number == -32601) return [];
        }
        return null;
    }

    IZitadelCoazEvaluator? IListSource.Coaz => _decider;
    bool IListSource.VisibleToEveryone => _options.VisibleToEveryone;

    void IListSource.Changed()
    {
        _rules = null;
        _sessions.Clear();
    }

    Task<Rules> IListSource.LoadAsync(Asked asked, CancellationToken cancellationToken) =>
        LoadRulesAsync(asked.Principal is null ? null : asked.Token, asked.Context, cancellationToken);

    Task<JsonObject> IListSource.CallAsync(string method, JsonObject parameters, Asked asked, CancellationToken cancellationToken) =>
        RpcAsync(method, parameters, asked.Token, asked.Context, cancellationToken);

    bool IListSource.MayCall(JsonObject? meta, ZitadelPrincipal? principal, string list)
    {
        var mapping = meta?[ZitadelPolicy.CoazKey];
        if (mapping is not null && _decider is null) Warn(ZitadelAuthException.Config("decider"));
        if (mapping is null && meta?.ContainsKey(ZitadelPolicy.CoazKey) == true) return false;
        if (mapping is not null && (_decider is null || principal is null)) return false;
        ZitadelPolicy access;
        try { access = meta?.ContainsKey(ZitadelPolicy.AccessKey) == true ? ZitadelPolicy.Parse(meta[ZitadelPolicy.AccessKey]) : new(); }
        catch (ZitadelAuthException) { return false; }
        if (access.Public) return true;
        if (principal is null || (access.Team?.Argument is not null && list == "resources")) return false;
        var needsTeam = access.Team?.Required == true || access.Team?.Argument is not null;
        return IsCaller(access, principal) && HasRole(access, principal) && !(needsTeam && principal.Team is null)
            && !(principal.Kind == ZitadelPrincipalKind.Service && CheckLogin(access, principal, []) is not null);
    }

    public IReadOnlyList<ZitadelEvaluation>? QuestionsOf(ZitadelPrincipal principal, JsonObject message, IReadOnlyList<JsonNode> mappings) =>
        ZitadelCoaz.Questions(principal, message, mappings,
            [_options.ResourceUrl.Value, .. (_options.Audiences ?? []).Select(a => a.Value)], _options.ExpressionEvaluator);

    private static IReadOnlyList<JsonObject> AsServed(JsonObject message)
    {
        var method = Json.Text(message["method"]);
        var uri = Json.Text(Json.Object(message["params"])["uri"]);
        var normal = uri is null ? null : Addresses.Normal(uri);
        if (normal is null || normal == uri) return [message];
        var served = message.DeepClone().AsObject();
        served["params"]!["uri"] = normal;
        return method switch
        {
            "resources/read" => [served],
            "resources/subscribe" or "resources/unsubscribe" => [message, served],
            _ => [message],
        };
    }

    private static IReadOnlyList<JsonObject>? Subscribed(JsonObject message)
    {
        if (Json.Text(message["method"]) != "subscriptions/listen") return [message];
        var parameters = Json.Object(message["params"]);
        if (parameters.ContainsKey("notifications") && parameters["notifications"] is not JsonObject) return null;
        var found = Json.Object(parameters["notifications"])["resourceSubscriptions"];
        if (found is null) return [message];
        if (found is not JsonArray uris || uris.Count > MaxSubscriptions || uris.Any(u => Json.Text(u) is null)) return null;
        return [message, .. uris.Select(u => new JsonObject
        {
            ["id"] = message["id"]?.DeepClone(),
            ["method"] = "resources/subscribe",
            ["params"] = new JsonObject { ["uri"] = u!.DeepClone() },
        })];
    }
}

/// <summary>A stream that ends when told to, so that the client sees a normal end.</summary>
internal sealed class EndingStream(Stream inner, CancellationToken end) : Stream
{
    public override bool CanRead => true;
    public override bool CanSeek => false;
    public override bool CanWrite => false;
    public override long Length => throw new NotSupportedException();
    public override long Position { get => throw new NotSupportedException(); set => throw new NotSupportedException(); }
    public override void Flush() { }
    public override long Seek(long offset, SeekOrigin origin) => throw new NotSupportedException();
    public override void SetLength(long value) => throw new NotSupportedException();
    public override void Write(byte[] buffer, int offset, int count) => throw new NotSupportedException();
    public override int Read(byte[] buffer, int offset, int count) => ReadAsync(buffer.AsMemory(offset, count)).AsTask().GetAwaiter().GetResult();

    public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken cancellationToken = default)
    {
        if (end.IsCancellationRequested) return 0;
        using var linked = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken, end);
        try { return await inner.ReadAsync(buffer, linked.Token).ConfigureAwait(false); }
        catch (OperationCanceledException) when (end.IsCancellationRequested) { return 0; }
    }

    protected override void Dispose(bool disposing)
    {
        if (disposing) inner.Dispose();
        base.Dispose(disposing);
    }
}

/// <summary>Reading resource addresses the way a server would.</summary>
internal static partial class Addresses
{
    [GeneratedRegex(@"[\p{Cc}\\#]")]
    private static partial Regex Forbidden();
    [GeneratedRegex(@"^([^:/?#]+://)[^/?#]*@")]
    private static partial Regex UserInfo();
    [GeneratedRegex(@"\.*(?::(?=\z))?\z")]
    private static partial Regex TrailingDots();
    [GeneratedRegex(@"\.+(?=:\d+\z)")]
    private static partial Regex DotsBeforePort();
    [GeneratedRegex(@"\{([+#?&./;]?)[^}]*\}")]
    private static partial Regex Expression();

    [GeneratedRegex(@"^[a-z][a-z0-9+.-]*\z")]
    private static partial Regex SchemeName();

    public static bool ReadAsWritten(string address)
    {
        var colon = address.IndexOf(':');
        if (colon <= 0 || Forbidden().IsMatch(address)) return false;
        var scheme = address[..colon];
        if (!SchemeName().IsMatch(scheme)) return false;
        // Uri refuses percent-encoded hosts, which other schemes may have.
        if (scheme is "http" or "https" or "ws" or "wss" or "ftp" && !Uri.TryCreate(address, UriKind.Absolute, out _)) return false;
        var rest = address[(scheme.Length + 1)..];
        if (rest.StartsWith("//", StringComparison.Ordinal))
        {
            var end = rest.IndexOfAny(['/', '?'], 2);
            var host = end < 0 ? rest[2..] : rest[2..end];
            if (scheme is "http" or "https" or "ws" or "wss" or "file" && host != host.ToLowerInvariant()) return false;
            rest = rest[(2 + host.Length)..];
        }
        for (var at = address.IndexOf('%'); at >= 0; at = address.IndexOf('%', at + 1))
        {
            var code = at + 2 < address.Length && Uri.IsHexDigit(address[at + 1]) && Uri.IsHexDigit(address[at + 2])
                ? Convert.ToInt32(address.Substring(at + 1, 2), 16) : 0;
            if (code < 0x20 || code == 0x7f || (code < 128 && ("/\\%-._~".Contains((char)code) || char.IsAsciiLetterOrDigit((char)code)))) return false;
        }
        var segments = rest.Split('?')[0].Split('/');
        return segments.Select((s, i) => s is not ("." or "..") && (s.Length > 0 || i == 0 || i == segments.Length - 1)).All(ok => ok);
    }

    /// <summary>
    /// The address in normal form, or null if it is none. Uri rewrites the host of an own scheme (todo://0 becomes
    /// todo://0.0.0.0/), which a server does not, so only characters that need it are encoded there.
    /// </summary>
    public static string? Normal(string address)
    {
        if (!Uri.TryCreate(address, UriKind.Absolute, out var url)) return null;
        if (url.Scheme is "http" or "https" or "ws" or "wss" or "ftp" or "file") return url.AbsoluteUri;
        var normal = new StringBuilder(address.Length);
        Span<byte> bytes = stackalloc byte[4];
        foreach (var rune in address.EnumerateRunes())
        {
            if (rune.Value is > 0x20 and < 0x7f && !"\"<>`{}".Contains((char)rune.Value)) normal.Append((char)rune.Value);
            else
            {
                foreach (var one in bytes[..rune.EncodeToUtf8(bytes)]) normal.Append(System.Globalization.CultureInfo.InvariantCulture, $"%{one:X2}");
            }
        }
        return normal.ToString();
    }

    public static string Bare(string address)
    {
        var href = UserInfo().Replace(Uri.TryCreate(address, UriKind.Absolute, out var url) ? url.AbsoluteUri : address, "$1");
        var path = Uri.UnescapeDataString(href.Split('?')[0]);
        var colon = path.IndexOf(':') + 1;
        var segments = path[colon..].Split('/').Where(s => s is not ("" or "." or "..")).ToList();
        if (path[colon..].StartsWith("//", StringComparison.Ordinal) && segments.Count > 0)
            segments[0] = DotsBeforePort().Replace(TrailingDots().Replace(segments[0], "", 1), "");
        return path[..colon] + string.Join('/', segments);
    }

    /// <summary>
    /// Matches a resource URI template (RFC 6570). An address counts when the MCP SDK routes it to the
    /// template, or when the template can expand to it.
    /// </summary>
    public static Func<string, bool> Template(string template)
    {
        var pattern = new StringBuilder("^");
        var at = 0;
        foreach (Match found in Expression().Matches(template))
        {
            pattern.Append(Regex.Escape(template[at..found.Index]));
            pattern.Append(found.Groups[1].Value switch
            {
                "+" or "#" => ".+",
                "?" or "&" => "(?:[?&][^#]*)?",
                "/" => "(?:/[^/?#]+)+",
                "." => @"(?:\.[^/?#]+)+",
                ";" => "(?:;[^/?#]+)*",
                _ => "[^/?#]+",
            });
            at = found.Index + found.Length;
        }
        pattern.Append(Regex.Escape(template[at..])).Append(@"\z");
        var compiled = new Regex(pattern.ToString(), RegexOptions.None, TimeSpan.FromMilliseconds(100));
        var routed = Routed(template);
        return name =>
        {
            try { return name == template || compiled.IsMatch(name) || routed(name); }
            catch (RegexMatchTimeoutException) { return false; }
        };
    }

    private static Func<string, bool> Routed(string template)
    {
        try
        {
            var resource = McpServerResource.Create(() => "", new() { UriTemplate = template, Name = "template" });
            return resource.IsMatch;
        }
        catch (Exception error) when (error is ArgumentException or FormatException or InvalidOperationException)
        {
            // The server cannot serve a template that its SDK does not accept.
            return _ => false;
        }
    }
}
