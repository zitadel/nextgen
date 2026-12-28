namespace Zitadel.Auth.Mcp;

/// <summary>Tests every <see cref="IZitadelTokenStore"/> must pass.</summary>
public static class ZitadelTokenStoreContract
{
    public static IReadOnlyList<ZitadelContractCase> Cases(Func<IZitadelTokenStore> create)
    {
        static string Key() => $"zitadel:mcp:contract:{Guid.NewGuid()}";
        return
        [
            new("gives the value that was put, and nothing for another key", async () =>
            {
                var store = create();
                var one = Key();
                await store.PutAsync(one, "a", TimeSpan.FromSeconds(60));
                await store.PutAsync(one, "b", TimeSpan.FromSeconds(60));
                Expect.Equal(await store.GetAsync(one), "b", "get");
                Expect.Equal(await store.GetAsync(Key()), null, "get of an unknown key");
            }),
            new("takes a value once, also for 1,000 parallel takes", async () =>
            {
                var store = create();
                var one = Key();
                await store.PutAsync(one, "a", TimeSpan.FromSeconds(60));
                var taken = await Task.WhenAll(Enumerable.Range(0, 1000).Select(_ => Task.Run(() => store.TakeAsync(one))));
                Expect.Equal(taken.Count(v => v is not null), 1, "successful takes");
                Expect.Equal(await store.GetAsync(one), null, "get after take");
            }),
            new("forgets a value after its life", async () =>
            {
                var store = create();
                var one = Key();
                await store.PutAsync(one, "a", TimeSpan.FromSeconds(1));
                await Task.Delay(1100);
                Expect.Equal(await store.GetAsync(one), null, "get after the life");
            }),
        ];
    }
}
