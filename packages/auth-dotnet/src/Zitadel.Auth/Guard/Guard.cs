using System.Net;
using System.Runtime.CompilerServices;

namespace Zitadel.Auth;

/// <summary>The answer of a guard: proceed, redirect or refuse.</summary>
public abstract record ZitadelGuardResult
{
    private protected ZitadelGuardResult() { }
}

public sealed record ZitadelProceed(ZitadelPrincipal? Principal = null, ZitadelUserSession? Session = null,
    IReadOnlyDictionary<string, string>? Headers = null) : ZitadelGuardResult
{
    internal object? Owner { get; init; }
}

public sealed record ZitadelRedirectResult(Uri Location, IReadOnlyList<string> Cookies) : ZitadelGuardResult;

public sealed record ZitadelRefuse(int Status, string Code, IReadOnlyList<KeyValuePair<string, string>> Headers,
    ZitadelProblem? Problem = null, Exception? Cause = null) : ZitadelGuardResult
{
    internal static ZitadelRefuse Of(int status, string code, IReadOnlyList<ZitadelChallenge>? challenge = null,
        IReadOnlyDictionary<string, string>? headers = null, bool problemDetails = false, Exception? cause = null)
    {
        var list = (headers ?? new Dictionary<string, string>()).Select(h => KeyValuePair.Create(h.Key, h.Value)).ToList();
        list.AddRange((challenge ?? []).Select(c => KeyValuePair.Create("www-authenticate", c.ToString())));
        return new(status, code, list, problemDetails ? new ZitadelProblem(code, status) : null, cause);
    }

    /// <summary>The refusal for an error of the library.</summary>
    internal static ZitadelRefuse Refusal(ZitadelAuthException error, bool problemDetails = false) => error.Temporary
        ? Of(error.HttpStatus == 429 ? 429 : 503, error.Code, headers: new Dictionary<string, string> { ["retry-after"] = "5" }, problemDetails: problemDetails, cause: error)
        : Of(error.HttpStatus, error.Code, problemDetails: problemDetails, cause: error);
}

public sealed record ZitadelGuardContext(ZitadelPrincipal? Principal = null, ZitadelUserSession? Session = null)
{
    internal Checked? Checked { get; init; }
}

internal sealed record Checked(ZitadelPrincipal Principal, ZitadelUserSession? Session, IReadOnlyDictionary<IZitadelGuard, ZitadelProceed> Passed, object? Owner);

internal interface IOwnedGuard
{
    object? Owner { get; }
}

/// <summary>A rule in front of a route.</summary>
public interface IZitadelGuard
{
    string Name { get; }
    Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default);
}

/// <summary>Running guards, and what every adapter shares.</summary>
internal static class Guarding
{
    private sealed class State
    {
        public readonly Dictionary<ZitadelSessions, ZitadelOpenedSession> Opened = [];
        public readonly Dictionary<ZitadelSessions, ZitadelAuthException> Undecided = [];
        public ZitadelPrincipal? Caller;
        public ZitadelUserId? User;
    }

    private static readonly ConditionalWeakTable<HttpRequestMessage, State> States = new();

    /// <summary>
    /// Whether a request names a token scheme (Bearer or DPoP) in any Authorization value, also when the token is
    /// empty or malformed. Such a request is decided by its token alone, and its session cookie is not read.
    /// </summary>
    internal static bool CarriesToken(HttpRequestMessage request)
    {
        var values = new List<string>();
        if (request.Headers.NonValidated.TryGetValues("authorization", out var header)) values.AddRange(header);
        if (request.Content?.Headers.NonValidated.TryGetValues("authorization", out var content) == true) values.AddRange(content);
        return values.Any(value =>
        {
            var scheme = value.Trim().Split((char[]?)null)[0];
            return scheme.Equals("bearer", StringComparison.OrdinalIgnoreCase) || scheme.Equals("dpop", StringComparison.OrdinalIgnoreCase);
        });
    }

    /// <summary>Opens the session of a request once for each instance, however many guards ask.</summary>
    public static async Task<ZitadelOpenedSession> OpenAsync(ZitadelSessions sessions, HttpRequestMessage request, CancellationToken cancellationToken)
    {
        if (CarriesToken(request)) return ZitadelOpenedSession.None;
        var state = States.GetOrCreateValue(request);
        if (!state.Opened.TryGetValue(sessions, out var found))
        {
            if (state.Undecided.TryGetValue(sessions, out var failed)) throw failed;
            try
            {
                found = await sessions.OpenAsync(request, cancellationToken).ConfigureAwait(false);
                state.Opened[sessions] = found;
            }
            catch (ZitadelAuthException error) when (sessions.Hosted is not null && error.Code == ZitadelErrorCode.ServerUnavailable)
            {
                state.Undecided[sessions] = error;
                throw;
            }
        }
        return found;
    }

    /// <summary>
    /// Keeps the first caller of a request, and is false for another one. A session without a principal names its
    /// caller by the user.
    /// </summary>
    public static bool Claim(HttpRequestMessage request, ZitadelPrincipal? principal, ZitadelUserSession? session = null)
    {
        if ((principal?.Id ?? session?.UserId) is not { } user) return true;
        var state = States.GetOrCreateValue(request);
        if (state.Caller is { } caller)
            return principal is null ? caller.Id == user : GuardChain.OnCaller(caller, new ZitadelProceed(principal)) is ZitadelProceed;
        if (state.User is { } named && named != user) return false;
        if (principal is not null) state.Caller = principal;
        else state.User = user;
        return true;
    }

