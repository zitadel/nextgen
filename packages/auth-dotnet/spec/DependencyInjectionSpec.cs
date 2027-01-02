using Microsoft.AspNetCore.Builder;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class DependencyInjectionSpec
{
    private sealed class Cache : IZitadelCache
    {
        private readonly ZitadelMemoryCache _inner = new();
        public int Reads;

        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default)
        {
            Interlocked.Increment(ref Reads);
            return _inner.GetAsync(key, cancellationToken);
        }

        public int Writes;

        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
        {
            Interlocked.Increment(ref Writes);
            return _inner.PutAsync(key, value, life, cancellationToken);
        }

        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
            _inner.AddIfAbsentAsync(key, life, cancellationToken);

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
            _inner.AddWithinLimitAsync(key, life, quota, cancellationToken);
    }

    private sealed class Refusing : IZitadelLoginHook
    {
        public Task<ZitadelUserSession> AfterLoginAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
            throw new ZitadelAuthException("login_refused");
    }

    private sealed class Closed : IZitadelGuard
    {
        public string Name => "closed";
        public Task<ZitadelGuardResult> DecideAsync(HttpRequestMessage request, ZitadelGuardContext? context = null, CancellationToken cancellationToken = default) =>
            Task.FromResult<ZitadelGuardResult>(new ZitadelRefuse(418, ZitadelErrorCode.PermissionMissing, []));
    }

    private sealed class Hook(List<string> seen) : IZitadelLoginHook
    {
        public Task<ZitadelUserSession> AfterLoginAsync(ZitadelUserSession session, CancellationToken cancellationToken = default)
        {
            seen.Add(session.UserId.Value);
            return Task.FromResult(session);
        }
    }

    [Fact]
    public async Task UsesTheCacheAndTheLoginHookOfTheApplication()
    {
        var seen = new List<string>();
        var cache = new Cache();
        await using var app = await App.StartAsync(options: new() { Cache = cache, LoginHooks = [new Hook(seen)] }, map: Protect);
        await app.GetAsync("/orders");
        Assert.Contains("ada", seen);
        Assert.NotEqual(0, cache.Writes);
    }

    [Fact]
    public async Task EndsALoginThatTheHookRefuses()
    {
        await using var app = await App.StartAsync(options: new() { LoginHooks = [new Refusing()] }, map: Protect);
        var (response, _) = await app.GetAsync("/orders");
        Assert.Equal(HttpStatusCode.Forbidden, response.StatusCode);
        Assert.DoesNotContain("zitadel-session=", app.Cookies());
    }

    [Fact]
    public async Task TheLoginHookOfTheApplicationSeesTheUser()
    {
        var seen = new List<string>();
        await using var app = await App.StartAsync(options: new() { LoginHooks = [new Hook(seen)] }, map: Protect);
        await app.GetAsync("/orders");
        Assert.Equal("ada", Assert.Single(seen));
    }

    [Fact]
    public async Task TheCacheOfTheApplicationIsUsed()
    {
        var cache = new Cache();
        await using var app = await App.StartAsync(options: new() { Cache = cache });
        await app.Auth.ReadyAsync();
        Assert.NotEqual(0, cache.Reads);
    }

    [Fact]
    public async Task AGuardOfTheApplicationWorksLikeABuiltInOne()
    {
        await using var app = await App.StartAsync(map: (web, _, _) => web.MapGet("/closed", Whoami).RequireZitadel(new Closed()));
        Assert.Equal(418, (int)(await app.GetAsync("/closed")).Response.StatusCode);
    }

    [Fact]
    public async Task AServiceTokenSourceIsBuiltFromItsParts()
    {
        await using var app = await App.StartAsync();
        var services = new ZitadelServices();
        var discovery = new ZitadelDiscovery(services);
        var issuer = app.Auth.Issuer;
        var clientId = ZitadelClientId.From("test-client");
        var client = new ZitadelTokenClient(token => discovery.DiscoverAsync(issuer, token),
            new ZitadelSecretCredential(clientId, ZitadelSecret.From("test-client-secret")), services, clientId);
        var source = new ZitadelTokens(client, services, "test-client").Service();
        Assert.NotEmpty((await source.TokenAsync()).Reveal());
    }
}
