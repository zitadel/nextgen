using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using Org.BouncyCastle.Crypto.Parameters;
using Org.BouncyCastle.Crypto.Signers;
using Org.BouncyCastle.Security;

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

    public static ZitadelFixedClock Clock(long seconds) => new(DateTimeOffset.FromUnixTimeSeconds(seconds));

    /// <summary>One theory row for each entry of a list.</summary>
    public static TheoryData<int, string> Rows(JsonArray list)
    {
        var data = new TheoryData<int, string>();
        for (var index = 0; index < list.Count; index++)
            data.Add(index, list[index] is JsonObject o && o["name"] is JsonValue name ? name.ToString() : $"case {index}");
        return data;
    }

    public static string Text(this JsonNode? node) => node!.GetValue<string>();

    public static List<string> Texts(this JsonNode? node) => [.. node!.AsArray().Select(v => v.Text())];

    public static JsonElement Element(this JsonNode? node)
    {
        using var document = JsonDocument.Parse(node?.ToJsonString() ?? "null");
        return document.RootElement.Clone();
    }
}

/// <summary>EdDSA as a user plugs it in: the verifier.</summary>
internal sealed class Ed25519Algorithm : IZitadelAlgorithm
{
    public string Name => "EdDSA";

    public bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature)
    {
        if (key.Algorithm != Name || key.Jwk["kty"]?.ToString() != "OKP" || key.Jwk["crv"]?.ToString() != "Ed25519"
            || key.Jwk.ContainsKey("d") || signature.Length != 64) return false;
        var x = new byte[32];
        if (!System.Buffers.Text.Base64Url.TryDecodeFromChars(key.Jwk["x"]?.ToString(), x, out var length) || length != 32) return false;
        var verifier = new Ed25519Signer();
        verifier.Init(false, new Ed25519PublicKeyParameters(x));
        verifier.BlockUpdate(data, 0, data.Length);
        return verifier.VerifySignature(signature);
    }
}

/// <summary>EdDSA as a user plugs it in: the signer, with a new key.</summary>
internal sealed class Ed25519KeySigner : IZitadelSigner
{
    private readonly Ed25519PrivateKeyParameters _key = new(new SecureRandom());

    public ValueTask<byte[]> SignAsync(byte[] data, CancellationToken cancellationToken = default)
    {
        var signer = new Ed25519Signer();
        signer.Init(true, _key);
        signer.BlockUpdate(data, 0, data.Length);
        return new(signer.GenerateSignature());
    }

    public ZitadelPublicKey PublicKey() => new(new JsonObject
    {
        ["kty"] = "OKP",
        ["crv"] = "Ed25519",
        ["x"] = System.Buffers.Text.Base64Url.EncodeToString(_key.GeneratePublicKey().GetEncoded()),
        ["alg"] = "EdDSA",
    }, "EdDSA");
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

/// <summary>A cache that keeps what was written.</summary>
internal sealed class RecordingCache : IZitadelCache
{
    private readonly ZitadelMemoryCache _inner = new(clock: new ZitadelFixedClock());
    public List<(string Key, string Value)> Puts { get; } = [];
    public bool Full { get; init; }
    public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => _inner.GetAsync(key, cancellationToken);
    public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
    {
        if (Full) throw new InvalidOperationException("full");
        Puts.Add((key, value));
        return _inner.PutAsync(key, value, life, cancellationToken);
    }
    public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
        _inner.AddIfAbsentAsync(key, life, cancellationToken);
}

/// <summary>A handler that answers with a function.</summary>
internal sealed class Stub(Func<HttpRequestMessage, Task<HttpResponseMessage>> answer) : HttpMessageHandler
{
    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken) => answer(request);

    public static HttpResponseMessage Json(string body, int status = 200) => new((System.Net.HttpStatusCode)status)
    {
        Content = new StringContent(body, System.Text.Encoding.UTF8, "application/json"),
    };
}
