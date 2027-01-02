using System.Text.Json;


namespace Zitadel.Auth;

/// <summary>What the guards share.</summary>
internal sealed record ZitadelGuardParts(
    ZitadelSessions? Sessions,
    IZitadelDialect Dialect,
    ZitadelLogin? Login,
    IZitadelTokenVerifier Verifier,
    ZitadelPermissions Permissions,
    IZitadelClock Clock,
    TimeSpan Leeway,
    IReadOnlyList<string> MfaAcrValues,
    string? LoginPath = null,
    ZitadelSignInOptions? SignIn = null);

internal interface IWrappingGuard
{
    IZitadelGuard First { get; }
}

internal static class GuardChain
{
    public static IZitadelGuard Authenticating(IZitadelGuard guard) => guard is IWrappingGuard w ? Authenticating(w.First) : guard;

    /// <summary>The result of the inner guard, without asking again what a combination already asked.</summary>
    public static async Task<ZitadelGuardResult> CurrentAsync(IZitadelGuard first, HttpRequestMessage request, ZitadelGuardContext? context, CancellationToken cancellationToken) =>
        OnCaller(context?.Checked?.Principal, await FindAsync(first, request, context, cancellationToken).ConfigureAwait(false));

    /// <summary>A guard that found another caller than the chain returns refuses the chain.</summary>
    public static ZitadelGuardResult OnCaller(ZitadelPrincipal? principal, ZitadelGuardResult result) =>
        principal is not null && result is ZitadelProceed { Principal: { } found } && !SameCaller(principal, found)
            ? ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing)
            : result;

    /// <summary>Whether every check of one caller gives the same answer for the other.</summary>
    private static bool SameCaller(ZitadelPrincipal one, ZitadelPrincipal other) =>
        ReferenceEquals(one, other)
        || (one.Kind == other.Kind && one.Id == other.Id && one.Team == other.Team && one.ClientId == other.ClientId
            && one.Acr == other.Acr && one.AuthTime == other.AuthTime && one.Actor == other.Actor
            && one.Amr.SequenceEqual(other.Amr) && one.Scopes.SequenceEqual(other.Scopes)
            && SameClaims(one.Claims.Json, other.Claims.Json)
            && (one.Team is not { } team || one.Roles(team).SequenceEqual(other.Roles(team))));

    private static bool SameClaims(JsonElement one, JsonElement other) =>
        one.ValueKind == JsonValueKind.Undefined || other.ValueKind == JsonValueKind.Undefined
            ? one.ValueKind == other.ValueKind
            : JsonElement.DeepEquals(one, other);

    private static Task<ZitadelGuardResult> FindAsync(IZitadelGuard first, HttpRequestMessage request, ZitadelGuardContext? context, CancellationToken cancellationToken)
    {
        if (context?.Checked is { } checkedChain && checkedChain.Passed.TryGetValue(first, out var passed))
            return Task.FromResult<ZitadelGuardResult>(passed);
        if (context?.Checked is { Owner: not null } done && done.Owner == OwnerOf(first))
        {
            if (first is ZitadelLoginGuard && done.Principal is { Kind: ZitadelPrincipalKind.User }) return Task.FromResult<ZitadelGuardResult>(new ZitadelProceed(done.Principal, done.Session));
            if (first is ZitadelRejectGuard reject && reject.Repeats(done.Session)) return reject.AgainAsync(request, done.Principal, done.Session, cancellationToken);
        }
        return first.DecideAsync(request, context, cancellationToken);
    }

    public static object? OwnerOf(IZitadelGuard guard) => Authenticating(guard) is IOwnedGuard owned ? owned.Owner : null;

    /// <summary>A GET or HEAD page load of a browser: it has no Authorization header and accepts text/html.</summary>
    public static bool IsBrowserPage(HttpRequestMessage request) =>
        request.Method.Method is "GET" or "HEAD" && Messages.Header(request, "authorization") is null && AcceptsHtml(request);

    private static bool AcceptsHtml(HttpRequestMessage request) =>
        request.Headers.NonValidated.TryGetValues("accept", out var values)
        && values.SelectMany(value => value.Split(',')).Any(part => part.Split(';')[0].Trim().Equals("text/html", StringComparison.OrdinalIgnoreCase));

    /// <summary>The refusal of a request that has no caller and is not a browser page load: 401 with a challenge, never a redirect.</summary>
    public static ZitadelRefuse Unauthenticated() => ZitadelRefuse.Of(401, ZitadelErrorCode.LoginRequired, Binding.Challenges(new(), "", []));

    public static bool SamePath(string one, string other) => one.TrimEnd('/') == other.TrimEnd('/');
    public static ZitadelRefuse Loop(string field) => ZitadelRefuse.Of(500, ZitadelErrorCode.ConfigInvalid, cause: ZitadelAuthException.Config(field));
}

