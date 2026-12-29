namespace Zitadel.Auth;

/// <summary>The entry point: built once per application from the configuration.</summary>
public sealed class ZitadelAuth
{
    private readonly ZitadelDiscovery _discovery;
    private readonly ZitadelPermissions _permissions;
    private readonly ZitadelGuards _guards;
    private ZitadelKeySet? _keySet;
    private readonly Held _keys = new();
    private readonly System.Collections.Concurrent.ConcurrentDictionary<string, IZitadelTokenVerifier> _named = new(StringComparer.Ordinal);
    private ZitadelLogin? _login;
    private ZitadelSessions? _sessions;
    private ZitadelLogout? _logout;
    private IZitadelUserSessionSource? _source;

    public ZitadelAuth(ZitadelAuthConfig config, ZitadelAuthOptions? options = null)
    {
        Config = config.Check();
        Options = options ?? new();
        CheckMetadata(Options.ServerMetadata);
        ZitadelRouteHandler.CheckReceivers(Options.LogoutReceivers ?? new Dictionary<string, IZitadelLogoutReceiver>());
        (Services, Dialect, Credential) = AuthParts.Of(Config, Options);
        _discovery = new(Services);

        if (Options.ProofSender is not null && Options.Dpop is not null) throw ZitadelAuthException.Config("proofSender");
        var proof = Options.Dpop is { } signer ? new ZitadelDPoPSender(signer, Services.Clock) : Options.ProofSender;
        var client = new ZitadelTokenClient(MetadataAsync, Credential, Services,
            string.IsNullOrEmpty(Config.ClientId) ? null : ZitadelClientId.From(Config.ClientId));
        TokenClient = proof is ZitadelDPoPSender dpop ? client.WithDpop(dpop) : client;
        var sealer = Config.Secrets is { } secrets ? new ZitadelSealer(secrets) : null;
        var renewer = sealer is null ? null : new ZitadelTokenRenewer(TokenClient, sealer, Services);
        Tokens = new(TokenClient, Services, Config.ClientId ?? "", sealer, renewer, Dialect is ZitadelV4Dialect, Config.Issuer, proof,
            resource => Config.RedirectUrl is null || Config.IsHosted ? null
                : new Uri(Query.Append(new Uri(new Uri(Config.RedirectUrl), "login").AbsoluteUri, [new("resource", resource.Value)])),
            projects => Dialect.Scopes(null, null, projects));
        TokenVerifier = Options.TokenVerifier ?? new ZitadelTokenFormVerifier(
            new ZitadelLocalVerifier(KeysAsync, Dialect, Services.Clock, Config.Leeway, Options.Algorithms),
            new ZitadelRemoteVerifier(TokenClient, Dialect));
        IReadOnlyList<IZitadelDecider> deciders = [new ZitadelRoleDecider(), new ZitadelScopeDecider()];
        _permissions = new(Options.Decider is { } decider ? [decider, .. deciders] : deciders);

        var hosted = HostedSource();
        if (hosted is not null) BuildHosted(hosted);
        else if (sealer is not null) BuildWeb(sealer, renewer!);

        var guardParts = new ZitadelGuardParts(_sessions, Dialect, _login, TokenVerifier, _permissions, Services.Clock,
            Config.Leeway!.Value, Options.MfaAcrValues ?? Config.MfaAcrValues ?? ["mfa"]);
        _guards = new(hosted is null ? guardParts : guardParts with { LoginPath = Config.LoginPath, SignIn = Config.SignIn });
    }

    public ZitadelAuthConfig Config { get; }
    public ZitadelAuthOptions Options { get; }
    public ZitadelServices Services { get; }
    public ZitadelTokenClient TokenClient { get; }
    public ZitadelTokens Tokens { get; }
    public IZitadelDialect Dialect { get; }
    public IZitadelTokenVerifier TokenVerifier { get; }
    public IZitadelCredential Credential { get; }
    public string Issuer => Config.Issuer;
    public IZitadelCache Cache => Services.Cache;
    public IZitadelClock Clock => Services.Clock;
    public ZitadelSessions Sessions => _sessions ?? throw NoWeb();
    public ZitadelLogout Logout => _logout ?? throw NoWeb();
    public ZitadelLogin Login => _login ??= new(LoginParts());
    public ZitadelGuards Guards => _guards;
    public IZitadelGuard DefaultGuard => Options.DefaultGuard ?? Guards.Login();

    private static ZitadelAuthException NoWeb() => ZitadelAuthException.Config("redirectUrl");

    public ZitadelMe? Me(ZitadelUserSession? session) => _sessions?.Hosted?.Me(session);

    public IZitadelTokenSource ServiceTokenSource() => Tokens.Service();

