namespace Zitadel.Auth.Mcp;

/// <summary>Where the MCP client keeps its sealed grants.</summary>
public interface IZitadelTokenStore
{
    Task<string?> GetAsync(string key, CancellationToken cancellationToken = default);
    Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default);
    /// <summary>Reads and removes in one step.</summary>
    Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default);
}

/// <summary>A token store in memory. It keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped.</summary>
public sealed class ZitadelMemoryTokenStore(IZitadelClock? clock = null) : IZitadelTokenStore
{
    private const int MaxEntries = 100_000;
    private const int MaxEntriesPerUser = 100;

    private sealed record Entry(string Key, string Value, DateTimeOffset Until, string? Owner);

    private readonly Dictionary<string, LinkedListNode<Entry>> _entries = new(StringComparer.Ordinal);
    private readonly LinkedList<Entry> _order = new();
    private readonly Dictionary<string, List<string>> _byUser = new(StringComparer.Ordinal);
    private DateTimeOffset Now => clock?.Now() ?? DateTimeOffset.UtcNow;

    public Task<string?> GetAsync(string key, CancellationToken cancellationToken = default)
    {
        lock (_entries) return Task.FromResult(Live(key));
    }

    public Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
    {
        Insert(null, key, value, life);
        return Task.CompletedTask;
    }

    public Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default)
    {
        lock (_entries)
        {
            var value = Live(key);
            Remove(key);
            return Task.FromResult(value);
        }
    }

    internal Task PutOwnedAsync(string owner, string key, string value, TimeSpan life)
    {
        Insert(owner, key, value, life);
        return Task.CompletedTask;
    }

    private void Insert(string? owner, string key, string value, TimeSpan life)
    {
        lock (_entries)
        {
            Remove(key);
            if (owner is not null && _byUser.TryGetValue(owner, out var owned) && owned.Count >= MaxEntriesPerUser) Remove(owned[0]);
            if (_entries.Count >= MaxEntries) Remove(_order.First!.Value.Key);
            _entries[key] = _order.AddLast(new Entry(key, value, Now + life, owner));
            if (owner is null) return;
            if (!_byUser.TryGetValue(owner, out var keys)) _byUser[owner] = keys = [];
            keys.Add(key);
        }
    }

    private void Remove(string key)
    {
        if (!_entries.Remove(key, out var node)) return;
        _order.Remove(node);
        if (node.Value.Owner is not { } owner) return;
        var owned = _byUser[owner];
        owned.Remove(key);
        if (owned.Count == 0) _byUser.Remove(owner);
    }

    private string? Live(string key)
    {
        if (!_entries.TryGetValue(key, out var node)) return null;
        if (node.Value.Until > Now) return node.Value.Value;
        Remove(key);
        return null;
    }
}