/// <summary>Lets signed in users pass and sends everyone else to the login.</summary>
public sealed class ZitadelLoginGuard : IZitadelGuard, IOwnedGuard
{
    private readonly ZitadelGuardParts _parts;
    internal ZitadelLoginGuard(ZitadelGuardParts parts, ZitadelSignInOptions? signIn = null)
    {
        // Only the login page of the hosted mode reads the sign-in options.
        if (signIn is not null && parts.LoginPath is null) throw ZitadelAuthException.Config("signIn");
        _parts = signIn is null ? parts : parts with { SignIn = signIn };
    }
    public string Name => "login";
    object? IOwnedGuard.Owner => _parts.Permissions;

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        try
        {
            var sessions = _parts.Sessions;
            var session = sessions is null ? null : (await Guarding.OpenAsync(sessions, request, cancellationToken).ConfigureAwait(false)).Session;
            if (session is null) return await LoginAsync(request, cancellationToken).ConfigureAwait(false);
            session.AccessToken();
            return Guarding.CrossSite(request, sessions!)
                ?? Guarding.Claimed(request, new ZitadelProceed(session.Principal(_parts.Dialect), session));
        }
        catch (ZitadelAuthException error) when (error.Code is ZitadelErrorCode.LoginRequired or ZitadelErrorCode.RenewalRefused)
        {
            return await LoginAsync(request, cancellationToken).ConfigureAwait(false);
        }
        catch (ZitadelAuthException error)
        {
            return ZitadelRefuse.Refusal(error);
        }
    }

    private async Task<ZitadelGuardResult> LoginAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var url = request.RequestUri!;
        if (!GuardChain.IsBrowserPage(request)) return GuardChain.Unauthenticated();
        if (_parts.LoginPath is { } loginPath)
        {
            var signIn = _parts.SignIn ?? new();
            try { signIn.Check(); }
            catch (ZitadelAuthException error) { return ZitadelRefuse.Of(500, ZitadelErrorCode.ConfigInvalid, cause: error); }
            var location = LoginPages.Url(loginPath, url, signIn);
            return GuardChain.SamePath(new Uri(url, location).AbsolutePath, url.AbsolutePath)
                ? GuardChain.Loop("loginPath")
                : new ZitadelRedirectResult(new Uri(location, UriKind.Relative), []);
        }
        if (_parts.Login is null) return ZitadelRefuse.Of(401, ZitadelErrorCode.LoginRequired);
        try
        {
            var redirect = await _parts.Login.StartAsync(new ZitadelLoginStartOptions { ReturnTo = url.PathAndQuery }, request, cancellationToken).ConfigureAwait(false);
            return new ZitadelRedirectResult(redirect.Location, redirect.Cookies);
        }
        catch (ZitadelAuthException error)
        {
            return ZitadelRefuse.Refusal(error);
        }
    }
}

/// <summary>Sends signed in users away from a page for signed out users.</summary>
public sealed class ZitadelSignedOutGuard : IZitadelGuard, IOwnedGuard
{
    private readonly ZitadelGuardParts _parts;
    private readonly string _redirectTo;

