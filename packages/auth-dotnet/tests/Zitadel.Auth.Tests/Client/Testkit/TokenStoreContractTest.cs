using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class TokenStoreContractTest
{
    public class MemoryTokenStore
    {
        private sealed class Twice : IZitadelTokenStore
        {
            private readonly ZitadelMemoryTokenStore _store = new();
            public Task<string?> GetAsync(string key, CancellationToken cancellationToken = default) => _store.GetAsync(key, cancellationToken);
            public Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) =>
                _store.PutAsync(key, value, life, cancellationToken);
            public Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default) => _store.GetAsync(key, cancellationToken);
        }

        [Fact]
        public async Task PassesTheContract()
        {
            foreach (var one in ZitadelTokenStoreContract.Cases(() => new ZitadelMemoryTokenStore())) await one.RunAsync();
        }

        [Fact]
        public async Task FindsAStoreThatGivesAValueTwice()
        {
            var once = ZitadelTokenStoreContract.Cases(() => new Twice())[1];
            var error = await Assert.ThrowsAnyAsync<Exception>(() => once.RunAsync());
            Assert.Contains("successful takes", error.Message, StringComparison.Ordinal);
        }
    }
}
