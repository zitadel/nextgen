using System.Text;
using System.Net;
using System.Text.RegularExpressions;

namespace Zitadel.Auth;

/// <summary>The header rules of the hosted proxy.</summary>
public sealed partial class ZitadelProxyHeaders(string appCookie, Uri app, string? loginPath = null, string? peer = null,
    bool trusted = false, string? sharedCookie = null)
{
    internal const string ServerCookie = "zitadel_session";
    private static readonly string[] Dropped =
        ["proxy-authorization", "accept-encoding", "cookie", "forwarded", "host", "connection", "content-length", "keep-alive", "transfer-encoding", "te", "upgrade"];

    public string AppCookie => appCookie;
    public Uri App => app;

    [GeneratedRegex(@"^[\w-]+\z")]
    private static partial Regex HeaderName();
    [GeneratedRegex(@"^(?!https?:)[a-z][a-z0-9+.-]*:", RegexOptions.IgnoreCase)]
    private static partial Regex OtherScheme();

    internal static string Bare(string name) => name.StartsWith("__Host-", StringComparison.Ordinal) ? name["__Host-".Length..] : name;

    public IReadOnlyList<KeyValuePair<string, string>> Request(IEnumerable<KeyValuePair<string, IEnumerable<string>>> incoming)
    {
        var all = new Dictionary<string, string>(StringComparer.Ordinal);
        foreach (var (key, values) in incoming)
        {
            var name = key.ToLowerInvariant();
            var value = string.Join(name == "cookie" ? "; " : ", ", values);
            all[name] = all.TryGetValue(name, out var old) ? $"{old}{(name == "cookie" ? ";" : ",")} {value}" : value;
        }
        var cookieHeader = all.GetValueOrDefault("cookie") ?? "";
        var forwardedFor = trusted ? all.GetValueOrDefault("x-forwarded-for") : null;
        var hops = (all.GetValueOrDefault("connection") ?? "").Split(',').Select(h => h.Trim().ToLowerInvariant()).Where(h => HeaderName().IsMatch(h));
        foreach (var name in Dropped.Concat(hops).ToList()) all.Remove(name);
        foreach (var name in all.Keys.ToList())
        {
            if ((name.StartsWith("x-zitadel-", StringComparison.Ordinal) && name != "x-zitadel-csrf") || name.StartsWith("x-forwarded-", StringComparison.Ordinal))
                all.Remove(name);
        }
        var cookies = new List<string>();
        var own = sharedCookie;
        foreach (var part in cookieHeader.Split(';'))
        {
            var at = part.IndexOf('=');
            if (at <= 0) continue;
            var name = part[..at].Trim();
            var value = part[(at + 1)..].Trim();
            if (name == appCookie) own = value;
            else if (Bare(name).StartsWith("_z", StringComparison.Ordinal)) cookies.Add($"{name}={value}");
        }
        if (!string.IsNullOrEmpty(own)) cookies.Add($"__Host-{ServerCookie}={own}");
        if (cookies.Count > 0) all["cookie"] = string.Join("; ", cookies);
        all["x-forwarded-prefix"] = ZitadelHostedProxy.BasePath;
        all["x-forwarded-host"] = app.Authority;
        all["x-forwarded-proto"] = app.Scheme;
        if (!string.IsNullOrEmpty(loginPath)) all["x-zitadel-login-path"] = loginPath.Split('?', '#')[0];
        var chain = string.Join(", ", new[] { forwardedFor, peer }.Where(v => !string.IsNullOrEmpty(v)));
        if (chain.Length > 0) all["x-forwarded-for"] = chain;
        return [.. all];
    }

    public IReadOnlyList<KeyValuePair<string, string>> Response(IEnumerable<KeyValuePair<string, IEnumerable<string>>> incoming, Uri request)
    {
        var result = new List<KeyValuePair<string, string>>();
        var setCookies = new List<string>();
        string? moved = null;
        var noStore = false;
        foreach (var (key, values) in incoming)
        {
            var name = key.ToLowerInvariant();
            if (name == "set-cookie") setCookies.AddRange(values);
            else if (name == "location") moved = values.FirstOrDefault();
            else if (name is not ("content-encoding" or "content-length" or "transfer-encoding" or "connection"))
                result.AddRange(values.Select(v => KeyValuePair.Create(name, v)));
        }
        foreach (var cookie in setCookies)
        {
            var parts = cookie.Split(';').Select(p => p.Trim()).ToList();
            var pair = parts[0];
            var at = pair.IndexOf('=');
            var name = at < 0 ? pair : pair[..at];
            if (Bare(name) == ServerCookie)
            {
                var kept = parts.Skip(1).Where(a => a.Split('=')[0].ToLowerInvariant() is not ("path" or "domain" or "httponly" or "samesite" or "secure"));
                IEnumerable<string> secure = appCookie.StartsWith("__Host-", StringComparison.Ordinal) ? ["Secure"] : [];
                result.Add(new("set-cookie", string.Join("; ", [$"{appCookie}={pair[(at + 1)..]}", "Path=/", .. kept, "HttpOnly", "SameSite=Lax", .. secure])));
                noStore = true;
            }
            else if (!Bare(name).StartsWith($"{ServerCookie}_", StringComparison.Ordinal))
            {
                result.Add(new("set-cookie", cookie));
            }
        }
        if (noStore)
        {
            result.RemoveAll(h => h.Key == "cache-control");
            result.Add(new("cache-control", "private, no-store"));
        }
        if (moved is not null && Location(moved, request) is { } location) result.Add(new("location", location));
        return result;
    }

    private static string? Location(string value, Uri request)
    {
        if (value.Length == 0 || value.IndexOfAny(['\\', '\r', '\n']) >= 0 || OtherScheme().IsMatch(value)) return null;
        return Uri.TryCreate(request, value, out var target) ? $"/{target.AbsolutePath.TrimStart('/')}{target.Query}{target.Fragment}" : null;
    }
}

