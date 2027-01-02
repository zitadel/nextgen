using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class StoreTest
{
    public class MemoryTokenStore
    {
        [Fact]
        public async Task GivesAValueOnceAndNotAfterItsLife()
        {
            var clock = new ZitadelFixedClock();
            var store = new ZitadelMemoryTokenStore(clock);
            var none = TestContext.Current.CancellationToken;
            await store.PutAsync("a", "1", TimeSpan.FromSeconds(10), none);
            Assert.Equal("1", await store.TakeAsync("a", none));
            Assert.Null(await store.TakeAsync("a", none));
            await store.PutAsync("b", "2", TimeSpan.FromSeconds(10), none);
            clock.Advance(TimeSpan.FromSeconds(10));
            Assert.Null(await store.GetAsync("b", none));
        }

        private static readonly TimeSpan Life = TimeSpan.FromSeconds(60);

        private static async Task<ZitadelMemoryTokenStore> FilledAsync()
        {
            var store = new ZitadelMemoryTokenStore();
            await store.PutOwnedAsync("bob", "other", "1", Life);
            for (var i = 0; i < 100; i++) await store.PutOwnedAsync("ada", $"k{i}", "1", Life);
            return store;
        }

        [Fact]
        public async Task DropsTheOldestRecordOfAUserAtTheLimitOfTheUser()
        {
            var store = await FilledAsync();
            var none = TestContext.Current.CancellationToken;
            await store.PutOwnedAsync("ada", "k100", "1", Life);
            Assert.Null(await store.GetAsync("k0", none));
            Assert.Equal("1", await store.GetAsync("k1", none));
            Assert.Equal("1", await store.GetAsync("other", none));
        }

        [Fact]
        public async Task DropsNothingWhenARecordIsWrittenAgain()
        {
            var store = await FilledAsync();
            await store.PutOwnedAsync("ada", "k99", "2", Life);
            Assert.Equal("1", await store.GetAsync("k0", TestContext.Current.CancellationToken));
        }

        [Fact]
        public async Task FreesThePlaceOfATakenRecord()
        {
            var store = await FilledAsync();
            var none = TestContext.Current.CancellationToken;
            await store.TakeAsync("k50", none);
            await store.PutOwnedAsync("ada", "k100", "1", Life);
            Assert.Equal("1", await store.GetAsync("k0", none));
        }

        [Fact]
        public async Task DropsTheOldestRecordAtTheTotalLimit()
        {
            var store = new ZitadelMemoryTokenStore();
            var none = TestContext.Current.CancellationToken;
            for (var i = 0; i <= 100_000; i++) await store.PutAsync($"k{i}", "1", Life, none);
            Assert.Null(await store.GetAsync("k0", none));
            Assert.Equal("1", await store.GetAsync("k1", none));
        }
    }
}
