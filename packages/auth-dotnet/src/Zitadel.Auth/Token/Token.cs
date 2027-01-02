using System.Collections.Concurrent;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>Gives an access token when a call needs one.</summary>
public interface IZitadelTokenSource
{
    ValueTask<ZitadelAccessToken> TokenAsync(CancellationToken cancellationToken = default);
    /// <summary>The proof that goes with the token, when it is bound to a key.</summary>
    IZitadelProofSender? Proof => null;
}

/// <summary>The revoked tokens and the cache keys of the sources of one <see cref="ZitadelTokens"/>.</summary>
internal sealed class ZitadelRevocations
{
    private readonly HashSet<string> _digests = new(StringComparer.Ordinal);
    private readonly Queue<string> _oldest = new();
    public ConcurrentDictionary<string, byte> Keys { get; } = new(StringComparer.Ordinal);

    /// <summary>Remembers the digest of the token, for the last 10,000 of them.</summary>
    public void Revoke(string token)
    {
        var digest = Crypto.Sha256(token);
        lock (_digests)
        {
            if (!_digests.Add(digest)) return;
            _oldest.Enqueue(digest);
            if (_oldest.Count > 10_000) _digests.Remove(_oldest.Dequeue());
        }
    }

    public bool Has(string token)
    {
        var digest = Crypto.Sha256(token);
        lock (_digests) return _digests.Contains(digest);
    }

    /// <summary>Replaces the cache entry with one that reads as absent, if it holds the token. A failing cache is ignored.</summary>
    public static async Task ForgetAsync(ZitadelServices services, ZitadelSealer sealer, string key, string token)
    {
        try
        {
            var sealedValue = await services.Cache.GetAsync(key, CancellationToken.None).ConfigureAwait(false);
            if (sealedValue is null || sealer.Open("service-token", sealedValue) is not { } plain) return;
            using var document = JsonDocument.Parse(plain);
            if (new ZitadelClaims(document.RootElement).String("Token") == token)
                await services.Cache.PutAsync(key, "", TimeSpan.FromSeconds(1), CancellationToken.None).ConfigureAwait(false);
        }
        catch (Exception error)
        {
            System.Diagnostics.Trace.TraceWarning("revoked token was not removed from the cache: {0}", error.GetType().Name);
        }
    }
}

/// <summary>Tokens of the application itself, cached until shortly before they expire.</summary>
public sealed class ZitadelServiceTokenSource : IZitadelTokenSource
{
    private sealed record Held(ZitadelAccessToken Token, DateTimeOffset Until);

    private readonly ZitadelTokenClient _client;
    private readonly ZitadelServices _services;
    private readonly ZitadelSealer? _sealer;
    private readonly IZitadelGrant _grant;
    private readonly Func<string> _id;
    private readonly SemaphoreSlim _gate = new(1, 1);
    private Held? _held;

    public ZitadelServiceTokenSource(ZitadelTokenClient client, ZitadelServices services, ZitadelSealer? sealer = null,
        IReadOnlyList<ZitadelScope>? scopes = null, IReadOnlyList<ZitadelResourceUrl>? resources = null, IZitadelGrant? grant = null,
        string? id = null, IZitadelProofSender? proof = null)
    {
        Proof = proof;
        _client = client;
        _services = services;
        // A grant of the caller shares the cache only when it has a name.
        _sealer = grant is null || id is not null ? sealer : null;
        _grant = grant ?? new ZitadelServiceGrant(scopes, resources);
        _id = () => string.Join('\0', (id ?? "") + (proof is ZitadelDPoPSender dpop ? $"\0dpop:{dpop.Thumbprint}" : ""),
            string.Join(' ', resources?.Select(r => r.Value) ?? []), string.Join(' ', scopes?.Select(s => s.Value) ?? []));
    }

    public IZitadelProofSender? Proof { get; }

    internal ZitadelRevocations Revocations { get; init; } = new();

