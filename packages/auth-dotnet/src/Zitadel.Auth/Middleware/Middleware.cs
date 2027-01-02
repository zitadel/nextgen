using System.Net;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>Opens the session before the application and adds its cookies after.</summary>
public sealed class ZitadelSessionMiddleware(ZitadelSessions sessions, IZitadelDialect? dialect = null)
{
    public async Task<HttpResponseMessage> HandleAsync(HttpRequestMessage request,
        Func<HttpRequestMessage, ZitadelGuardContext, CancellationToken, Task<HttpResponseMessage>> next, CancellationToken cancellationToken = default)
    {
        var (refused, context) = await OpenAsync(request, cancellationToken).ConfigureAwait(false);
        if (refused is not null) return refused;
        return Guarding.WithSessionCookies(await next(request, context!, cancellationToken).ConfigureAwait(false), Guarding.SessionCookies(request));
    }

    /// <summary>The part before the application: a response that ends the request, or what is known about the caller.</summary>
    internal async Task<(HttpResponseMessage?, ZitadelGuardContext?)> OpenAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        var hosted = sessions.Hosted is not null;
        if (hosted && OwnRoute(request.RequestUri!.AbsolutePath)) return (null, new());
        ZitadelUserSession? session = null;
        try
        {
            session = (await Guarding.OpenAsync(sessions, request, cancellationToken).ConfigureAwait(false)).Session;
        }
        catch (ZitadelAuthException error)
        {
            var open = hosted && error.Code == ZitadelErrorCode.ServerUnavailable;
            if (!open && error.Code != ZitadelErrorCode.RenewalRefused)
                return (Guarding.Response(ZitadelRefuse.Refusal(error), request), null);
        }
        var usable = true;
        try { session?.AccessToken(); }
        catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.TryAgain)
        {
            var response = new HttpResponseMessage(HttpStatusCode.ServiceUnavailable);
            response.Headers.TryAddWithoutValidation("retry-after", "5");
            return (Guarding.WithSessionCookies(response, Guarding.SessionCookies(request)), null);
        }
        catch (ZitadelAuthException) { usable = false; /* Other states are the guards' to answer. */ }
        ZitadelPrincipal? principal = null;
        try { principal = !usable || dialect is null ? null : session?.Principal(dialect); }
        catch (ZitadelAuthException) { /* A session without a readable principal is no principal. */ }
        if (Guarding.CrossSite(request, sessions) is not null) return (null, new());
        if (!Guarding.Claim(request, principal, session))
        {
            var forbidden = ZitadelRefuse.Of(403, ZitadelErrorCode.PermissionMissing);
            return (Guarding.Response(forbidden, request), null);
        }
        return (null, new(principal, session));
    }

    private static bool OwnRoute(string path) =>
        path.StartsWith($"{ZitadelHostedProxy.BasePath}/", StringComparison.Ordinal)
        || path.StartsWith(ZitadelHostedProxy.WellKnownPath, StringComparison.Ordinal) || path == "/auth/logout";
}

/// <summary>Serves /auth/login, /auth/callback, the logout routes and the hosted proxy.</summary>
public sealed partial class ZitadelRouteHandler
{
    private const int FormLimit = 16 * 1024;
    private readonly string? _redirectUrl;
    private readonly Func<HttpRequestMessage, string> _host;
    private readonly ZitadelLogin? _login;
    private readonly ZitadelLogout _logout;
    private readonly IReadOnlyDictionary<string, IZitadelLogoutReceiver> _receivers;
    private readonly ZitadelHostedProxy? _proxy;

    public ZitadelRouteHandler(ZitadelLogout logout, string? redirectUrl = null, ZitadelLogin? login = null,
        IReadOnlyDictionary<string, IZitadelLogoutReceiver>? receivers = null, ZitadelHostedProxy? proxy = null,
        Func<HttpRequestMessage, string>? host = null)
    {
        _receivers = receivers ?? new Dictionary<string, IZitadelLogoutReceiver>();
        CheckReceivers(_receivers);
        _logout = logout;
        _redirectUrl = redirectUrl;
        _login = login;
        _proxy = proxy;
        _host = host ?? (request => request.RequestUri!.Authority);
    }

    [GeneratedRegex(@"^[^/{}?#][^{}?#]*\z")]
    private static partial Regex ReceiverName();

    internal static void CheckReceivers(IReadOnlyDictionary<string, IZitadelLogoutReceiver> receivers)
    {
        if (receivers.Any(r => r.Value is null || !ReceiverName().IsMatch(r.Key))) throw ZitadelAuthException.Config("logoutReceivers");
    }