    internal ZitadelSignedOutGuard(ZitadelGuardParts parts, string redirectTo = "/")
    {
        if (ZitadelAuthConfig.LocalPath(redirectTo) is null) throw ZitadelAuthException.Config("redirectTo");
        if (parts.Sessions is null) throw ZitadelAuthException.Config("sessionSource");
        _parts = parts;
        _redirectTo = redirectTo;
    }

    public string Name => "signedout";
    object? IOwnedGuard.Owner => _parts.Permissions;

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        var sessions = _parts.Sessions!;
        try
        {
            var session = (await Guarding.OpenAsync(sessions, request, cancellationToken).ConfigureAwait(false)).Session;
            if (session is null) return new ZitadelProceed();
            session.AccessToken();
            var url = request.RequestUri!;
            if (LoginPages.Pending(url)) return Guarding.Claimed(request, new ZitadelProceed(session.Principal(_parts.Dialect), session));
            if (GuardChain.SamePath(new Uri(url, _redirectTo).AbsolutePath, url.AbsolutePath)) return GuardChain.Loop("redirectTo");
            return new ZitadelRedirectResult(new Uri(_redirectTo, UriKind.Relative), []);
        }
        catch (ZitadelAuthException error)
        {
            var gone = error.Code is ZitadelErrorCode.LoginRequired or ZitadelErrorCode.RenewalRefused
                || (sessions.Hosted is not null && error.Code == ZitadelErrorCode.ServerUnavailable);
            return gone ? new ZitadelProceed() : ZitadelRefuse.Refusal(error);
        }
    }
}

public sealed record ZitadelRejectOptions
{
    public IReadOnlyList<ZitadelPrincipalKind>? Callers { get; init; }
    public ZitadelExpectation? Expectation { get; init; }
    /// <summary>The public address of the API, for proof checks.</summary>
    public ZitadelResourceUrl? ProofAddress { get; init; }
    public IReadOnlyList<IZitadelProofChecker>? Proofs { get; init; }
    public bool ProblemDetails { get; init; }
    internal bool IsApi => Callers is not null || Expectation is not null || Proofs is not null;
}

/// <summary>Refuses a request without a caller, without a redirect.</summary>
public sealed class ZitadelRejectGuard : IZitadelGuard, IOwnedGuard
{
    private readonly ZitadelGuardParts _parts;
    private readonly ZitadelRejectOptions _options;
    private readonly IReadOnlyList<ZitadelPrincipalKind> _callers;

    internal ZitadelRejectGuard(ZitadelGuardParts parts, ZitadelRejectOptions? options = null)
    {
        _parts = parts;
        _options = options ?? new();
        _callers = _options.Callers ?? [ZitadelPrincipalKind.User];
        if (_callers.Count == 0) throw ZitadelAuthException.Config("callers");
        if (_options.Expectation is not null) _options.Expectation.Check();
        else if (_callers.Contains(ZitadelPrincipalKind.Service)) throw ZitadelAuthException.Config("expectation");
        if ((_options.Proofs is not null || _options.ProofAddress is not null)
            && (_options.ProofAddress is not { Value.Length: > 0 } || _options.Expectation is null
                || _options.Proofs is not { Count: > 0 } || _options.Proofs.Any(p => p is null)))
            throw ZitadelAuthException.Config("proofs");
    }