    public Task<ZitadelServerMetadata> MetadataAsync(CancellationToken cancellationToken = default) =>
        Options.ServerMetadata is { } given ? Task.FromResult(given) : _discovery.DiscoverAsync(Config.Issuer, cancellationToken);

    private async Task<ZitadelKeySet> KeysAsync(CancellationToken cancellationToken)
    {
        if (Options.SigningKeys is { } given) return _keySet ??= ZitadelKeySet.Fixed(given);
        return await FollowAsync(_keys, MetadataAsync, cancellationToken).ConfigureAwait(false);
    }

    private sealed class Held
    {
        public ZitadelKeySet? Set;
    }

    // The keys that there are stay in use while the metadata cannot be read, and until a new
    // address has returned a usable set.
    private async Task<ZitadelKeySet> FollowAsync(Held held,
        Func<CancellationToken, Task<ZitadelServerMetadata>> source, CancellationToken cancellationToken)
    {
        var current = held.Set;
        ZitadelServerMetadata metadata;
        try
        {
            metadata = await source(cancellationToken).ConfigureAwait(false);
        }
        // Without metadata the keys that there are stay in use.
        catch (Exception cause) when (current is not null && !cancellationToken.IsCancellationRequested
            && (cause is not ZitadelAuthException refused || refused.Code == ZitadelErrorCode.ServerUnavailable))
        {
            return current;
        }
        var url = metadata.KeysUrl ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        if (current?.Url == url) return current;
        var made = new ZitadelKeySet(url, Services);
        if (current is not null) made.TakeOver(current);
        Interlocked.CompareExchange(ref held.Set, made, current);
        return held.Set!;
    }

    // Another issuer has its own keys, and never gets the credential of this application.
    private IZitadelTokenVerifier VerifierFor(ZitadelIssuer? issuer)
    {
        if (issuer is not { } other || other.Value == Config.Issuer || Options.TokenVerifier is not null)
            return TokenVerifier;
        return _named.GetOrAdd(other.Value, name =>
        {
            var held = new Held();
            return new ZitadelLocalVerifier(cancellationToken =>
                FollowAsync(held, token => _discovery.DiscoverAsync(name, token), cancellationToken),
                Dialect, Services.Clock, Config.Leeway, Options.Algorithms);
        });
    }

    /// <summary>Reads the metadata and keys now, to fail at start and not at the first request.</summary>
    public async Task ReadyAsync(CancellationToken cancellationToken = default)
    {
        if (Config.IsHosted) return;
        await MetadataAsync(cancellationToken).ConfigureAwait(false);
        var keys = await KeysAsync(cancellationToken).ConfigureAwait(false);
        await keys.KeysAsync(null).ConfigureAwait(false);
    }

    public ZitadelRouteHandler Routes()
    {
        var sessions = Sessions;
        var receivers = Options.LogoutReceivers
            ?? (_source is ZitadelStoredSession { Index: not null }
                ? new Dictionary<string, IZitadelLogoutReceiver> { ["backchannel-logout"] = Logout.BackChannel() }
                : null);
        if (sessions.Hosted is not { } hosted)
            return new(Logout, Config.RedirectUrl, _login, receivers);
        var proxy = new ZitadelHostedProxy(hosted, Services, Config.Issuer, Config.RedirectUrl, Config.LoginPath, Options.ClientAddress, Config.ProxyTimeout);
        return new(Logout, Config.RedirectUrl, null, receivers, proxy, request => hosted.Origin(request).Authority);
    }

    public ZitadelSessionMiddleware Middleware() => new(Sessions, Dialect);

    public ZitadelProtectedResource Resource(ZitadelResourceUrl address, ZitadelIssuer? issuer = null, IZitadelTokenVerifier? verifier = null,
        IReadOnlyList<ZitadelAudience>? audiences = null, string? tokenType = null, IReadOnlyList<ZitadelScope>? scopes = null,
        IReadOnlyList<ZitadelRole>? roles = null, IReadOnlyList<ZitadelPrincipalKind>? callers = null,
        IReadOnlyList<IZitadelProofChecker>? proofs = null, bool problemDetails = false) =>
        new(address, issuer ?? ZitadelIssuer.From(Config.Issuer), verifier ?? VerifierFor(issuer), audiences, tokenType, scopes, roles, callers, proofs, problemDetails)
        {
            Owner = _permissions,
        };

    /// <summary>Whether the caller has a role or a scope, or may do an action. <see cref="DecideAsync"/> gives the whole answer.</summary>
    public async Task<bool> CanAsync(ZitadelPrincipal principal, ZitadelSubject subject, ZitadelObjectRef? @object = null,
        ZitadelTeamId? team = null, CancellationToken cancellationToken = default) =>
        (await DecideAsync(principal, subject, @object, team, cancellationToken).ConfigureAwait(false)).Allowed;

