using System.Net;
using System.Text;

namespace Zitadel.Auth.Tests;

/// <summary>What the tests of several modules use.</summary>
internal static class Support
{
    public const string App = "https://app.example.com";

    public static HttpRequestMessage Request(string url, HttpMethod? method = null, params (string Name, string Value)[] headers)
    {
        var request = new HttpRequestMessage(method ?? HttpMethod.Get, url.StartsWith('/') ? App + url : url);
        foreach (var (name, value) in headers) request.Headers.TryAddWithoutValidation(name, value);
        return request;
    }

    public static HttpRequestMessage Get(string url, params (string, string)[] headers) => Request(url, null, headers);

    public static string Head(this HttpResponseMessage response, string name) =>
        response.Headers.TryGetValues(name, out var values) ? string.Join(", ", values) : "";

    public static List<string> SetCookies(this HttpResponseMessage response) =>
        response.Headers.TryGetValues("set-cookie", out var values) ? [.. values] : [];

    public static string CookieHeader(IEnumerable<string> cookies) => string.Join("; ", cookies.Select(c => c.Split(';')[0]));

    public static ZitadelAuthException Code(string code, Action action)
    {
        var error = Assert.Throws<ZitadelAuthException>(action);
        Assert.Equal(code, error.Code);
        return error;
    }

    public static async Task<ZitadelAuthException> CodeAsync(string code, Func<Task> action)
    {
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(action);
        Assert.Equal(code, error.Code);
        return error;
    }

    public static void Field(string field, Func<object?> action) => Assert.Equal(field, Code("config_invalid", () => action()).Field);
}

/// <summary>An application with a protected page, and a browser with a jar.</summary>
internal sealed class Browser
{
    private readonly Dictionary<string, string> _jar = [];
    private readonly HttpMessageInvoker _issuer;
    private readonly ZitadelRouteHandler _routes;

    public Browser()
    {
        Auth = new(Issuer.Config(), Issuer.Options());
        _routes = Auth.Routes();
        _issuer = new(Issuer, false);
    }

    public ZitadelFakeIssuer Issuer { get; } = new();
    public ZitadelAuth Auth { get; }

    public async Task<HttpResponseMessage> SendAsync(string url, HttpMethod? method = null, HttpContent? content = null,
        params (string, string)[] headers)
    {
        var request = Support.Request(url, method, headers);
        request.Content = content;
        request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", _jar.Select(c => $"{c.Key}={c.Value}")));
        HttpResponseMessage response;
        if (request.RequestUri!.GetLeftPart(UriPartial.Authority) == Issuer.Issuer)
        {
            response = await _issuer.SendAsync(request, default);
        }
        else if (request.RequestUri.AbsolutePath == "/orders")
        {
            var result = await Auth.Guards.Login().DecideAsync(request);
            response = result is ZitadelProceed proceed
                ? new HttpResponseMessage { Content = new StringContent($"orders of {proceed.Session!.UserId}") }
                : Guarding.Response(result, request);
        }
        else
        {
            response = await _routes.HandleAsync(request);
        }
        foreach (var line in response.SetCookies())
        {
            var pair = line.Split(';')[0].Split('=', 2);
            if (line.Contains("Max-Age=0", StringComparison.OrdinalIgnoreCase)) _jar.Remove(pair[0]);
            else _jar[pair[0]] = pair[1];
        }
        return response;
    }

    public async Task<HttpResponseMessage> FollowAsync(string url)
    {
        var response = await SendAsync(url);
        while (response.Headers.Location is { } next) response = await SendAsync(new Uri(new Uri(Support.App), next).AbsoluteUri);
        return response;
    }

    public Task<HttpResponseMessage> LogOutAsync() => SendAsync("/auth/logout", HttpMethod.Post,
        new StringContent("return_to=%2Fbye", Encoding.UTF8, "application/x-www-form-urlencoded"));
}

/// <summary>A server of the hosted mode that signs ada in until the session ends.</summary>
internal sealed class HostedApp
{
    private bool _ended;

    public HostedApp()
    {
        var config = ZitadelAuthConfig.FromEnv(new Dictionary<string, string?>
        {
            ["ZITADEL_URL"] = "https://id.example.com",
            ["ZITADEL_PROJECT_ID"] = "abc",
            ["ZITADEL_PROJECT_SECRET"] = "s",
        });
        Auth = new(config, new() { Http = new Stub(r => Task.FromResult(Answer(r))) });
    }

    public ZitadelAuth Auth { get; }

    private HttpResponseMessage Answer(HttpRequestMessage request)
    {
        var cookie = request.Headers.NonValidated.TryGetValues("cookie", out var found) ? string.Join("", found) : "";
        if (_ended || cookie != "__Host-zitadel_session=tok") return new(HttpStatusCode.Unauthorized);
        if (request.Method == HttpMethod.Delete)
        {
            _ended = request.Headers.TryGetValues("x-zitadel-csrf", out var csrf) && csrf.Single() == "c";
            return new(HttpStatusCode.NoContent);
        }
        return request.RequestUri!.AbsolutePath.EndsWith("/csrf", StringComparison.Ordinal)
            ? Stub.Json("""{"csrf_token":"c"}""")
            : Stub.Json("""{"session_id":"s","project_id":"abc","user_id":"ada"}""");
    }

    public static HttpRequestMessage Request(string path, string cookie = "tok", HttpMethod? method = null) =>
        Support.Request(path, method, ("cookie", $"__Host-zitadel_session_abc={cookie}"), ("sec-fetch-site", "same-origin"));

    public async Task<HttpResponseMessage> SendAsync(string path, string cookie = "tok", HttpMethod? method = null)
    {
        var request = Request(path, cookie, method);
        if (path != "/orders") return await Auth.Routes().HandleAsync(request);
        var result = await Auth.Guards.Login().DecideAsync(request);
        if (result is not ZitadelProceed proceed) return Guarding.Response(result, request);
        var profile = await Auth.Me(proceed.Session)!.ProfileAsync();
        return new HttpResponseMessage { Content = new StringContent(profile.GetRawText()) };
    }
}
