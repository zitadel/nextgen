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
    }
}