/// <summary>Serves ZITADEL under this application's own origin in the hosted mode.</summary>
public sealed partial class ZitadelHostedProxy
{
    public const string BasePath = "/__nextgen";
    public const string WellKnownPath = "/.well-known/oauth-authorization-server/__nextgen/oauth/";
    /// <summary>Set on a request by an adapter: the address of the connecting client.</summary>
    public static readonly HttpRequestOptionsKey<string> PeerAddress = new("zitadel.auth.peer");
    private const int MaxBody = 1 << 20;

    private readonly ZitadelHostedSession _hosted;
    private readonly ZitadelServices _services;
    private readonly Uri _server;
    private readonly Uri? _app;
    private readonly string _loginPath;
    private readonly Func<HttpRequestMessage, string?>? _clientAddress;
    private readonly TimeSpan _timeout;

    public ZitadelHostedProxy(ZitadelHostedSession hosted, ZitadelServices services, string server, string? app = null,
        string? loginPath = null, Func<HttpRequestMessage, string?>? clientAddress = null, TimeSpan? timeout = null)
    {
        if (!Uri.TryCreate(server, UriKind.Absolute, out var url) || url.Scheme is not ("http" or "https")) throw ZitadelAuthException.Config("issuer");
        Uri? application = null;
        if (app is not null && (!Uri.TryCreate(app, UriKind.Absolute, out application) || application.Host.Length == 0))
            throw ZitadelAuthException.Config("redirectUrl");
        _hosted = hosted;
        _services = services;
        _server = url;
        _app = application;
        _loginPath = loginPath ?? ZitadelAuthConfig.DefaultLoginPath;
        _clientAddress = clientAddress;
        _timeout = timeout ?? TimeSpan.FromSeconds(5);
    }

    [GeneratedRegex(@"(^|/)\.{1,2}(/|$)|//|\\")]
    private static partial Regex Unclean();

