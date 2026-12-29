using System.Text.Json;

namespace Zitadel.Auth;

/// <summary>Runs after a login and can refuse it.</summary>
public interface IZitadelLoginHook
{
    Task<ZitadelUserSession> AfterLoginAsync(ZitadelUserSession session, CancellationToken cancellationToken = default);
}

internal sealed record ZitadelLoginParts
{
    public required ZitadelAuthConfig Config { get; init; }
    public required ZitadelServices Services { get; init; }
    public required IZitadelDialect Dialect { get; init; }
    public required ZitadelTokenClient TokenClient { get; init; }
    public ZitadelSessions? Sessions { get; init; }
    public AttemptCookie? Attempts { get; init; }
    public required Func<CancellationToken, Task<ZitadelServerMetadata>> Metadata { get; init; }
    public required Func<CancellationToken, Task<ZitadelKeySet>> Keys { get; init; }
    public IReadOnlyList<IZitadelAlgorithm>? Algorithms { get; init; }
    public IReadOnlyList<IZitadelAuthorizeStep>? Steps { get; init; }
    public IReadOnlyList<IZitadelLoginHook>? Hooks { get; init; }
}

/// <summary>The web login: authorization code with PKCE.</summary>
public sealed class ZitadelLogin
{
    private static readonly string[] Reserved = ["state", "nonce", "code_challenge", "code_challenge_method", "client_id", "redirect_uri", "response_type", "scope", "request"];
    private readonly ZitadelLoginParts _parts;

    internal ZitadelLogin(ZitadelLoginParts parts) => _parts = parts;

    public async Task<ZitadelRedirect> StartAsync(ZitadelLoginStartOptions? start = null, HttpRequestMessage? request = null, CancellationToken cancellationToken = default)
    {
        start ??= new();
        var redirectUrl = RedirectUrl();
        var (_, attempts) = Web();
        var (location, attempt) = await Telemetry.Observe(ZitadelAttributes.SpanLoginStart,
            _ => PrepareAsync(start, redirectUrl, cancellationToken),
            (ZitadelAttributes.ServerAddress, Telemetry.Host(_parts.Config.Issuer))).ConfigureAwait(false);
        var previous = request is null ? [] : attempts.Read(request);
        return new(location, [attempts.Write([.. previous, attempt])]);
    }

    internal async Task<(Uri Location, LoginAttempt Attempt)> PrepareAsync(ZitadelLoginStartOptions start, string redirectUrl, CancellationToken cancellationToken)
    {
        var config = _parts.Config;
        var metadata = await _parts.Metadata(cancellationToken).ConfigureAwait(false);
        var endpoint = metadata.AuthorizationEndpoint ?? throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
        var resources = start.Resources ?? [];
        var projects = start.Projects ?? new Dictionary<ZitadelResourceUrl, ZitadelProjectId>();
        if (projects.Keys.Any(r => !resources.Contains(r))) throw ZitadelAuthException.Config("projects");
        List<ZitadelScope> scopes =
        [
            ZitadelScope.From("openid"),
            .. config.Scopes is { Count: > 0 } own ? own : [ZitadelScope.From("offline_access")],
            .. start.Scopes ?? [],
            .. _parts.Dialect.Scopes(start.Team, start.IdpHint, [.. resources.Where(projects.ContainsKey).Select(r => projects[r])]),
        ];
        var scope = scopes.Select(s => s.Value).Distinct().ToList();
        var parameters = new List<KeyValuePair<string, string>>
        {
            new("response_type", "code"),
            new("client_id", config.RequiredClientId()),
            new("redirect_uri", redirectUrl),
            new("scope", string.Join(' ', scope)),
        };
        void Extra(string name, string? value)
        {
            if (!string.IsNullOrEmpty(value)) parameters.Add(new(name, value));
        }
        Extra("login_hint", start.LoginHint);
        Extra("ui_locales", start.UiLocales is null ? null : string.Join(' ', start.UiLocales));
        Extra("prompt", start.Prompt);
        var request = new ZitadelAuthorizeRequest(parameters);
        foreach (var step in Steps(start)) request = await step.PrepareAsync(request, cancellationToken).ConfigureAwait(false);
        string Protected(ZitadelAuthorizeRequest r) => string.Join('\n', Reserved.Select(n => string.Join('\0', r.Params.Where(p => p.Key == n).Select(p => p.Value))));
        var before = Protected(request);
        foreach (var step in _parts.Steps ?? []) request = await step.PrepareAsync(request, cancellationToken).ConfigureAwait(false);
        if (Protected(request) != before) throw ZitadelAuthException.Config("authorizeSteps");
        var attempt = new LoginAttempt
        {
            State = request.State,
            Nonce = request.Nonce,
            Verifier = request.Verifier,
            ReturnTo = ZitadelReturnTo.Resolve(start.ReturnTo, redirectUrl, config.DefaultReturnTo ?? "/"),
            CreatedAt = _parts.Services.Clock.Now().ToUnixTimeSeconds(),
            Team = start.Team?.Value,
            Assurance = start.Assurance,
            Resources = start.Resources is null ? null : [.. start.Resources.Select(r => r.Value)],
            Scopes = (request.Params.Get("scope") ?? "").Split(' '),
            Projects = start.Projects?.ToDictionary(p => p.Key.Value, p => p.Value.Value),
        };
        return (new Uri(Query.Append(endpoint, request.Params)), attempt);
    }