    public string Name => "reject";
    object? IOwnedGuard.Owner => _parts.Permissions;

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        if (_options.Expectation is { } expectation)
        {
            var sent = Binding.ReadToken(request);
            if (sent.Invalid) return Invalid(sent);
            if (sent.Scheme.Length > 0) return await TokenAsync(request, sent, expectation, cancellationToken).ConfigureAwait(false);
        }
        try
        {
            var sessions = _parts.Sessions;
            var session = sessions is null ? null : (await Guarding.OpenAsync(sessions, request, cancellationToken).ConfigureAwait(false)).Session;
            session?.AccessToken();
            var principal = session?.Principal(_parts.Dialect);
            if (sessions is null || principal is null) return LoginRequired();
            return Guarding.CrossSite(request, sessions, _options.ProblemDetails) ?? Guarding.Claimed(request, Pass(new(principal, session)));
        }
        catch (ZitadelAuthException error) when (error.Code is ZitadelErrorCode.LoginRequired or ZitadelErrorCode.RenewalRefused)
        {
            return LoginRequired();
        }
        catch (ZitadelAuthException error)
        {
            return ZitadelRefuse.Refusal(error, _options.ProblemDetails);
        }
    }

    internal bool Repeats(ZitadelUserSession? session) => _options.Proofs is null && (_parts.Sessions is not null || session is null);

    internal async Task<ZitadelGuardResult> AgainAsync(HttpRequestMessage request, ZitadelPrincipal principal, ZitadelUserSession? session, CancellationToken cancellationToken)
    {
        if (_options.Expectation is { } expectation)
        {
            var sent = Binding.ReadToken(request);
            if (sent.Invalid) return Invalid(sent);
            if (sent.Scheme.Length > 0)
            {
                var (_, refused) = await VerifyAsync(sent, expectation, cancellationToken).ConfigureAwait(false);
                if (refused is not null) return refused;
            }
        }
        return Pass(new(principal, session));
    }

    private ZitadelRefuse Invalid(SentToken sent) =>
        ZitadelRefuse.Of(400, ZitadelErrorCode.TokenInvalid, Challenges(sent.Scheme, "invalid_request"), problemDetails: _options.ProblemDetails);

    private async Task<(ZitadelPrincipal?, ZitadelRefuse?)> VerifyAsync(SentToken sent, ZitadelExpectation expectation, CancellationToken cancellationToken)
    {
        if (sent.Token is null) return (null, Invalid(sent));
        try
        {
            return (await _parts.Verifier.VerifyAsync(ZitadelAccessToken.From(sent.Token), expectation, cancellationToken).ConfigureAwait(false), null);
        }
        catch (ZitadelAuthException error)
        {
            var refused = ZitadelRefuse.Refusal(error, _options.ProblemDetails);
            return (null, refused.Status == 401
                ? ZitadelRefuse.Of(401, refused.Code, Challenges(sent.Scheme, "invalid_token"), problemDetails: _options.ProblemDetails, cause: error)
                : refused);
        }
    }

    private async Task<ZitadelGuardResult> TokenAsync(HttpRequestMessage request, SentToken sent, ZitadelExpectation expectation, CancellationToken cancellationToken)
    {
        var (principal, failed) = await VerifyAsync(sent, expectation, cancellationToken).ConfigureAwait(false);
        if (principal is null) return failed!;
        var (headers, refused) = await Binding.CheckAsync(request, _options.ProofAddress?.Value, sent.Scheme, principal.Claims, _options.Proofs ?? [], cancellationToken).ConfigureAwait(false);
        if (refused is null) return Guarding.Claimed(request, Pass(new(principal, null, headers)));
        return refused.Status != 401
            ? ZitadelRefuse.Of(refused.Status, refused.Code, headers: new Dictionary<string, string> { ["retry-after"] = "5" }, problemDetails: _options.ProblemDetails, cause: refused.Cause)
            : ZitadelRefuse.Of(401, refused.Code, Challenges(sent.Scheme, refused.Name), headers, _options.ProblemDetails, refused.Cause);
    }

    private IReadOnlyList<ZitadelChallenge> Challenges(string scheme, string? error = null) =>
        Binding.Challenges(new() { Error = error }, scheme, _options.Proofs ?? []);

    private ZitadelRefuse LoginRequired() =>
        ZitadelRefuse.Of(401, ZitadelErrorCode.LoginRequired, Challenges(""), problemDetails: _options.ProblemDetails);

    private ZitadelGuardResult Pass(ZitadelProceed result) => _callers.Contains(result.Principal!.Kind)
        ? result : ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing, problemDetails: _options.ProblemDetails);
}

/// <summary>Asks a decider after the caller is known.</summary>
public sealed class ZitadelPermissionGuard : IZitadelGuard, IWrappingGuard
{
    private readonly IZitadelDecider _permissions;
    private readonly ZitadelSubject _subject;
    private readonly ZitadelObjectRef? _object;
    private readonly ZitadelTeamId? _team;