    /// <summary>The path under which the routes are served, ending with a slash.</summary>
    public string BasePath
    {
        get
        {
            var callback = _proxy is null ? new Uri(_redirectUrl!).AbsolutePath : null;
            return callback?[..(callback.LastIndexOf('/') + 1)] ?? "/auth/";
        }
    }

    public async Task<HttpResponseMessage> HandleAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        var hosted = _proxy is not null;
        var callback = hosted ? null : new Uri(_redirectUrl!).AbsolutePath;
        var basePath = BasePath;
        var url = request.RequestUri!;
        var path = url.AbsolutePath;
        bool Is(string name, HttpMethod method) => path == basePath + name && request.Method == method;
        if (hosted && (path.StartsWith($"{ZitadelHostedProxy.BasePath}/", StringComparison.Ordinal)
            || path.StartsWith(ZitadelHostedProxy.WellKnownPath, StringComparison.Ordinal)))
            return await _proxy!.HandleAsync(request, cancellationToken).ConfigureAwait(false);
        var query = Query.Parse(url.Query);
        try
        {
            if (_login is not null && path == callback && request.Method == HttpMethod.Get && !Is("logout/callback", HttpMethod.Get))
            {
                var result = await _login.FinishAsync(request, cancellationToken).ConfigureAwait(false);
                return Redirect(result.ReturnTo, result.Cookies, HttpStatusCode.SeeOther);
            }
            if (_login is not null && Is("login", HttpMethod.Get))
            {
                IReadOnlyList<ZitadelResourceUrl>? resources = null;
                if (query.Get("resource") is { } resource)
                {
                    try { resources = [ZitadelResourceUrl.From(resource)]; }
                    catch (ZitadelAuthException) { return Text(ZitadelErrorCode.ConfigInvalid, HttpStatusCode.BadRequest); }
                }
                var found = await _login.StartAsync(new ZitadelLoginStartOptions
                {
                    ReturnTo = query.Get("return_to"),
                    LoginHint = query.Get("login_hint"),
                    Team = query.Get("team") is { Length: > 0 } team ? ZitadelTeamId.From(team) : null,
                    Resources = resources,
                }, request, cancellationToken).ConfigureAwait(false);
                return Redirect(found.Location.OriginalString, found.Cookies, HttpStatusCode.Found);
            }
            if (Is("logout", HttpMethod.Post))
            {
                if (IsCrossSite(request)) return new HttpResponseMessage(HttpStatusCode.Forbidden);
                var form = Messages.Header(request, "content-type")?.StartsWith("application/x-www-form-urlencoded", StringComparison.Ordinal) == true
                    ? Query.Parse(await Forms.ReadAsync(request, FormLimit, cancellationToken).ConfigureAwait(false) ?? "") : [];
                var found = await _logout.StartAsync(request, new(form.Get("return_to") ?? query.Get("return_to"), true), cancellationToken).ConfigureAwait(false);
                return Redirect(found.Location.OriginalString, found.Cookies, HttpStatusCode.SeeOther);
            }
            if (!hosted && Is("logout/callback", HttpMethod.Get))
            {
                var found = await _logout.FinishAsync(request, cancellationToken).ConfigureAwait(false);
                return Redirect(found.Location.OriginalString, found.Cookies, HttpStatusCode.SeeOther);
            }
            foreach (var (name, receiver) in _receivers)
                if (path == basePath + name) return await receiver.ReceiveAsync(request, cancellationToken).ConfigureAwait(false);
            return new HttpResponseMessage(HttpStatusCode.NotFound);
        }
        catch (ZitadelAuthException error)
        {
            return Text(error.Code, (HttpStatusCode)error.HttpStatus);
        }
    }

    private bool IsCrossSite(HttpRequestMessage request)
    {
        var site = Messages.Header(request, "sec-fetch-site");
        var origin = Messages.Header(request, "origin");
        if (site is not null and not "same-origin" and not "none") return true;
        if (origin is null) return false;
        if (_redirectUrl is not null) return origin != new Uri(_redirectUrl).GetLeftPart(UriPartial.Authority);
        return site is null && !(Uri.TryCreate(origin, UriKind.Absolute, out var from) && from.Authority == _host(request));
    }

    private static HttpResponseMessage Redirect(string location, IReadOnlyList<string> cookies, HttpStatusCode status)
    {
        var response = new HttpResponseMessage(status);
        response.Headers.TryAddWithoutValidation("location", location);
        response.Headers.TryAddWithoutValidation("cache-control", "no-store");
        return Guarding.WithSessionCookies(response, cookies);
    }

    private static HttpResponseMessage Text(string text, HttpStatusCode status)
    {
        var response = new HttpResponseMessage(status) { Content = new StringContent(text) };
        response.Headers.TryAddWithoutValidation("cache-control", "no-store");
        return response;
    }
}