    public Task<ZitadelLoginResult> FinishAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) =>
        Telemetry.Observe(ZitadelAttributes.SpanLoginCallback, async _ =>
        {
            var redirectUrl = RedirectUrl();
            var (sessions, attempts) = Web();
            var parameters = Query.Parse(request.RequestUri!.Query);
            var list = attempts.Read(request);
            var attempt = list.FirstOrDefault(a => a.State == parameters.Get("state"))
                ?? throw new ZitadelAuthException(ZitadelErrorCode.CallbackInvalid);
            var (_, session) = await AcceptAsync(parameters, attempt, redirectUrl, cancellationToken).ConfigureAwait(false);
            var cookies = await sessions.SaveAsync(session, cancellationToken).ConfigureAwait(false);
            var rest = list.Where(a => !ReferenceEquals(a, attempt)).ToList();
            return new ZitadelLoginResult(session, [.. cookies, attempts.Write(rest)],
                ZitadelReturnTo.Resolve(attempt.ReturnTo, redirectUrl, _parts.Config.DefaultReturnTo ?? "/"));
        }, (ZitadelAttributes.ServerAddress, Telemetry.Host(_parts.Config.Issuer)));

    internal async Task<(ZitadelTokenSet Set, ZitadelUserSession Session)> AcceptAsync(IReadOnlyList<KeyValuePair<string, string>> parameters,
        LoginAttempt attempt, string redirectUrl, CancellationToken cancellationToken)
    {
        var services = _parts.Services;
        var metadata = await _parts.Metadata(cancellationToken).ConfigureAwait(false);
        var answer = new ZitadelAuthorizeAnswer(parameters, attempt.State, attempt.Nonce, attempt.Verifier, metadata.Issuer,
            metadata.AuthorizationResponseIssParameterSupported);
        foreach (var step in Steps(new()).Concat(_parts.Steps ?? [])) answer = await step.AcceptAsync(answer, cancellationToken).ConfigureAwait(false);
        if (parameters.Get("error") is { } refused)
            throw new ZitadelAuthException(ZitadelErrorCode.LoginRefused, serverError: refused, serverDescription: parameters.Get("error_description"),
                consentUrl: Uri.TryCreate(parameters.Get("consent_url"), UriKind.Absolute, out var consent) ? consent : null,
                consentCause: parameters.Get("cause"));
        var code = parameters.Get("code");
        if (string.IsNullOrEmpty(code)) throw new ZitadelAuthException(ZitadelErrorCode.CallbackInvalid);
        var once = $"zitadel:attempt:{Crypto.Sha256(attempt.State)}";
        if (!await services.Cache.AddIfAbsentAsync(once, TimeSpan.FromSeconds(AttemptCookie.LifeSeconds), cancellationToken).ConfigureAwait(false))
            throw new ZitadelAuthException(ZitadelErrorCode.CallbackInvalid);
        ZitadelTokenSet set;
        try
        {
            set = await _parts.TokenClient.RequestAsync(new ZitadelCodeGrant(code, attempt.Verifier, redirectUrl,
                attempt.Resources?.Select(ZitadelResourceUrl.From).ToList()), cancellationToken).ConfigureAwait(false);
        }
        catch
        {
            // A failed exchange may be tried again.
            try { await services.Cache.PutAsync(once, "", TimeSpan.FromSeconds(1), CancellationToken.None).ConfigureAwait(false); }
            catch (Exception error) when (error is not OperationCanceledException) { /* The mark expires by itself. */ }
            throw;
        }
        if (set.Scopes.Count == 0) set = set with { Scopes = [.. attempt.Scopes.Where(s => s.Length > 0).Select(ZitadelScope.From)] };
        var session = await NewSessionAsync(set, attempt.Nonce, cancellationToken).ConfigureAwait(false);
        CheckAsked(session, attempt);
        if (attempt.Resources is { Count: > 0 })
        {
            session = session with
            {
                RequestedResources = attempt.Resources.ToDictionary(ZitadelResourceUrl.From,
                    r => attempt.Projects?.TryGetValue(r, out var project) == true ? ZitadelProjectId.From(project) : (ZitadelProjectId?)null),
            };
        }
        foreach (var hook in _parts.Hooks ?? []) session = await RunAsync(hook, session, cancellationToken).ConfigureAwait(false);
        return (set, session);
    }

    private static async Task<ZitadelUserSession> RunAsync(IZitadelLoginHook hook, ZitadelUserSession session, CancellationToken cancellationToken)
    {
        ZitadelUserSession next;
        try
        {
            next = await hook.AfterLoginAsync(session, cancellationToken).ConfigureAwait(false);
        }
        catch (Exception cause) when (cause is not ZitadelAuthException { Code: ZitadelErrorCode.LoginRefused } and not OperationCanceledException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.LoginRefused, cause: cause);
        }
        return next.UserId == session.UserId && next.ServerSessionId == session.ServerSessionId && ReferenceEquals(next.Tokens, session.Tokens)
            ? next : throw ZitadelAuthException.Config("loginHooks");
    }

    private (ZitadelSessions, AttemptCookie) Web() =>
        _parts is { Sessions: { } sessions, Attempts: { } attempts } ? (sessions, attempts) : throw ZitadelAuthException.Config("secrets");

    private async Task<ZitadelUserSession> NewSessionAsync(ZitadelTokenSet set, string nonce, CancellationToken cancellationToken)
    {
        var idToken = set.IdToken ?? throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        var services = _parts.Services;
        var metadata = await _parts.Metadata(cancellationToken).ConfigureAwait(false);
        var keys = await _parts.Keys(cancellationToken).ConfigureAwait(false);
        var claims = await new ZitadelJwt(_parts.Algorithms, services.Clock, _parts.Config.Leeway)
            .VerifyAsync(idToken.Reveal(), keys.KeysAsync, new ZitadelJwtExpectation(metadata.Issuer, [_parts.Config.RequiredClientId()])).ConfigureAwait(false);
        // A token that was made for another client names it in azp.
        var foreign = claims.Get("azp") is not null && claims.String("azp") != _parts.Config.RequiredClientId();
        if (claims.String("nonce") != nonce || foreign) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid);
        var principal = _parts.Dialect.Principal(claims, set.AccessToken);
        var kept = System.Text.Json.Nodes.JsonObject.Create(claims.Json)!;
        foreach (var name in new[] { "nonce", "at_hash", "c_hash", "exp", "iat" }) kept.Remove(name);
        using var document = JsonDocument.Parse(kept.ToJsonString());
        var now = services.Clock.Now();
        return new ZitadelUserSession
        {
            Id = ZitadelSessionId.From(Values.Random(services.Random)),
            UserId = principal.Id,
            ServerSessionId = claims.String("sid") is { Length: > 0 } sid ? ZitadelServerSessionId.From(sid) : null,
            Team = principal.Team,
            AuthTime = principal.AuthTime,
            Acr = principal.Acr,
            Amr = principal.Amr,
            Actor = principal.Actor,
            Claims = new ZitadelClaims(document.RootElement.Clone()),
            Tokens = set,
            CreatedAt = now,
            LastUsed = now,
            Clock = services.Clock,
        };
    }

    private void CheckAsked(ZitadelUserSession session, LoginAttempt attempt)
    {
        if (attempt.Team is not null && session.Team?.Value != attempt.Team) throw new ZitadelAuthException(ZitadelErrorCode.LoginRefused);
        if (attempt.Assurance is { } assurance && !assurance.Met(session.Acr, session.Amr, session.AuthTime, _parts.Services.Clock.Now(),
            _parts.Config.Leeway ?? TimeSpan.FromSeconds(60), _parts.Config.MfaAcrValues ?? ["mfa"]))
            throw new ZitadelAuthException(ZitadelErrorCode.AssuranceRequired);
    }

    private List<IZitadelAuthorizeStep> Steps(ZitadelLoginStartOptions start)
    {
        var random = _parts.Services.Random;
        List<IZitadelAuthorizeStep> steps = [new ZitadelStateStep(random), new ZitadelPkceStep(random), new ZitadelIssuerStep()];
        if (start.Resources is { Count: > 0 }) steps.Add(new ZitadelResourceStep(start.Resources));
        if (start.Assurance is not null) steps.Add(new ZitadelAssuranceStep(start.Assurance, _parts.Config.MfaAcrValues));
        return steps;
    }

    private string RedirectUrl() => _parts.Config.RedirectUrl ?? throw ZitadelAuthException.Config("redirectUrl");
}
