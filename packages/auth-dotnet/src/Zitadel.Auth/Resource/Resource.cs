using System.Text.Json.Nodes;

namespace Zitadel.Auth;

/// <summary>The protected resource metadata of an API (RFC 9728).</summary>
public sealed class ZitadelResourceDocument
{
    private readonly JsonObject _fields;

    public ZitadelResourceDocument(ZitadelResourceUrl resource, IReadOnlyList<string> issuers,
        IReadOnlyList<ZitadelScope>? scopes = null, IReadOnlyList<IZitadelProofChecker>? proofs = null)
    {
        var url = new Uri(resource.Value);
        var path = url.AbsolutePath == "/" ? "" : url.AbsolutePath;
        Url = $"{url.GetLeftPart(UriPartial.Authority)}/.well-known/oauth-protected-resource{path}";
        var dpop = Binding.SchemeChecker(proofs ?? []);
        _fields = new JsonObject
        {
            ["resource"] = resource.Value,
            ["authorization_servers"] = new JsonArray([.. issuers.Select(i => (JsonNode)i)]),
        };
        if (scopes is { Count: > 0 }) _fields["scopes_supported"] = new JsonArray([.. scopes.Select(s => (JsonNode)s.Value)]);
        _fields["bearer_methods_supported"] = new JsonArray("header");
        if (dpop is not null)
        {
            _fields["dpop_signing_alg_values_supported"] = new JsonArray([.. dpop.Algorithms.Select(a => (JsonNode)a)]);
            if (!Binding.AllowsBearer(proofs!)) _fields["dpop_bound_access_tokens_required"] = true;
        }
    }

    /// <summary>Where the document is served.</summary>
    public string Url { get; }

    public string ToJson() => _fields.ToJsonString();
}