    internal ZitadelPermissionGuard(IZitadelGuard first, ZitadelPermissions permissions, ZitadelSubject subject, ZitadelObjectRef? @object = null, ZitadelTeamId? team = null)
    {
        if (!permissions.CanAnswer(subject.Kind)) throw ZitadelAuthException.Config("decider");
        if (@object is not null && subject.Kind != "action") throw ZitadelAuthException.Config("object");
        if (team is not null && !permissions.ReadsTeam(subject.Kind)) throw ZitadelAuthException.Config("team");
        First = first;
        _permissions = permissions;
        _subject = subject;
        _object = @object;
        _team = team;
    }

    public IZitadelGuard First { get; }
    public string Name => "permission";

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        var result = await GuardChain.CurrentAsync(First, request, context, cancellationToken).ConfigureAwait(false);
        if (result is not ZitadelProceed proceed) return result;
        if (proceed.Principal is null) return ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing);
        try
        {
            var answers = await _permissions.DecideAsync([new(proceed.Principal, _subject, _object, _team)], cancellationToken).ConfigureAwait(false);
            return answers.Count > 0 && answers[0].Allowed ? proceed : ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing);
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            return error is ZitadelAuthException { Temporary: true } temporary
                ? ZitadelRefuse.Refusal(temporary)
                : ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing, cause: error);
        }
    }
}

/// <summary>Step up: the login must be strong or fresh enough.</summary>
public sealed class ZitadelAssuranceGuard : IZitadelGuard, IWrappingGuard
{
    private readonly ZitadelGuardParts _parts;
    private readonly ZitadelAssurance _assurance;

    internal ZitadelAssuranceGuard(IZitadelGuard first, ZitadelGuardParts parts, ZitadelAssurance assurance)
    {
        assurance.Check();
        First = first;
        _parts = parts;
        _assurance = assurance;
    }

    public IZitadelGuard First { get; }
    public string Name => "assurance";

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        var result = await GuardChain.CurrentAsync(First, request, context, cancellationToken).ConfigureAwait(false);
        if (result is not ZitadelProceed proceed) return result;
        if (proceed.Principal is { } p && _assurance.Met(p.Acr, p.Amr, p.AuthTime, _parts.Clock.Now(), _parts.Leeway, _parts.MfaAcrValues)) return result;
        if (_parts.Login is { } login && GuardChain.IsBrowserPage(request) && proceed.Session is not null)
        {
            try
            {
                var redirect = await login.StartAsync(new ZitadelLoginStartOptions { ReturnTo = request.RequestUri!.PathAndQuery, Assurance = _assurance }, request, cancellationToken).ConfigureAwait(false);
                return new ZitadelRedirectResult(redirect.Location, redirect.Cookies);
            }
            catch (ZitadelAuthException error)
            {
                return ZitadelRefuse.Refusal(error);
            }
        }
        var values = _assurance.Acr is { Count: > 0 } acr ? acr : _assurance.Mfa ? _parts.MfaAcrValues : [];
        return ZitadelRefuse.Of(401, ZitadelErrorCode.AssuranceRequired,
            [new ZitadelChallenge { Error = "insufficient_user_authentication", AcrValues = values, MaxAgeSeconds = _assurance.MaxAgeSeconds }]);
    }
}

/// <summary>Refuses an impersonated session, unless the application allows the actor.</summary>
public sealed class ZitadelActorGuard : IZitadelGuard, IWrappingGuard
{
    private readonly IReadOnlyList<ZitadelUserId> _allowed;

    internal ZitadelActorGuard(IZitadelGuard first, IReadOnlyList<ZitadelUserId>? allowed = null)
    {
        First = first;
        _allowed = allowed ?? [];
    }

    public IZitadelGuard First { get; }
    public string Name => "actor";

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        var result = await GuardChain.CurrentAsync(First, request, context, cancellationToken).ConfigureAwait(false);
        if (result is not ZitadelProceed proceed) return result;
        return proceed.Principal is { } p && (p.Actor is not { } actor || _allowed.Contains(actor))
            ? result : ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing);
    }
}