    public async ValueTask<ZitadelAccessToken> TokenAsync(CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        if (_held is { } held && held.Until > _services.Clock.Now() && !Revocations.Has(held.Token.Reveal())) return held.Token;
        await _gate.WaitAsync(cancellationToken).ConfigureAwait(false);
        try
        {
            if (_held is { } other && other.Until > _services.Clock.Now() && !Revocations.Has(other.Token.Reveal())) return other.Token;
            var key = $"zitadel:token:{Crypto.Sha256(_id())}";
            var now = _services.Clock.Now();
            if (_sealer is not null) Revocations.Keys.TryAdd(key, 0);
            var sealedValue = _sealer is null ? null : await _services.Cache.GetAsync(key, cancellationToken).ConfigureAwait(false);
            if (sealedValue is not null && _sealer!.Open("service-token", sealedValue) is { } plain)
            {
                using var document = JsonDocument.Parse(plain);
                var cached = new ZitadelClaims(document.RootElement);
                var end = DateTimeOffset.Parse(cached.String("Expires")!, System.Globalization.CultureInfo.InvariantCulture).AddSeconds(-30);
                if (end > now && !Revocations.Has(cached.String("Token")!))
                {
                    _held = new(ZitadelAccessToken.From(cached.String("Token")!), end);
                    return _held.Token;
                }
            }
            var set = await _client.RequestAsync(_grant, cancellationToken).ConfigureAwait(false);
            var until = (set.ExpiresAt ?? now.AddSeconds(60)).AddSeconds(-30);
            _held = new(set.AccessToken, until);
            var life = Math.Floor((until - now).TotalSeconds);
            if (_sealer is not null && set.ExpiresAt is { } expires && life > 0)
            {
                var value = new JsonObject
                {
                    ["Token"] = set.AccessToken.Reveal(),
                    ["Expires"] = expires.UtcDateTime.ToString("yyyy-MM-dd'T'HH:mm:ss.fff'Z'", System.Globalization.CultureInfo.InvariantCulture),
                };
                await _services.Cache.PutAsync(key, _sealer.Seal("service-token", value.ToJsonString()), TimeSpan.FromSeconds(life), cancellationToken).ConfigureAwait(false);
                if (Revocations.Has(set.AccessToken.Reveal()))
                    await ZitadelRevocations.ForgetAsync(_services, _sealer, key, set.AccessToken.Reveal()).ConfigureAwait(false);
            }
            return set.AccessToken;
        }
        finally
        {
            _gate.Release();
        }
    }
}

/// <summary>A token for another API was refused, but the session holds a rotated refresh token: save it.</summary>
public sealed class ZitadelResourceTokenException(ZitadelUserSession session)
    : Exception(ZitadelErrorCode.TokenInvalid)
{
    public ZitadelUserSession Session { get; } = session;
    public string Code => ZitadelErrorCode.TokenInvalid;
}

/// <summary>Tokens of the application and of signed in users.</summary>
public sealed class ZitadelTokens
{
    private sealed class SessionSource(ZitadelUserSession session, IZitadelProofSender? proof) : IZitadelTokenSource
    {
        public ValueTask<ZitadelAccessToken> TokenAsync(CancellationToken cancellationToken = default) => new(session.AccessToken());
        public IZitadelProofSender? Proof => proof;
    }

    private readonly ZitadelTokenClient _client;
    private readonly ZitadelServices _services;
    private readonly ZitadelSealer? _sealer;
    private readonly ZitadelTokenRenewer _renewer;
    private readonly string _clientId;
    private readonly string? _issuer;
    private readonly IZitadelProofSender? _proof;
    private readonly bool _replacesAccessToken;
    private readonly Func<ZitadelResourceUrl, Uri?>? _loginUrl;
    private readonly Func<IReadOnlyList<ZitadelProjectId>, IReadOnlyList<ZitadelScope>>? _projectScopes;
    private const int MaxSources = 100;
    private readonly Dictionary<string, ZitadelServiceTokenSource> _sources = new(StringComparer.Ordinal);
    private readonly Queue<string> _sourceOrder = new();
    private readonly object _sourcesGate = new();
    private readonly ZitadelRevocations _revocations = new();

    public ZitadelTokens(ZitadelTokenClient client, ZitadelServices services, string clientId, ZitadelSealer? sealer = null,
        ZitadelTokenRenewer? renewer = null, bool replacesAccessToken = false, string? issuer = null, IZitadelProofSender? proof = null,
        Func<ZitadelResourceUrl, Uri?>? loginUrl = null, Func<IReadOnlyList<ZitadelProjectId>, IReadOnlyList<ZitadelScope>>? projectScopes = null)
    {
        _client = client;
        _services = services;
        _clientId = clientId;
        _sealer = sealer;
        _renewer = renewer ?? new ZitadelTokenRenewer(client, sealer ?? new ZitadelSealer([ZitadelSecret.From(Base64Url.Encode(RandomNumberGenerator.GetBytes(32)))]), services);
        _replacesAccessToken = replacesAccessToken;
        _issuer = issuer;
        _proof = proof;
        _loginUrl = loginUrl;
        _projectScopes = projectScopes;
    }

    private (IReadOnlyList<ZitadelScope> Scopes, IReadOnlyList<ZitadelResourceUrl> Resources) Wanted(IReadOnlyList<ZitadelScope>? scopes,
        ZitadelResourceUrl? resource, IReadOnlyList<ZitadelProjectId>? projects)
    {
        var own = projects is { Count: > 0 } ? _projectScopes?.Invoke(projects) ?? [] : [];
        return ([.. scopes ?? [], .. own], resource is { } r ? [r] : []);
    }

    private static string Key((IReadOnlyList<ZitadelScope> Scopes, IReadOnlyList<ZitadelResourceUrl> Resources) wanted) =>
        $"{string.Join(' ', wanted.Scopes)}|{string.Join(' ', wanted.Resources)}";

