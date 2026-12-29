namespace Zitadel.Auth.Tests;

public class ReplayTest
{
    private sealed class Down : IZitadelCache
    {
        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
            throw new InvalidOperationException("down");
    }

    [Fact]
    public async Task AcceptsAValueOnceForEachKind()
    {
        var minute = TimeSpan.FromMinutes(1);
        var guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        Assert.True(await guard.FirstAsync("a", "v", minute, TestContext.Current.CancellationToken));
        Assert.False(await guard.FirstAsync("a", "v", minute, TestContext.Current.CancellationToken));
        Assert.True(await guard.FirstAsync("b", "v", minute, TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task FailsClosedWhenTheCacheFails()
    {
        await Support.CodeAsync("store_unavailable", async () => await new ZitadelReplayGuard(new Down()).FirstAsync("a", "v", TimeSpan.FromMinutes(1)));
    }

    [Fact]
    public async Task FailsClosedWhenTheCacheIsFull()
    {
        var minute = TimeSpan.FromMinutes(1);
        var full = new ZitadelReplayGuard(new ZitadelMemoryCache(1));
        Assert.True(await full.FirstAsync("jti", "a", minute, TestContext.Current.CancellationToken));
        await Support.CodeAsync("store_unavailable", async () => await full.FirstAsync("jti", "b", minute));
    }

    private sealed class Unknown : IZitadelCache
    {
        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => new(true);

        public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
            new(default(ZitadelAddOutcome));
    }

    [Fact]
    public async Task RefusesANewValueOfAnOwnerAtTheLimit()
    {
        var minute = TimeSpan.FromMinutes(1);
        var guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        var quota = new ZitadelQuota("alice", 1);
        Assert.True(await guard.FirstAsync("jti", "a", minute, quota, TestContext.Current.CancellationToken));
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(async () => await guard.FirstAsync("jti", "b", minute, quota));
        Assert.Equal(("proof_limit_reached", 429), (error.Code, error.HttpStatus));
        Assert.False(await guard.FirstAsync("jti", "a", minute, quota, TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task FailsClosedOnAnAnswerThatItDoesNotKnow()
    {
        var guard = new ZitadelReplayGuard(new Unknown());
        await Support.CodeAsync("store_unavailable",
            async () => await guard.FirstAsync("jti", "a", TimeSpan.FromMinutes(1), new ZitadelQuota("alice", 1)));
    }
}