/// <summary>Every guard must pass.</summary>
public sealed class ZitadelAllGuards : IZitadelGuard, IWrappingGuard
{
    private readonly IReadOnlyList<IZitadelGuard> _guards;

    public ZitadelAllGuards(params IReadOnlyList<IZitadelGuard> guards)
    {
        if (guards.Count == 0) throw ZitadelAuthException.Config("guards");
        _guards = [.. guards];
    }

    public IZitadelGuard First => _guards[0];
    public string Name => "all";

    public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default)
    {
        var done = context?.Checked;
        ZitadelPrincipal? principal = null;
        ZitadelUserSession? session = null;
        var headers = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        foreach (var guard in _guards)
        {
            var inner = (context ?? new()) with
            {
                Principal = done is null ? context?.Principal : done.Principal,
                Session = done is null ? context?.Session : done.Session,
                Checked = done,
            };
            var result = GuardChain.OnCaller(principal ?? done?.Principal,
                await guard.DecideAsync(request, inner, cancellationToken).ConfigureAwait(false));
            if (result is not ZitadelProceed proceed) return result;
            principal ??= proceed.Principal;
            session ??= proceed.Session;
            var passed = new Dictionary<IZitadelGuard, ZitadelProceed>(done?.Passed ?? new Dictionary<IZitadelGuard, ZitadelProceed>());
            if (proceed.Principal is not null) passed[GuardChain.Authenticating(guard)] = new(proceed.Principal, proceed.Session);
            if (principal is not null) done = new(principal, session, passed, done?.Owner ?? proceed.Owner ?? GuardChain.OwnerOf(guard));
            foreach (var (name, value) in proceed.Headers ?? new Dictionary<string, string>())
                headers[name] = headers.TryGetValue(name, out var old) ? $"{old}, {value}" : value;
        }
        return new ZitadelProceed(principal, session, headers) { Owner = done?.Owner };
    }
}

/// <summary>Builds the guards of an application.</summary>
public sealed class ZitadelGuards
{
    private readonly ZitadelGuardParts _parts;
    internal ZitadelGuards(ZitadelGuardParts parts) => _parts = parts;

    public IZitadelGuard Login(ZitadelSignInOptions? signIn = null) => new ZitadelLoginGuard(_parts, signIn);
    public IZitadelGuard SignedOut(string redirectTo = "/") => new ZitadelSignedOutGuard(_parts, redirectTo);
    public IZitadelGuard Reject(ZitadelRejectOptions? options = null) => new ZitadelRejectGuard(_parts, options);
    public IZitadelGuard Role(ZitadelRole role, ZitadelRejectOptions? options = null, ZitadelTeamId? team = null) => Permission(role, options, null, team);
    public IZitadelGuard Scope(ZitadelScope scope, ZitadelRejectOptions? options = null) => Permission(scope, options, null, null);
    public IZitadelGuard Permission(ZitadelAction action, ZitadelObjectRef? @object = null) => Permission(action, null, @object, null);
    public IZitadelGuard StepUp(ZitadelAssurance assurance, IZitadelGuard? first = null) => new ZitadelAssuranceGuard(first ?? Login(), _parts, assurance);
    public IZitadelGuard Actor(IReadOnlyList<ZitadelUserId>? allowed = null) => new ZitadelActorGuard(Login(), allowed);

    private IZitadelGuard Permission(ZitadelSubject subject, ZitadelRejectOptions? options, ZitadelObjectRef? @object, ZitadelTeamId? team)
    {
        // With callers or an expectation it is an API route, which is refused and never redirected.
        var api = options is { IsApi: true };
        // A login guard sends no problem details.
        if (!api && options?.ProblemDetails == true) throw ZitadelAuthException.Config("problemDetails");
        if (!api && options?.ProofAddress is not null) throw ZitadelAuthException.Config("proofs");
        return new ZitadelPermissionGuard(api ? Reject(options) : Login(), _parts.Permissions, subject, @object, team);
    }
}
