using System.Net;

namespace Zitadel.Auth.Tests;

public class PortTest
{
    [Fact]
    public async Task DefaultClientAsksForHttp2AndAcceptsOlderVersions()
    {
        HttpRequestMessage? seen = null;
        using var invoker = new HttpMessageInvoker(new Http2Negotiation(new Stub(request =>
        {
            seen = request;
            return Task.FromResult(new HttpResponseMessage());
        })));
        using var request = Support.Get("https://issuer.example/token");
        await invoker.SendAsync(request, TestContext.Current.CancellationToken);
        Assert.Equal(HttpVersion.Version20, seen!.Version);
        Assert.Equal(HttpVersionPolicy.RequestVersionOrLower, seen.VersionPolicy);
    }

    private static readonly TimeSpan Ten = TimeSpan.FromSeconds(10);
    private static readonly TimeSpan Five = TimeSpan.FromSeconds(5);

    private static (ZitadelMemoryCache Cache, ZitadelFixedClock Clock) Setup(int max = 10)
    {
        var clock = new ZitadelFixedClock();
        return (new ZitadelMemoryCache(max, clock), clock);
    }

    [Fact]
    public async Task MemoryCacheExpires()
    {
        var (cache, clock) = Setup();
        await cache.PutAsync("a", "1", Ten, TestContext.Current.CancellationToken);
        Assert.Equal("1", await cache.GetAsync("a", TestContext.Current.CancellationToken));
        clock.Advance(Ten);
        Assert.Null(await cache.GetAsync("a", TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task MemoryCacheAddIfAbsent()
    {
        var (cache, clock) = Setup();
        Assert.True(await cache.AddIfAbsentAsync("a", Ten, TestContext.Current.CancellationToken));
        Assert.False(await cache.AddIfAbsentAsync("a", Ten, TestContext.Current.CancellationToken));
        clock.Advance(TimeSpan.FromSeconds(11));
        Assert.True(await cache.AddIfAbsentAsync("a", Ten, TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task MemoryCacheRefusesWhenFull()
    {
        var (cache, _) = Setup(1);
        await cache.PutAsync("a", "1", Ten, TestContext.Current.CancellationToken);
        await Support.CodeAsync("store_unavailable", async () => await cache.AddIfAbsentAsync("b", Ten));
        await cache.PutAsync("b", "2", Ten, TestContext.Current.CancellationToken);
        Assert.Null(await cache.GetAsync("a", TestContext.Current.CancellationToken));
        Assert.Equal("2", await cache.GetAsync("b", TestContext.Current.CancellationToken));
        var (marked, _) = Setup(1);
        await marked.AddIfAbsentAsync("used", Ten, TestContext.Current.CancellationToken);
        await Support.CodeAsync("store_unavailable", async () => await marked.PutAsync("b", "2", Ten));
        Assert.False(await marked.AddIfAbsentAsync("used", Ten, TestContext.Current.CancellationToken));
        var (expiring, clock) = Setup(1);
        await expiring.AddIfAbsentAsync("a", TimeSpan.FromSeconds(1), TestContext.Current.CancellationToken);
        clock.Advance(TimeSpan.FromSeconds(2));
        Assert.True(await expiring.AddIfAbsentAsync("b", TimeSpan.FromSeconds(1), TestContext.Current.CancellationToken));
        await Assert.ThrowsAnyAsync<OperationCanceledException>(async () => await expiring.GetAsync("a", new CancellationToken(true)));
        Support.Field("maxEntries", () => new ZitadelMemoryCache(0));
    }

    public class MemoryCacheLimitsAnOwner
    {
        private static readonly ZitadelQuota Quota = new("alice", 2);
        private static readonly TimeSpan Ten = TimeSpan.FromSeconds(10);
        private readonly ZitadelFixedClock _clock = Support.Clock(1);

        private Task<ZitadelAddOutcome> Add(ZitadelMemoryCache cache, string key, ZitadelQuota? quota = null, TimeSpan? life = null) =>
            cache.AddWithinLimitAsync(key, life ?? Ten, quota ?? Quota, TestContext.Current.CancellationToken).AsTask();

        [Fact]
        public async Task RefusesANewKeyAtTheLimitAndStillFindsAUsedOne()
        {
            var cache = new ZitadelMemoryCache(clock: _clock);
            Assert.Equal(ZitadelAddOutcome.Added, await Add(cache, "a"));
            Assert.Equal(ZitadelAddOutcome.Added, await Add(cache, "b"));
            Assert.Equal(ZitadelAddOutcome.OverLimit, await Add(cache, "c"));
            Assert.Equal(ZitadelAddOutcome.Present, await Add(cache, "a"));
        }

        [Fact]
        public async Task DoesNotLimitAnotherOwner()
        {
            var cache = new ZitadelMemoryCache(clock: _clock);
            await Add(cache, "a", new("alice", 1));
            Assert.Equal(ZitadelAddOutcome.Added, await Add(cache, "b", new("bob", 1)));
        }

        [Fact]
        public async Task FreesRoomAsKeysExpire()
        {
            var cache = new ZitadelMemoryCache(clock: _clock);
            await Add(cache, "a", life: TimeSpan.FromSeconds(1));
            await Add(cache, "b", life: TimeSpan.FromSeconds(5));
            _clock.Advance(TimeSpan.FromSeconds(1));
            Assert.Equal(ZitadelAddOutcome.Added, await Add(cache, "c"));
            Assert.Equal(ZitadelAddOutcome.OverLimit, await Add(cache, "d"));
            _clock.Advance(TimeSpan.FromSeconds(4));
            Assert.Equal(ZitadelAddOutcome.Added, await Add(cache, "d"));
        }

        [Fact]
        public async Task FailsClosedWhenTheWholeCacheIsFull()
        {
            var cache = new ZitadelMemoryCache(1, _clock);
            await Add(cache, "a");
            await Support.CodeAsync("store_unavailable", async () => await Add(cache, "b"));
        }
    }

    [Fact]
    public async Task MemoryLockerRunsOneAtATime()
    {
        var locker = new ZitadelMemoryLocker();
        var order = new List<string>();
        Func<CancellationToken, Task<bool>> Job(string name) => async _ =>
        {
            order.Add($"start {name}");
            await Task.Delay(5, CancellationToken.None);
            order.Add($"end {name}");
            return true;
        };
        await Task.WhenAll(locker.WithLockAsync("k", Job("a"), Five, Five), locker.WithLockAsync("k", Job("b"), Five, Five));
        Assert.Equal(["start a", "end a", "start b", "end b"], order);
        await Assert.ThrowsAsync<InvalidOperationException>(() => locker.WithLockAsync<bool>("k", _ => throw new InvalidOperationException("boom"), Five, Five));
        var count = 0;
        await Task.WhenAll(Enumerable.Range(0, 50).Select(_ => locker.WithLockAsync("k", _ => Task.FromResult(++count), Five, Five)));
        Assert.Equal(50, count);
    }

    [Fact]
    public async Task MemoryLockerWaiterGivesUp()
    {
        var locker = new ZitadelMemoryLocker();
        var gate = new TaskCompletionSource<int>();
        var first = locker.WithLockAsync("k", _ => gate.Task, Five, Five, TestContext.Current.CancellationToken);
        await Support.CodeAsync("try_again", () => locker.WithLockAsync("k", _ => Task.FromResult(1), Five, TimeSpan.FromMilliseconds(10)));
        using var cancel = new CancellationTokenSource();
        var quitter = locker.WithLockAsync("k", _ => Task.FromResult(1), Five, Five, cancel.Token);
        await cancel.CancelAsync();
        await Assert.ThrowsAnyAsync<OperationCanceledException>(() => quitter);
        var started = false;
        var later = locker.WithLockAsync("k", _ => Task.FromResult(started = true), Five, Five, TestContext.Current.CancellationToken);
        await Task.Delay(10, TestContext.Current.CancellationToken);
        Assert.False(started);
        gate.SetResult(0);
        await first;
        Assert.True(await later);
    }

    [Fact]
    public void WithDefaults()
    {
        var services = new ZitadelServices();
        using var following = new SocketsHttpHandler();
        _ = new ZitadelServices(new ZitadelScriptedTransport(following));
        Assert.False(following.AllowAutoRedirect);
        Assert.Equal((Ten, (IZitadelRandom)SystemRandom.Instance), (services.Timeout, services.Random));
        var clock = new ZitadelFixedClock();
        var kept = new ZitadelServices(clock: clock, timeout: TimeSpan.FromMilliseconds(1));
        Assert.Equal((TimeSpan.FromMilliseconds(1), (IZitadelClock)clock), (kept.Timeout, kept.Clock));
    }

    [Fact]
    public async Task Observe()
    {
        Assert.Equal(1, await Telemetry.Observe("zitadel.none", _ => Task.FromResult(1), ("a", 1)));
        var seen = 0;
        using var listener = new System.Diagnostics.ActivityListener
        {
            ShouldListenTo = source => source.Name == ZitadelAttributes.SourceName,
            Sample = (ref System.Diagnostics.ActivityCreationOptions<System.Diagnostics.ActivityContext> _) => System.Diagnostics.ActivitySamplingResult.AllData,
            ActivityStarted = activity => { if (activity.OperationName == "zitadel.observe.test") seen++; },
        };
        System.Diagnostics.ActivitySource.AddActivityListener(listener);
        await Telemetry.Observe("zitadel.observe.test", _ => Task.FromResult(true));
        Assert.Equal(1, seen);
    }
}
