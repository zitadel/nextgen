namespace Zitadel.Auth.Tests;

public class ReplayTest
{
    private sealed class Down : IZitadelCache
    {
        public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
        public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
        public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");
    }

    [Fact]
    public async Task ReplayGuard()
    {
        var minute = TimeSpan.FromMinutes(1);
        var guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        Assert.True(await guard.FirstAsync("a", "v", minute, TestContext.Current.CancellationToken));
        Assert.False(await guard.FirstAsync("a", "v", minute, TestContext.Current.CancellationToken));
        Assert.True(await guard.FirstAsync("b", "v", minute, TestContext.Current.CancellationToken));
        await Support.CodeAsync("store_unavailable", async () => await new ZitadelReplayGuard(new Down()).FirstAsync("a", "v", minute));
        var full = new ZitadelReplayGuard(new ZitadelMemoryCache(1));
        Assert.True(await full.FirstAsync("jti", "a", minute, TestContext.Current.CancellationToken));
        await Support.CodeAsync("store_unavailable", async () => await full.FirstAsync("jti", "b", minute));
    }
}