    /// <summary>Asks one question about a role, a scope or an action.</summary>
    public async Task<ZitadelAnswer> DecideAsync(ZitadelPrincipal principal, ZitadelSubject subject, ZitadelObjectRef? @object = null,
        ZitadelTeamId? team = null, CancellationToken cancellationToken = default) =>
        (await _permissions.DecideAsync([new(principal, subject, @object, team)], cancellationToken).ConfigureAwait(false))[0];

    /// <summary>Whether the answer is yes for every object; true for no object. <see cref="DecideAllAsync"/> gives each answer.</summary>
    public async Task<bool> CanAllAsync(ZitadelPrincipal principal, ZitadelSubject subject,
        IReadOnlyList<ZitadelObjectRef> objects, CancellationToken cancellationToken = default) =>
        (await DecideAllAsync(principal, subject, objects, cancellationToken).ConfigureAwait(false)).All(answer => answer.Allowed);

    public Task<IReadOnlyList<ZitadelAnswer>> DecideAllAsync(ZitadelPrincipal principal, ZitadelSubject subject,
        IReadOnlyList<ZitadelObjectRef> objects, CancellationToken cancellationToken = default) =>
        _permissions.DecideAsync([.. objects.Select(o => new ZitadelQuestion(principal, subject, o))], cancellationToken);

    public bool CanAnswer(ZitadelAction action) => _permissions.CanAnswer("action");

    private void CheckMetadata(ZitadelServerMetadata? metadata)
    {
        if (metadata is null) return;
        if (metadata.Issuer != Config.Issuer || !ZitadelServerMetadata.IsSecureUrl(metadata.TokenEndpoint ?? "")
            || (metadata.KeysUrl is null && Options.SigningKeys is null))
            throw ZitadelAuthException.Config("serverMetadata");
    }

    private ZitadelHostedSession? HostedSource()
    {
        var source = Options.SessionSource;
        if (source is null && Config.IsHosted)
            source = new ZitadelHostedSession(ZitadelProjectId.From(Config.ProjectId!), Config.ProjectSecret!, Services, Config.RedirectUrl is null);
        return (source as ZitadelHostedSession)?.ForServer(Config.Issuer,
            Config.RedirectUrl?.StartsWith("http:", StringComparison.Ordinal) == true,
            Config.TrustForwardedHeaders ? true : null, Config.ProxyTimeout);
    }

    private void BuildHosted(ZitadelHostedSession source)
    {
        _source = source;
        _sessions = new(source, clock: Services.Clock, loginUrl: (team, origin) =>
        {
            var address = Config.RedirectUrl ?? origin;
            var page = LoginPages.Url(Config.LoginPath!, new Uri("http://app.invalid/"), (Config.SignIn ?? new()) with { TeamId = team?.Value });
            return address is null ? null : new Uri(new Uri(address), page);
        });
        _logout = new(LogoutPartsOf(_sessions));
    }

    private void BuildWeb(ZitadelSealer sealer, ZitadelTokenRenewer renewer)
    {
        var redirectUrl = Config.RedirectUrl!;
        var secure = redirectUrl.StartsWith("https:", StringComparison.Ordinal);
        _source = Options.SessionSource ?? new ZitadelCookieSession(sealer, Config.Lifetime!, Services.Clock, secure);
        _sessions = new(_source, renewer, Services.Clock, (team, _) =>
        {
            var url = new Uri(new Uri(redirectUrl), "login").AbsoluteUri;
            return new Uri(team is { } t ? Query.Append(url, [new("team", t.Value)]) : url);
        }, Services.Locker, Services.Timeout);
        _login = new(LoginParts() with { Sessions = _sessions, Attempts = new(sealer, Services.Clock, secure) });
        _logout = new(LogoutPartsOf(_sessions) with { Sealer = sealer, Index = (_source as ZitadelStoredSession)?.Index });
    }

    private LogoutParts LogoutPartsOf(ZitadelSessions sessions) => new()
    {
        Config = Config,
        Services = Services,
        Metadata = MetadataAsync,
        Keys = KeysAsync,
        Algorithms = Options.Algorithms,
        Sessions = sessions,
        TokenClient = TokenClient,
        Warn = Options.Warn,
    };

    private ZitadelLoginParts LoginParts() => new()
    {
        Config = Options.MfaAcrValues is { } mfa ? Config with { MfaAcrValues = mfa } : Config,
        Services = Services,
        Dialect = Dialect,
        TokenClient = TokenClient,
        Algorithms = Options.Algorithms,
        Metadata = MetadataAsync,
        Keys = KeysAsync,
        Steps = Options.AuthorizeSteps,
        Hooks = Options.LoginHooks,
    };
}