    /// <summary>The result of a guard, refused when the request already has another caller.</summary>
    public static ZitadelGuardResult Claimed(HttpRequestMessage request, ZitadelGuardResult result) =>
        result is ZitadelProceed proceed && !Claim(request, proceed.Principal, proceed.Session)
            ? ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing)
            : result;

    public static IReadOnlyList<string> SessionCookies(HttpRequestMessage request) =>
        Secured(request, States.TryGetValue(request, out var state) ? [.. state.Opened.Values.SelectMany(found => found.Cookies)] : []);

    /// <summary>A cookie is Secure everywhere but on the own machine.</summary>
    public static IReadOnlyList<string> Secured(HttpRequestMessage request, IReadOnlyList<string> cookies) =>
        Cookies.IsLoopbackHost(request.RequestUri!.Host) ? cookies
            : [.. cookies.Select(c => c.Split(';').Any(p => p.Trim().Equals("secure", StringComparison.OrdinalIgnoreCase)) ? c : $"{c}; Secure")];

    internal static string CookieName(string? cookie) => (cookie ?? "").Split('=', 2)[0].Trim();

    public static HttpResponseMessage WithSessionCookies(HttpResponseMessage response, IReadOnlyList<string> cookies)
    {
        if (cookies.Count == 0) return response;
        // A cookie that the handler wrote wins by name, such as after a logout.
        var set = response.Headers.TryGetValues("set-cookie", out var found) ? found.Select(CookieName).ToHashSet() : [];
        foreach (var cookie in cookies.Where(c => !set.Contains(CookieName(c)))) response.Headers.TryAddWithoutValidation("set-cookie", cookie);
        response.Headers.Remove("cache-control");
        response.Headers.TryAddWithoutValidation("cache-control", "private, no-store");
        return response;
    }

    public static async Task<ZitadelGuardResult> DecideAsync(IZitadelGuard guard, HttpRequestMessage request, CancellationToken cancellationToken) =>
        await Telemetry.Observe(ZitadelAttributes.SpanGuardDecide, async activity =>
        {
            var decided = await guard.DecideAsync(request, cancellationToken: cancellationToken).ConfigureAwait(false);
            var kind = decided switch { ZitadelProceed => "proceed", ZitadelRedirectResult => "redirect", _ => "refuse" };
            activity?.SetTag(ZitadelAttributes.GuardName, guard.Name);
            activity?.SetTag(ZitadelAttributes.GuardResult, kind);
            if (decided is ZitadelRefuse refuse) activity?.SetTag(ZitadelAttributes.ErrorCode, refuse.Code);
            Telemetry.Count(ZitadelAttributes.MetricGuardResults, (ZitadelAttributes.GuardName, guard.Name), (ZitadelAttributes.GuardResult, kind));
            return decided;
        }).ConfigureAwait(false);

    /// <summary>The response of a redirect or a refusal.</summary>
    public static HttpResponseMessage Response(ZitadelGuardResult result, HttpRequestMessage request)
    {
        if (result is ZitadelRedirectResult redirect)
        {
            var found = new HttpResponseMessage(HttpStatusCode.Found);
            found.Headers.TryAddWithoutValidation("location", redirect.Location.OriginalString);
            found.Headers.TryAddWithoutValidation("cache-control", "no-store");
            return WithSessionCookies(found, [.. SessionCookies(request), .. Secured(request, redirect.Cookies)]);
        }
        var refuse = (ZitadelRefuse)result;
        var response = refuse.Problem?.ToResponse() ?? new HttpResponseMessage((HttpStatusCode)(refuse.Status < 400 ? 500 : refuse.Status));
        foreach (var (name, value) in refuse.Headers) response.Headers.TryAddWithoutValidation(name, value);
        return WithSessionCookies(response, SessionCookies(request));
    }

    public static ZitadelRefuse? CrossSite(HttpRequestMessage request, ZitadelSessions sessions, bool problemDetails = false)
    {
        if (request.Method.Method is "GET" or "HEAD" or "OPTIONS") return null;
        var site = Messages.Header(request, "sec-fetch-site");
        var origin = Messages.Header(request, "origin");
        var host = sessions.Hosted?.Origin(request).Authority ?? request.RequestUri!.Authority;
        var own = site is not null ? site is "same-origin" or "none"
            : origin is null || (Uri.TryCreate(origin, UriKind.Absolute, out var from) && from.Authority == host);
        return own ? null : ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing, problemDetails: problemDetails);
    }

    public static ZitadelAccessToken? BearerToken(HttpRequestMessage request)
    {
        var header = Messages.Header(request, "authorization");
        var bearer = header is not null && (header.Equals("bearer", StringComparison.OrdinalIgnoreCase) || header.StartsWith("bearer ", StringComparison.OrdinalIgnoreCase));
        var token = bearer && header!.Length > 7 ? header[7..].TrimStart(' ') : "";
        var found = token.Length > 0 && token.All(c => char.IsAsciiLetterOrDigit(c) || "._~+/=-".Contains(c));
        var inQuery = (request.RequestUri?.Query.TrimStart('?') ?? "").Split('&').Any(p => p.Split('=')[0] == "access_token");
        if (inQuery || (bearer && !found)) throw new ZitadelAuthException(ZitadelErrorCode.TokenInvalid, serverError: "invalid_request");
        return found ? ZitadelAccessToken.From(token) : null;
    }
}