    /// <summary>A token of the application itself (client credentials).</summary>
    public IZitadelTokenSource Service(IReadOnlyList<ZitadelScope>? scopes = null, ZitadelResourceUrl? resource = null,
        IReadOnlyList<ZitadelProjectId>? projects = null, IZitadelCredential? credential = null)
    {
        var wanted = Wanted(scopes, resource, projects);
        if (credential is not null)
            return new ZitadelServiceTokenSource(_client.WithCredential(credential), _services, scopes: wanted.Scopes, resources: wanted.Resources, proof: _proof) { Revocations = _revocations };
        var id = string.Join('\n', _issuer ?? "", _clientId);
        return SourceFor(Key(wanted), () => new(_client, _services, _sealer, wanted.Scopes, wanted.Resources, id: id, proof: _proof) { Revocations = _revocations });
    }

    /// <summary>The source of a key. The cache holds at most <see cref="MaxSources"/> sources, and the oldest one makes room for a new one.</summary>
    private ZitadelServiceTokenSource SourceFor(string key, Func<ZitadelServiceTokenSource> create)
    {
        lock (_sourcesGate)
        {
            if (_sources.TryGetValue(key, out var found)) return found;
            if (_sources.Count >= MaxSources) _sources.Remove(_sourceOrder.Dequeue());
            _sourceOrder.Enqueue(key);
            return _sources[key] = create();
        }
    }

    /// <summary>A token of a service user that signs its own assertion (RFC 7523).</summary>
    public IZitadelTokenSource Assertion(string subject, IZitadelSigner signer, IReadOnlyList<ZitadelScope>? scopes = null,
        ZitadelResourceUrl? resource = null, IReadOnlyList<ZitadelProjectId>? projects = null)
    {
        if (string.IsNullOrEmpty(subject) || signer is null || _issuer is null) throw ZitadelAuthException.Config("assertion");
        var wanted = Wanted(scopes, resource, projects);
        var grant = new ZitadelAssertionGrant(signer, subject, _issuer, wanted.Scopes, _services.Clock);
        var key = signer.PublicKey();
        var id = string.Join('\n', $"assertion:{subject}", key.KeyId?.Value, ZitadelThumbprint.Of(key), _issuer, _clientId);
        return SourceFor($"{id}|{Key(wanted)}", () => new(_client, _services, _sealer, wanted.Scopes, wanted.Resources, grant, id, _proof) { Revocations = _revocations });
    }

    /// <summary>Returns the session with a usable token for the resource. Save it when it changed.</summary>
    public async Task<ZitadelUserSession> AccessTokenForAsync(ZitadelUserSession session, ZitadelResourceUrl resource, CancellationToken cancellationToken = default)
    {
        var held = session.ResourceTokens.GetValueOrDefault(resource);
        if (held is null && !session.RequestedResources.ContainsKey(resource)) throw ZitadelAuthException.Config("resource");
        if (held is not null && (held.ExpiresAt is null || held.ExpiresAt > _services.Clock.Now().AddSeconds(30))) return session;
        var refresh = session.Tokens.RefreshToken ?? throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired);
        ZitadelTokenSet set;
        try
        {
            set = await _renewer.RenewAsync(session.Tokens, resource, cancellationToken).ConfigureAwait(false);
        }
        catch (ZitadelAuthException error) when (!_replacesAccessToken && error.Code == ZitadelErrorCode.ServerRefused && error.ServerError == "invalid_target")
        {
            throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired, cause: error, loginUrl: _loginUrl?.Invoke(resource));
        }
        var tokens = session.Tokens with { RefreshToken = set.RefreshToken ?? refresh };
        if (_replacesAccessToken) tokens = tokens with { AccessToken = set.AccessToken, ExpiresAt = set.ExpiresAt };
        var next = session.WithTokens(tokens);
        var project = session.RequestedResources.GetValueOrDefault(resource);
        var audience = _replacesAccessToken ? project?.Value ?? resource.Value : resource.Value;
        if (!Names(set.AccessToken.Reveal(), audience)) throw new ZitadelResourceTokenException(next);
        var resourceTokens = new Dictionary<ZitadelResourceUrl, ZitadelTokenSet>(session.ResourceTokens)
        {
            [resource] = set with { RefreshToken = null, IdToken = null, Scopes = set.Scopes.Count > 0 ? set.Scopes : held?.Scopes ?? [] },
        };
        return next with { ResourceTokens = resourceTokens };
    }

    /// <summary>A JWT must name the audience; an opaque token is not checked.</summary>
    private static bool Names(string token, string audience)
    {
        var parts = token.Split('.');
        if (parts.Length < 3) return true;
        try { return ZitadelJwt.Peek(token).Strings("aud").Contains(audience); }
        catch (ZitadelAuthException) { return true; }
    }

    public IZitadelTokenSource Session(ZitadelUserSession session) => new SessionSource(session, _proof);

    /// <summary>Cancels a token (RFC 7009). No source gives it again, and it is removed from the cache.</summary>
    public async Task RevokeAsync(ZitadelSecret token, CancellationToken cancellationToken = default)
    {
        try
        {
            await _client.RevokeAsync(token, cancellationToken).ConfigureAwait(false);
        }
        finally
        {
            var revoked = token.Reveal();
            _revocations.Revoke(revoked);
            if (_sealer is not null)
                foreach (var key in _revocations.Keys.Keys)
                    await ZitadelRevocations.ForgetAsync(_services, _sealer, key, revoked).ConfigureAwait(false);
        }
    }
}