    private static IEnumerable<KeyValuePair<string, IEnumerable<string>>> Headers(System.Net.Http.Headers.HttpHeaders headers, HttpContent? content)
    {
        IEnumerable<KeyValuePair<string, IEnumerable<string>>> Of(System.Net.Http.Headers.HttpHeaders h) =>
            h.NonValidated.Select(v => KeyValuePair.Create(v.Key, (IEnumerable<string>)v.Value.ToArray()));
        return content is null ? Of(headers) : Of(headers).Concat(Of(content.Headers));
    }

    public async Task<HttpResponseMessage> HandleAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        var url = request.RequestUri!;
        var (path, foreign) = Allowed(url);
        if (foreign) return ForeignIssuer();
        if (path is null) return new HttpResponseMessage(HttpStatusCode.NotFound);
        var jar = Cookies.Read(request);
        var (own, shared) = _hosted.CookieNames(request);
        var theirs = jar.GetValueOrDefault(shared);
        var probes = request.Method == HttpMethod.Get && !jar.ContainsKey(own) && IsSession(path, "/sessions/me");
        var app = _app ?? _hosted.Origin(request);
        var peer = _clientAddress?.Invoke(request) ?? (request.Options.TryGetValue(PeerAddress, out var found) ? found : null);
        var headers = new ZitadelProxyHeaders(own, app, _loginPath, peer, _hosted.TrustsForwardedHeaders, probes ? theirs : null);
        var sent = headers.Request(Headers(request.Headers, request.Content)).ToList();
        if (sent.All(h => h.Key != "authorization") && NeedsSecret(request, path, app))
            sent.Add(new("authorization", $"Bearer {_hosted.ProjectSecret.Reveal()}"));
        byte[]? body = null;
        using var timeout = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
        timeout.CancelAfter(_timeout);
        if (request.Content is not null)
        {
            try { await request.Content.LoadIntoBufferAsync(MaxBody, timeout.Token).ConfigureAwait(false); }
            catch (HttpRequestException) { return new HttpResponseMessage(HttpStatusCode.RequestEntityTooLarge); }
            catch (OperationCanceledException) when (!cancellationToken.IsCancellationRequested) { return new HttpResponseMessage(HttpStatusCode.RequestTimeout); }
            body = await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
            if (body.Length > MaxBody) return new HttpResponseMessage(HttpStatusCode.RequestEntityTooLarge);
        }
        var encoded = string.Join('/', path.Split('/').Select(s => Uri.EscapeDataString(s).Replace("%40", "@").Replace("%3A", ":")));
        try
        {
            using var forward = new HttpRequestMessage(request.Method, $"{_server.AbsoluteUri.TrimEnd('/')}{encoded}{url.Query}");
            if (body is not null) forward.Content = new ByteArrayContent(body);
            foreach (var (name, value) in sent)
                if (!forward.Headers.TryAddWithoutValidation(name, value)) forward.Content?.Headers.TryAddWithoutValidation(name, value);
            // The shared handler neither follows redirects nor keeps cookies.
            var response = await _services.Http.SendAsync(forward, timeout.Token).ConfigureAwait(false);
            return await AnswerAsync(request, path, response, headers, probes && !string.IsNullOrEmpty(theirs), timeout.Token, cancellationToken).ConfigureAwait(false);
        }
        catch (Exception error) when (!cancellationToken.IsCancellationRequested && error is HttpRequestException or OperationCanceledException or IOException or ZitadelAuthException)
        {
            return new HttpResponseMessage(HttpStatusCode.BadGateway)
            {
                Content = new StringContent("""{"title":"ZITADEL is not reachable","status":502}""", null, "application/problem+json"),
            };
        }
    }

    private async Task<HttpResponseMessage> AnswerAsync(HttpRequestMessage request, string path, HttpResponseMessage response,
        ZitadelProxyHeaders headers, bool probed, CancellationToken deadline,
        CancellationToken cancellationToken)
    {
        var signedIn = response.Headers.NonValidated.TryGetValues("set-cookie", out var cookies)
            && cookies.Any(c => ZitadelProxyHeaders.Bare(c.Split('=')[0].Trim()) == ZitadelProxyHeaders.ServerCookie);
        var @out = headers.Response(Headers(response.Headers, response.Content), request.RequestUri!).ToList();
        var (_, shared) = _hosted.CookieNames(request);
        var token = Cookies.Read(request).GetValueOrDefault(shared);
        var content = response.Content;
        void Add(string cookie)
        {
            @out.Add(new("set-cookie", cookie));
            @out.RemoveAll(h => h.Key == "cache-control");
            @out.Add(new("cache-control", "private, no-store"));
        }
        if (!string.IsNullOrEmpty(token))
        {
            var signsOut = request.Method == HttpMethod.Delete && IsSession(path, "/sessions/me");
            var signsIn = request.Method == HttpMethod.Post && IsSession(path, "/sessions/exchange") && (int)response.StatusCode < 300 && signedIn;
            if (signsOut || signsIn)
            {
                if (await _hosted.RetireAsync(token, signsOut, cancellationToken).ConfigureAwait(false)) Add(_hosted.Cookie(request, shared, "", 0));
            }
            else if (probed && response.StatusCode == HttpStatusCode.OK && !signedIn)
            {
                var text = await ZitadelServices.ReadBoundedAsync(response.Content, deadline).ConfigureAwait(false);
                content = new StringContent(text);
                content.Headers.Clear();
                if (_hosted.Copy(request, token, 200, text) is { } copied) Add(copied);
            }
        }
        var body = await content.ReadAsStreamAsync(deadline).ConfigureAwait(false);
        var answer = new HttpResponseMessage(response.StatusCode) { Content = new StreamContent(new LimitedReads(body, _timeout)) };
        foreach (var (name, value) in @out)
            if (!answer.Headers.TryAddWithoutValidation(name, value)) answer.Content.Headers.TryAddWithoutValidation(name, value);
        return answer;
    }

    /// <summary>A stream that gives up on a read that takes longer than the limit.</summary>
    private sealed class LimitedReads(Stream inner, TimeSpan limit) : Stream
    {
        public override bool CanRead => true;
        public override bool CanSeek => false;
        public override bool CanWrite => false;
        public override long Length => throw new NotSupportedException();
        public override long Position { get => throw new NotSupportedException(); set => throw new NotSupportedException(); }

        public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken cancellationToken = default)
        {
            using var source = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
            source.CancelAfter(limit);
            return await inner.ReadAsync(buffer, source.Token).ConfigureAwait(false);
        }

        public override Task<int> ReadAsync(byte[] buffer, int offset, int count, CancellationToken cancellationToken) =>
            ReadAsync(buffer.AsMemory(offset, count), cancellationToken).AsTask();

        public override int Read(byte[] buffer, int offset, int count) => ReadAsync(buffer, offset, count, CancellationToken.None).GetAwaiter().GetResult();

        public override void Flush() { }
        public override long Seek(long offset, SeekOrigin origin) => throw new NotSupportedException();
        public override void SetLength(long value) => throw new NotSupportedException();
        public override void Write(byte[] buffer, int offset, int count) => throw new NotSupportedException();

        protected override void Dispose(bool disposing)
        {
            if (disposing) inner.Dispose();
            base.Dispose(disposing);
        }
    }

    private static HttpResponseMessage ForeignIssuer()
    {
        var response = new HttpResponseMessage(HttpStatusCode.NotFound)
        {
            Content = new StringContent("""{"error":"invalid_request","error_description":"no authorization server at this issuer"}""", null, "application/json"),
        };
        response.Headers.TryAddWithoutValidation("cache-control", "no-store");
        return response;
    }

    private bool IsSession(string path, string operation)
    {
        var rest = path.StartsWith("/api/v1", StringComparison.Ordinal) ? path["/api/v1".Length..] : path;
        return rest == $"/projects/{_hosted.ProjectId}{operation}";
    }

    /// <summary>The project secret is added only to the exchange that this application's own page makes.</summary>
    private bool NeedsSecret(HttpRequestMessage request, string path, Uri app)
    {
        if (request.Method != HttpMethod.Post || !IsSession(path, "/sessions/exchange")) return false;
        if (Messages.Header(request, "sec-fetch-site") is { } site) return site == "same-origin";
        var origin = Messages.Header(request, "origin");
        return origin is null || (Uri.TryCreate(origin, UriKind.Absolute, out var from) && from.Authority.ToLowerInvariant() == app.Authority);
    }

    /// <summary>The path as it was sent: Uri decodes some escapes, which would hide them from the checks.</summary>
    private static string RawPath(Uri url)
    {
        var text = url.OriginalString;
        var authority = text.IndexOf("://", StringComparison.Ordinal);
        if (authority < 0) return url.AbsolutePath;
        var start = text.IndexOfAny(['/', '?', '#'], authority + 3);
        if (start < 0 || text[start] != '/') return "/";
        var end = text.IndexOfAny(['?', '#'], start);
        return end < 0 ? text[start..] : text[start..end];
    }

    [GeneratedRegex("%(?![0-9A-Fa-f]{2})")]
    private static partial Regex LoneEscape();

    [GeneratedRegex("(?:%[0-9A-Fa-f]{2})+")]
    private static partial Regex EscapeRun();

    /// <summary>True when every escape is a hex pair and the escaped bytes are UTF-8, as the answer of Node is.</summary>
    private static bool WellEscaped(string raw)
    {
        if (LoneEscape().IsMatch(raw)) return false;
        foreach (Match run in EscapeRun().Matches(raw))
        {
            try { new UTF8Encoding(false, true).GetString(Convert.FromHexString(run.Value.Replace("%", ""))); }
            catch (DecoderFallbackException) { return false; }
        }
        return true;
    }

    private (string? Path, bool Foreign) Allowed(Uri url)
    {
        var raw = RawPath(url);
        if (!WellEscaped(raw)) return (null, false);
        var path = Uri.UnescapeDataString(raw);
        var clean = !raw.Contains("%2f", StringComparison.OrdinalIgnoreCase) && !Unclean().IsMatch(path);
        var own = $"/oauth/{_hosted.ProjectId}";
        if (path.StartsWith(WellKnownPath, StringComparison.Ordinal))
            return clean && path[WellKnownPath.Length..] == _hosted.ProjectId.Value
                ? ($"/.well-known/oauth-authorization-server{own}", false) : (null, true);
        if (!path.StartsWith($"{BasePath}/", StringComparison.Ordinal) || !raw.StartsWith($"{BasePath}/", StringComparison.Ordinal)) return (null, false);
        var rest = path[BasePath.Length..];
        var head = raw[(BasePath.Length + 1)..].Split('/')[0];
        var read = Uri.UnescapeDataString(head);
        if (read != head && read.ToLowerInvariant() is "oauth" or ".well-known") return (null, true);
        var issuer = rest;
        foreach (var prefix in new[] { "/.well-known/oauth-authorization-server", "/.well-known/openid-configuration" })
            if (issuer.StartsWith(prefix, StringComparison.Ordinal)) { issuer = issuer[prefix.Length..]; break; }
        if (issuer == "/oauth" || issuer.StartsWith("/oauth/", StringComparison.Ordinal))
            return clean && (issuer == own || issuer.StartsWith(own + "/", StringComparison.Ordinal)) ? (rest, false) : (null, true);
        return (clean && (rest.StartsWith("/api/v1/", StringComparison.Ordinal) || rest.StartsWith("/idp/", StringComparison.Ordinal)) ? rest : null, false);
    }
}