/// <summary>An API that accepts access tokens of ZITADEL.</summary>
public sealed class ZitadelProtectedResource
{
    private sealed class ResourceGuard(ZitadelProtectedResource resource) : IZitadelGuard, IOwnedGuard
    {
        object? IOwnedGuard.Owner => resource.Owner;
        public string Name => "resource";
        public async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default) =>
            Guarding.Claimed(request, await resource.DecideAsync(request, cancellationToken).ConfigureAwait(false));
    }

    private readonly IZitadelTokenVerifier _verifier;
    private readonly ZitadelResourceUrl _address;
    private readonly IReadOnlyList<ZitadelScope> _scopes;
    private readonly IReadOnlyList<ZitadelRole> _roles;
    private readonly IReadOnlyList<ZitadelPrincipalKind> _callers;
    private readonly IReadOnlyList<IZitadelProofChecker> _proofs;
    private readonly bool _problemDetails;
    private readonly ResourceGuard _guard;
    private static readonly ZitadelPermissions BuiltIn = new();

    public ZitadelProtectedResource(ZitadelResourceUrl address, ZitadelIssuer issuer, IZitadelTokenVerifier verifier,
        IReadOnlyList<ZitadelAudience>? audiences = null, string? tokenType = null, IReadOnlyList<ZitadelScope>? scopes = null,
        IReadOnlyList<ZitadelRole>? roles = null, IReadOnlyList<ZitadelPrincipalKind>? callers = null,
        IReadOnlyList<IZitadelProofChecker>? proofs = null, bool problemDetails = false)
    {
        Expectation = new(issuer, audiences is { Count: > 0 } ? audiences : [ZitadelAudience.From(address.Value)], tokenType);
        Expectation.Check();
        if (callers is { Count: 0 }) throw ZitadelAuthException.Config("callers");
        Document = new(address, [issuer.Value], scopes, proofs);
        _verifier = verifier;
        _address = address;
        _scopes = scopes ?? [];
        _roles = roles ?? [];
        _callers = callers ?? [ZitadelPrincipalKind.User];
        _proofs = proofs ?? [];
        _problemDetails = problemDetails;
        _guard = new(this);
    }

    /// <summary>What the guards of the instance have in common, so that they share the caller.</summary>
    internal object? Owner { get; init; }

    public ZitadelExpectation Expectation { get; }
    public ZitadelResourceDocument Document { get; }
    public IZitadelGuard Guard() => _guard;

    /// <summary>Verifies a token of a caller of this API, without the checks of the guard on scopes, roles and callers.</summary>
    public Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, CancellationToken cancellationToken = default) =>
        _verifier.VerifyAsync(token, Expectation, cancellationToken);

    private async Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var sent = Binding.ReadToken(request);
        IReadOnlyList<ZitadelChallenge> Challenges(ZitadelChallenge values) =>
            Binding.Challenges(values with { ResourceMetadata = Document.Url }, sent.Scheme, _proofs);
        IReadOnlyList<string>? scopes = _scopes.Count > 0 ? [.. _scopes.Select(s => s.Value)] : null;
        if (sent.Invalid)
            return ZitadelRefuse.Of(400, ZitadelErrorCode.TokenInvalid, Challenges(new() { Error = "invalid_request" }), problemDetails: _problemDetails);
        if (sent.Token is null)
            return ZitadelRefuse.Of(401, ZitadelErrorCode.LoginRequired, Challenges(new() { Scope = scopes }), problemDetails: _problemDetails);
        ZitadelRefuse Rejected(string code, string error, IReadOnlyDictionary<string, string>? headers, Exception? cause) =>
            ZitadelRefuse.Of(401, code, Challenges(new() { Scope = scopes, Error = error }), headers, _problemDetails, cause);
        ZitadelPrincipal principal;
        try
        {
            principal = await _verifier.VerifyAsync(ZitadelAccessToken.From(sent.Token), Expectation, cancellationToken).ConfigureAwait(false);
        }
        catch (ZitadelAuthException error)
        {
            var result = ZitadelRefuse.Refusal(error, _problemDetails);
            return result.Status == 401 ? Rejected(result.Code, "invalid_token", null, error) : result;
        }
        var (headers, refused) = await Binding.CheckAsync(request, _address.Value, sent.Scheme, principal.Claims, _proofs, cancellationToken).ConfigureAwait(false);
        if (refused is not null)
        {
            return refused.Status != 401
                ? ZitadelRefuse.Of(refused.Status, refused.Code, headers: new Dictionary<string, string> { ["retry-after"] = "5" }, problemDetails: _problemDetails, cause: refused.Cause)
                : Rejected(refused.Code, refused.Name, headers, refused.Cause);
        }
        if (!_callers.Contains(principal.Kind)) return ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing, headers: headers, problemDetails: _problemDetails);
        var permissions = Owner as ZitadelPermissions ?? BuiltIn;
        var refusedScope = await GrantAsync(principal, permissions, _scopes.Select(s => (ZitadelSubject)s), cancellationToken,
            cause => ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing, Challenges(new() { Error = "insufficient_scope", Scope = scopes }), headers, _problemDetails, cause),
            _problemDetails).ConfigureAwait(false);
        if (refusedScope is not null) return refusedScope;
        var refusedRole = await GrantAsync(principal, permissions, _roles.Select(r => (ZitadelSubject)r), cancellationToken,
            cause => ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing, headers: headers, problemDetails: _problemDetails, cause: cause), _problemDetails).ConfigureAwait(false);
        if (refusedRole is not null) return refusedRole;
        return new ZitadelProceed(principal, null, headers);
    }

    /// <summary>Asks the deciders of the guards about each subject, as the guards do. A temporary error answers as the guards do, and any other error denies.</summary>
    private static async Task<ZitadelGuardResult?> GrantAsync(ZitadelPrincipal principal, ZitadelPermissions permissions, IEnumerable<ZitadelSubject> subjects,
        CancellationToken cancellationToken, Func<Exception?, ZitadelRefuse> denied, bool problemDetails)
    {
        try
        {
            foreach (var subject in subjects)
            {
                if (!(await permissions.DecideAsync([new(principal, subject)], cancellationToken).ConfigureAwait(false))[0].Allowed) return denied(null);
            }
            return null;
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested)
        {
            return error is ZitadelAuthException { Temporary: true } temporary ? ZitadelRefuse.Refusal(temporary, problemDetails) : denied(error);
        }
    }
}
