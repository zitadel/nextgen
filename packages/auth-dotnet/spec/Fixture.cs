using System.Net.Sockets;
using System.Text.Json.Nodes;
using DotNet.Testcontainers.Builders;
using DotNet.Testcontainers.Containers;
using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Microsoft.AspNetCore.Hosting;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Logging;
using Zitadel.Auth.Spec;

[assembly: AssemblyFixture(typeof(MockServer))]

namespace Zitadel.Auth.Spec;

/// <summary>The mock OAuth 2 server of the whole run.</summary>
public sealed class MockServer : IAsyncLifetime
{
    private const string Image = "ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5";
    private IContainer? _container;

    public static string Address { get; private set; } = "";

    public async ValueTask InitializeAsync()
    {
        var config = Path.Combine(AppContext.BaseDirectory, "navikt", "config.json");
        _container = new ContainerBuilder(Image)
            .WithPortBinding(8080, true)
            .WithEnvironment("JSON_CONFIG_PATH", "/config.json")
            .WithResourceMapping(new FileInfo(config), new FileInfo("/config.json"))
            .WithWaitStrategy(Wait.ForUnixContainer().UntilHttpRequestIsSucceeded(r => r.ForPort(8080).ForPath("/zitadel/.well-known/openid-configuration")))
            .Build();
        await _container.StartAsync();
        Address = $"http://{_container.Hostname}:{_container.GetMappedPublicPort(8080)}";
    }

    public async ValueTask DisposeAsync()
    {
        if (_container is not null) await _container.DisposeAsync();
    }
}

/// <summary>Stands between the application and the server: counts renewals, refuses, or is down.</summary>
public sealed class Faults() : DelegatingHandler(new SocketsHttpHandler { AllowAutoRedirect = false, UseCookies = false })
{
    public int Renewals;
    public int Calls;
    public int Discoveries;
    public int Revocations;
    public int Tokens;
    public HttpStatusCode? RevokeAnswer;
    public volatile bool Refuse, Down;
    public string Code = "invalid_grant";

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        Interlocked.Increment(ref Calls);
        if (request.RequestUri!.AbsolutePath.EndsWith("/.well-known/openid-configuration", StringComparison.Ordinal)) Interlocked.Increment(ref Discoveries);
        if (Down) throw new HttpRequestException("the server is down");
        if (request.Method == HttpMethod.Post && request.RequestUri!.AbsolutePath.EndsWith("/revoke", StringComparison.Ordinal))
        {
            Interlocked.Increment(ref Revocations);
            if (RevokeAnswer is { } answer)
                return new HttpResponseMessage(answer)
                {
                    RequestMessage = request,
                    Content = new StringContent("{\"error\":\"unsupported_token_type\"}", System.Text.Encoding.UTF8, "application/json"),
                };
        }
        if (request.Method == HttpMethod.Post && request.RequestUri!.AbsolutePath.EndsWith("/token", StringComparison.Ordinal))
        {
            Interlocked.Increment(ref Tokens);
            var body = await request.Content!.ReadAsStringAsync(cancellationToken);
            if (body.Contains("grant_type=refresh_token")) Interlocked.Increment(ref Renewals);
            if (Refuse)
                return new HttpResponseMessage(HttpStatusCode.BadRequest)
                {
                    RequestMessage = request,
                    Content = new StringContent($"{{\"error\":\"{Code}\"}}", System.Text.Encoding.UTF8, "application/json"),
                };
        }
        return await base.SendAsync(request, cancellationToken);
    }
}

/// <summary>An application that logs in at one issuer of the mock server, on a real port.</summary>
public sealed class App : IAsyncDisposable
{
    public const string Api = "https://orders.example.com";
    public const string Seal = "0123456789abcdef0123456789abcdef";

    private readonly WebApplication _web;

    private App(WebApplication web, ZitadelAuth auth, string url)
    {
        _web = web;
        Auth = auth;
        Url = url;
        Browser = new HttpClient(new SocketsHttpHandler { CookieContainer = Jar, MaxAutomaticRedirections = 20 });
        Stay = new HttpClient(new SocketsHttpHandler { CookieContainer = Jar, AllowAutoRedirect = false });
        Browser.DefaultRequestHeaders.Accept.ParseAdd("text/html");
        Stay.DefaultRequestHeaders.Accept.ParseAdd("text/html");
    }

    public ZitadelAuth Auth { get; }
    public string Url { get; }
    public CookieContainer Jar { get; } = new();
    public HttpClient Browser { get; }
    public HttpClient Stay { get; }

