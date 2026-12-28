using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class KeysetTest
{
    private static readonly IZitadelSigner Signer = ZitadelFakes.Signer();

    private static string Keys(string kid)
    {
        var jwk = Signer.PublicKey().Jwk.DeepClone().AsObject();
        jwk["kid"] = kid;
        return new JsonObject { ["keys"] = new JsonArray(jwk) }.ToJsonString();
    }

    private sealed class Server
    {
        public int Requests;
        public Queue<int> Statuses = new();
        public int Status = 200;
        public string Body = Keys("key-1");
        public ZitadelFixedClock Clock = new();
        public ZitadelServices Services;

        public Server() => Services = new(new Stub(_ =>
        {
            Requests++;
            return Task.FromResult(Stub.Json(Body, Statuses.TryDequeue(out var status) ? status : Status));
        }), Clock);

        public ZitadelKeySet Set(string address = "https://a.example/keys") => new(address, Services);
    }

    [Fact]
    public async Task FixedKeySet()
    {
        var set = ZitadelKeySet.Fixed([Signer.PublicKey()]);
        var jwt = new ZitadelJwt();
        var token = await jwt.SignAsync(new() { ["exp"] = DateTimeOffset.UtcNow.ToUnixTimeSeconds() + 10 }, Signer, cancellationToken: TestContext.Current.CancellationToken);
        await jwt.VerifyAsync(token, set.KeysAsync);
        await Support.CodeAsync("token_invalid", () => jwt.VerifyAsync(token, _ => new([Signer.PublicKey() with { Algorithm = "RS256" }])));
    }

    [Fact]
    public async Task KeySetCachesAndLimitsRequests()
    {
        var server = new Server();
        var set = server.Set();
        await set.KeysAsync("key-1");
        await set.KeysAsync("key-1");
        await set.KeysAsync("other");
        Assert.Equal(1, server.Requests);
        server.Clock.Advance(TimeSpan.FromSeconds(29));
        await set.KeysAsync("other");
        Assert.Equal(1, server.Requests);
        server.Clock.Advance(TimeSpan.FromSeconds(2));
        await set.KeysAsync("other");
        Assert.Equal(2, server.Requests);
        foreach (var (seconds, reads) in new[] { (599, 1), (601, 2) })
        {
            var aging = new Server();
            var known = aging.Set();
            await known.KeysAsync("key-1");
            aging.Clock.Advance(TimeSpan.FromSeconds(seconds));
            await known.KeysAsync("key-1");
            for (var wait = 0; wait < 100 && aging.Requests < reads; wait++) await Task.Delay(10, TestContext.Current.CancellationToken);
            Assert.Equal(reads, aging.Requests);
        }
    }

    [Fact]
    public async Task KeySetFetchesARotatedKeyAfterTheSharedCache()
    {
        var server = new Server();
        await server.Set().KeysAsync("key-1");
        await server.Set().KeysAsync("key-1");
        Assert.Equal(1, server.Requests);
        server.Body = Keys("new");
        var second = server.Set();
        await second.KeysAsync("key-1");
        Assert.Equal(["new"], (await second.KeysAsync("new")).Select(k => k.KeyId!.Value.Value));
    }

    private sealed class SlowCache(string stored, Task released) : IZitadelCache
    {
        public async ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default)
        {
            await released;
            return stored;
        }

        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;

        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => new(true);

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
            new(ZitadelAddOutcome.Added);
    }

    [Fact]
    public async Task ReadsTheServerForAKeyThatTheSharedCacheDoesNotHave()
    {
        var released = new TaskCompletionSource();
        var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(Keys("2")))),
            cache: new SlowCache(Keys("1"), released.Task));
        var set = new ZitadelKeySet("https://a.example/keys", services);
        var first = set.KeysAsync("1").AsTask();
        var second = set.KeysAsync("2").AsTask();
        released.SetResult();
        await first;
        Assert.Equal(["2"], (await second).Select(k => k.KeyId!.Value.Value));
    }

    [Fact]
    public async Task ReadsAKeySetThatStartsWithAByteOrderMark()
    {
        var server = new Server { Body = "\uFEFF" + Keys("key-1") };
        Assert.Single(await server.Set().KeysAsync("key-1"));
    }

    [Fact]
    public async Task LeavesOutAKeyWithAnOddAlgorithm()
    {
        var jwk = Signer.PublicKey().Jwk.DeepClone().AsObject();
        jwk["alg"] = 5;
        var server = new Server { Body = new JsonObject { ["keys"] = new JsonArray(jwk) }.ToJsonString() };
        await Support.CodeAsync("server_unavailable", async () => await server.Set().KeysAsync());
    }

    private static string[] Unusable()
    {
        var jwk = Signer.PublicKey().Jwk.DeepClone().AsObject();
        jwk["use"] = "enc";
        return ["""{"keys":[]}""", "{}", new JsonObject { ["keys"] = new JsonArray(jwk, new JsonObject { ["kty"] = "new" }) }.ToJsonString(),
            new JsonObject { ["keys"] = new JsonArray(WithOps("no", "sign")) }.ToJsonString()];
    }

    private static JsonObject WithOps(string kid, string? operation)
    {
        var jwk = Signer.PublicKey().Jwk.DeepClone().AsObject();
        jwk.Remove("key_ops");
        jwk["kid"] = kid;
        if (operation is not null) jwk["key_ops"] = new JsonArray(operation);
        return jwk;
    }

    [Fact]
    public async Task SkipsAKeyWhoseKeyOpsLacksVerify()
    {
        var keys = new JsonArray(WithOps("no", "sign"), WithOps("yes", "verify"), WithOps("plain", null));
        var server = new Server { Body = new JsonObject { ["keys"] = keys }.ToJsonString() };
        Assert.Equal(["yes", "plain"], (await server.Set().KeysAsync()).Select(k => k.KeyId!.Value.Value));
    }

    private const string CacheKey = "zitadel:keys:https://a.example/keys";

    [Fact]
    public async Task KeepsTheKeysForAnAnswerWithoutAUsableKey()
    {
        var cancellation = TestContext.Current.CancellationToken;
        foreach (var body in Unusable())
        {
            var server = new Server();
            var set = server.Set();
            await set.KeysAsync("key-1");
            var stored = await server.Services.Cache.GetAsync(CacheKey, cancellation);
            server.Body = body;
            server.Clock.Advance(TimeSpan.FromSeconds(31));
            await Support.CodeAsync("server_unavailable", async () => await set.KeysAsync("new"));
            await Support.CodeAsync("server_unavailable", async () => await set.KeysAsync("new"));
            Assert.Single(await set.KeysAsync("key-1"));
            Assert.Equal(stored, await server.Services.Cache.GetAsync(CacheKey, cancellation));
            Assert.Equal(2, server.Requests);
        }
    }

    [Fact]
    public async Task FailsTheFirstLoadWithoutAUsableKey()
    {
        foreach (var body in Unusable())
        {
            var server = new Server { Body = body };
            await Support.CodeAsync("server_unavailable", async () => await server.Set().KeysAsync());
            Assert.Null(await server.Services.Cache.GetAsync(CacheKey, TestContext.Current.CancellationToken));
        }
    }

    [Fact]
    public async Task ReadsTheServerWhenTheCacheHoldsNoUsableKey()
    {
        foreach (var body in Unusable())
        {
            var server = new Server();
            await server.Services.Cache.PutAsync(CacheKey, body, TimeSpan.FromMinutes(1), TestContext.Current.CancellationToken);
            Assert.Single(await server.Set().KeysAsync());
            Assert.Equal(1, server.Requests);
        }
    }

    [Fact]
    public async Task UsesKeysFor24HoursAfterTheirFetch()
    {
        var server = new Server();
        var first = server.Set();
        await first.KeysAsync("key-1");
        server.Status = 500;
        server.Clock.Advance(TimeSpan.FromHours(23));
        var second = server.Set();
        Assert.Single(await second.KeysAsync("key-1"));
        server.Clock.Advance(TimeSpan.FromSeconds(3599));
        Assert.Single(await first.KeysAsync("key-1"));
        server.Clock.Advance(TimeSpan.FromSeconds(2));
        await Support.CodeAsync("server_unavailable", async () => await first.KeysAsync("key-1"));
        await Support.CodeAsync("server_unavailable", async () => await second.KeysAsync("key-1"));
    }

    [Fact]
    public async Task KeySetLoad()
    {
        var down = new ZitadelServices(new Stub(_ => throw new HttpRequestException("offline")));
        await Support.CodeAsync("server_unavailable", async () => await new ZitadelKeySet("https://unreachable.example/keys", down).KeysAsync());
    }

    [Fact]
    public async Task KeySetUnavailable()
    {
        var server = new Server();
        var jwk = Signer.PublicKey().Jwk.DeepClone().AsObject();
        jwk["alg"] = "ES256";
        server.Body = new JsonObject { ["keys"] = new JsonArray(null, jwk) }.ToJsonString();
        Assert.Single(await server.Set().KeysAsync());

        var failing = new Server { Status = 500 };
        await Support.CodeAsync("server_unavailable", async () => await failing.Set().KeysAsync());

        var once = new Server();
        once.Statuses.Enqueue(500);
        var again = once.Set("https://b.example/keys");
        await Support.CodeAsync("server_unavailable", async () => await again.KeysAsync());
        Assert.Single(await again.KeysAsync());

        var later = new Server();
        var set = later.Set();
        await set.KeysAsync("key-1");
        later.Clock.Advance(TimeSpan.FromSeconds(31));
        later.Status = 500;
        await Support.CodeAsync("server_unavailable", async () => await set.KeysAsync("new"));
        await Support.CodeAsync("server_unavailable", async () => await set.KeysAsync("new"));
        Assert.Single(await set.KeysAsync("key-1"));
        Assert.Equal(2, later.Requests);
    }

    private sealed class FailingCache : IZitadelCache
    {
        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
            throw new InvalidOperationException("down");
    }

    [Fact]
    public async Task KeySetLoadWithAFailingCache()
    {
        var server = new Server();
        var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(server.Body))), cache: new FailingCache());
        Assert.NotEmpty(await new ZitadelKeySet("https://a.example/keys", services).KeysAsync("key-1"));
    }
}
