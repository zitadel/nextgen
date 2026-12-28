namespace Zitadel.Auth.Mcp;

/// <summary>Where the MCP client keeps its sealed grants.</summary>
public interface IZitadelTokenStore
{
    Task<string?> GetAsync(string key, CancellationToken cancellationToken = default);
    Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default);
    /// <summary>Reads and removes in one step.</summary>
    Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default);
}

public sealed class ZitadelMemoryTokenStore(IZitadelClock? clock = null) : IZitadelTokenStore
{
    private readonly Dictionary<string, (string Value, DateTimeOffset Until)> _entries = new(StringComparer.Ordinal);
    private DateTimeOffset Now => clock?.Now() ?? DateTimeOffset.UtcNow;

    public Task<string?> GetAsync(string key, CancellationToken cancellationToken = default)
    {
        lock (_entries) return Task.FromResult(Live(key));
    }

    public Task PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
    {
        lock (_entries) _entries[key] = (value, Now + life);
        return Task.CompletedTask;
    }

    public Task<string?> TakeAsync(string key, CancellationToken cancellationToken = default)
    {
        lock (_entries)
        {
            var value = Live(key);
            _entries.Remove(key);
            return Task.FromResult(value);
        }
    }

    private string? Live(string key)
    {
        if (!_entries.TryGetValue(key, out var entry)) return null;
        if (entry.Until > Now) return entry.Value;
        _entries.Remove(key);
        return null;
    }
}