    public static ZitadelLifetime Lifetime { get; } = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));

    public static ZitadelStoredSession Stored()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(Seal)]);
        return new(sealer, new(TimeSpan.FromHours(1), TimeSpan.FromHours(2)), new ZitadelMemoryStore(), secure: false);
    }

    private static int FreePort()
    {
        var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = ((IPEndPoint)listener.LocalEndpoint).Port;
        listener.Stop();
        return port;
    }

    public static async Task<App> StartAsync(string issuer = "zitadel", ZitadelAuthOptions? options = null,
        Action<WebApplication, ZitadelAuth, string>? map = null, Action<WebApplication, ZitadelAuth, string>? before = null,
        Action<IServiceCollection>? services = null)
    {
        var url = $"http://127.0.0.1:{FreePort()}";
        var auth = new ZitadelAuth(new ZitadelAuthConfig
        {
            Issuer = $"{MockServer.Address}/{issuer}",
            ClientId = "test-client",
            ClientSecret = ZitadelSecret.From("test-client-secret"),
            RedirectUrl = $"{url}/auth/callback",
            Secrets = [ZitadelSecret.From(Seal)],
            Lifetime = Lifetime,
        }, options);
        var builder = WebApplication.CreateBuilder();
        builder.Logging.ClearProviders();
        builder.WebHost.UseUrls(url);
        builder.Services.AddZitadelAuth(auth);
        services?.Invoke(builder.Services);
        var web = builder.Build();
        before?.Invoke(web, auth, url);
        web.UseZitadel();
        map?.Invoke(web, auth, url);
        await web.StartAsync();
        return new App(web, auth, url);
    }

    public async Task<(HttpResponseMessage Response, string Body)> GetAsync(string path, HttpClient? with = null)
    {
        var response = await (with ?? Browser).GetAsync(path.StartsWith("http", StringComparison.Ordinal) ? path : Url + path);
        return (response, await response.Content.ReadAsStringAsync());
    }

    /// <summary>Calls the application with these cookies and follows no redirect.</summary>
    public async Task<HttpResponseMessage> SendAsync(HttpMethod method, string path, string? cookies = null)
    {
        using var client = new HttpClient(new SocketsHttpHandler { AllowAutoRedirect = false, UseCookies = false });
        using var request = new HttpRequestMessage(method, Url + path);
        request.Headers.TryAddWithoutValidation("accept", "text/html");
        if (cookies is not null) request.Headers.TryAddWithoutValidation("cookie", cookies);
        return await client.SendAsync(request);
    }

    /// <summary>The cookies that the browser holds for the application.</summary>
    public string Cookies() => Jar.GetCookieHeader(new Uri(Url + "/auth/callback"));

    /// <summary>Follows a login up to the address that leads back to the application.</summary>
    public async Task<Uri> CallbackAsync(string path)
    {
        var (first, _) = await GetAsync(path, Stay);
        var atServer = await Stay.GetAsync(first.Headers.Location);
        var to = atServer.Headers.Location!;
        Assert.Equal("/auth/callback", to.AbsolutePath);
        return to;
    }

    public async ValueTask DisposeAsync()
    {
        Browser.Dispose();
        Stay.Dispose();
        using var limit = new CancellationTokenSource(TimeSpan.FromSeconds(2));
        await _web.StopAsync(limit.Token);
        await _web.DisposeAsync();
    }
}

public static class Spec
{
    /// <summary>Answers with the user of the session and their access token.</summary>
    public static IResult Whoami(HttpContext context)
    {
        var session = context.GetZitadelSession()!;
        context.Response.Headers["X-Token"] = session.AccessToken().Reveal();
        return Results.Text(session.UserId.Value);
    }

    /// <summary>The page of the user behind a login at /orders.</summary>
    public static void Protect(WebApplication web, ZitadelAuth auth, string url) =>
        web.MapGet("/orders", Whoami).RequireZitadel(auth.Guards.Login());

    public static ValueTask<ZitadelAccessToken> ServiceToken(App app) =>
        app.Auth.Tokens.Service(resource: ZitadelResourceUrl.From(App.Api)).TokenAsync();

    public static string Token(HttpResponseMessage response) =>
        response.Headers.TryGetValues("X-Token", out var values) ? values.First() : "";

    public static async Task<ZitadelAuthException> Throws(string code, Func<Task> work)
    {
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(work);
        Assert.Equal(code, error.Code);
        return error;
    }
}
