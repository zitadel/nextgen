using System.Collections.Concurrent;
using System.Net;
using System.Security.Cryptography;
using System.Text;

namespace Zitadel.Auth;

/// <summary>Who a key counts against, and how many keys that owner can hold.</summary>
public sealed record ZitadelQuota(string Owner, int Limit);

/// <summary>What <see cref="IZitadelCache.AddWithinLimitAsync"/> did.</summary>
public enum ZitadelAddOutcome
{
    Added = 1,
    Present = 2,
    OverLimit = 3,
}

/// <summary>Shared state: keys, metadata, tokens and replay marks. Share it between all instances of an application.</summary>
public interface IZitadelCache
{
    ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default);
    ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default);
    ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default);

    /// <summary>
    /// Adds the key if it is absent and its owner holds fewer unexpired keys than the limit. The checks and the add are
    /// one atomic step over all servers that share the cache. A key that is present answers <c>Present</c>, also at the
    /// limit. An unexpired key is never removed to make room.
    /// </summary>
    ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota,
        CancellationToken cancellationToken = default);
}

public interface IZitadelClock
{
    DateTimeOffset Now();
}

public interface IZitadelRandom
{
    void Fill(Span<byte> target);
}

/// <summary>Runs one job at a time for a key. The token of the job ends with the lease.</summary>
public interface IZitadelLocker
{
    Task<T> WithLockAsync<T>(string key, Func<CancellationToken, Task<T>> job, TimeSpan lease, TimeSpan wait,
        CancellationToken cancellationToken = default);
}

internal sealed class SystemClock : IZitadelClock
{
    public static readonly SystemClock Instance = new();
    public DateTimeOffset Now() => DateTimeOffset.UtcNow;
}

internal sealed class SystemRandom : IZitadelRandom
{
    public static readonly SystemRandom Instance = new();
    public void Fill(Span<byte> target) => RandomNumberGenerator.Fill(target);
}

public sealed class ZitadelMemoryCache : IZitadelCache
{
    private readonly record struct Entry(string Value, DateTimeOffset Until, bool Marker, long Order, string? Owner = null);

    /// <summary>The keys of one owner, and the earliest time at which one of them can expire.</summary>
    private sealed class Owned
    {
        public readonly HashSet<string> Keys = new(StringComparer.Ordinal);
        public DateTimeOffset Soonest = DateTimeOffset.MaxValue;
    }

    private readonly Dictionary<string, Owned> _owners = new(StringComparer.Ordinal);
    private readonly Dictionary<string, Entry> _entries = new(StringComparer.Ordinal);
    private readonly IZitadelClock _clock;
    private readonly int _max;
    private long _order;

    public ZitadelMemoryCache(int maxEntries = 100_000, IZitadelClock? clock = null)
    {
        if (maxEntries < 1) throw ZitadelAuthException.Config("maxEntries");
        _max = maxEntries;
        _clock = clock ?? SystemClock.Instance;
    }

    public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        lock (_entries) return new(Live(key)?.Value);
    }

    public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        lock (_entries)
        {
            Delete(key);
            Sweep();
            if (_entries.Count >= _max) Evict();
            _entries[key] = new(value, _clock.Now() + life, false, _order++);
        }
        return ValueTask.CompletedTask;
    }

    public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        lock (_entries)
        {
            if (Live(key) is not null) return new(false);
            Mark(key, life, null);
            return new(true);
        }
    }

    public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota,
        CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        lock (_entries)
        {
            if (Live(key) is not null) return new(ZitadelAddOutcome.Present);
            if (Held(quota) >= quota.Limit) return new(ZitadelAddOutcome.OverLimit);
            Mark(key, life, quota.Owner);
            return new(ZitadelAddOutcome.Added);
        }
    }

    private void Mark(string key, TimeSpan life, string? owner)
    {
        Sweep();
        // A full cache must not forget a replay mark.
        if (_entries.Count >= _max) throw new ZitadelAuthException(ZitadelErrorCode.StoreUnavailable);
        var until = _clock.Now() + life;
        _entries[key] = new("", until, true, _order++, owner);
        if (owner is null) return;
        if (!_owners.TryGetValue(owner, out var owned)) _owners[owner] = owned = new Owned();
        owned.Keys.Add(key);
        if (until < owned.Soonest) owned.Soonest = until;
    }

    /// <summary>The keys are read one by one only when the limit is reached and one of them can have expired.</summary>
    private int Held(ZitadelQuota quota)
    {
        if (!_owners.TryGetValue(quota.Owner, out var owned)) return 0;
        if (owned.Keys.Count >= quota.Limit && owned.Soonest <= _clock.Now())
        {
            var soonest = DateTimeOffset.MaxValue;
            foreach (var key in owned.Keys.ToList())
                if (Live(key) is { } entry && entry.Until < soonest) soonest = entry.Until;
            owned.Soonest = soonest;
        }
        return owned.Keys.Count;
    }

    /// <summary>Drops an entry, also from the keys of its owner.</summary>
    private void Delete(string key)
    {
        if (!_entries.Remove(key, out var entry) || entry.Owner is null) return;
        var owned = _owners[entry.Owner];
        owned.Keys.Remove(key);
        if (owned.Keys.Count == 0) _owners.Remove(entry.Owner);
    }

    private Entry? Live(string key)
    {
        if (!_entries.TryGetValue(key, out var entry)) return null;
        if (entry.Until > _clock.Now()) return entry;
        Delete(key);
        return null;
    }

    private void Evict()
    {
        var oldest = _entries.Where(one => !one.Value.Marker).OrderBy(one => one.Value.Order).Select(one => one.Key).FirstOrDefault();
        if (oldest is null) throw new ZitadelAuthException(ZitadelErrorCode.StoreUnavailable);
        Delete(oldest);
    }

    private void Sweep()
    {
        if (_entries.Count < _max) return;
        foreach (var key in _entries.Keys.ToList()) Live(key);
    }
}

public sealed class ZitadelMemoryLocker : IZitadelLocker
{
    private sealed class Slot
    {
        public readonly SemaphoreSlim Gate = new(1, 1);
        public int Users;
    }

    private readonly Dictionary<string, Slot> _slots = new(StringComparer.Ordinal);

    public async Task<T> WithLockAsync<T>(string key, Func<CancellationToken, Task<T>> job, TimeSpan lease, TimeSpan wait,
        CancellationToken cancellationToken = default)
    {
        Slot slot;
        lock (_slots)
        {
            if (!_slots.TryGetValue(key, out slot!)) _slots[key] = slot = new Slot();
            slot.Users++;
        }
        try
        {
            if (!await slot.Gate.WaitAsync(wait, cancellationToken).ConfigureAwait(false))
                throw new ZitadelAuthException(ZitadelErrorCode.TryAgain);
            try
            {
                using var source = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
                source.CancelAfter(lease);
                return await job(source.Token).ConfigureAwait(false);
            }
            finally
            {
                slot.Gate.Release();
            }
        }
        finally
        {
            lock (_slots)
            {
                if (--slot.Users == 0) _slots.Remove(key);
            }
        }
    }
}

internal sealed class CountedCache(IZitadelCache inner) : IZitadelCache
{
    public async ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default)
    {
        var value = await inner.GetAsync(key, cancellationToken).ConfigureAwait(false);
        var parts = key.Split(':');
        if (parts is ["zitadel", var name, ..])
            Telemetry.Count(ZitadelAttributes.MetricCacheLookups, (ZitadelAttributes.CacheKind, name), (ZitadelAttributes.CacheResult, value is null ? "miss" : "hit"));
        return value;
    }

    public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) =>
        inner.PutAsync(key, value, life, cancellationToken);

    public async ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default)
    {
        var added = await inner.AddIfAbsentAsync(key, life, cancellationToken).ConfigureAwait(false);
        if (!added && key.Split(':') is [_, "replay", var proof, ..])
            Telemetry.Count(ZitadelAttributes.MetricProofsRepeated, (ZitadelAttributes.ProofKind, proof));
        return added;
    }

    public async ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota,
        CancellationToken cancellationToken = default)
    {
        var outcome = await inner.AddWithinLimitAsync(key, life, quota, cancellationToken).ConfigureAwait(false);
        if (outcome == ZitadelAddOutcome.Present && key.Split(':') is [_, "replay", var proof, ..])
            Telemetry.Count(ZitadelAttributes.MetricProofsRepeated, (ZitadelAttributes.ProofKind, proof));
        return outcome;
    }
}

/// <summary>Asks for HTTP/2 over TLS, and accepts HTTP/1.1 from a server that does not speak it.</summary>
internal sealed class Http2Negotiation(HttpMessageHandler inner) : DelegatingHandler(inner)
{
    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        request.Version = HttpVersion.Version20;
        request.VersionPolicy = HttpVersionPolicy.RequestVersionOrLower;
        return base.SendAsync(request, cancellationToken);
    }
}

/// <summary>The parts that reach the outside world. Every part has a default.</summary>
public sealed class ZitadelServices
{
    public ZitadelServices(HttpMessageHandler? http = null, IZitadelClock? clock = null, IZitadelRandom? random = null,
        IZitadelCache? cache = null, IZitadelLocker? locker = null, TimeSpan? timeout = null)
    {
        Clock = clock ?? SystemClock.Instance;
        Random = random ?? SystemRandom.Instance;
        // A redirect is never followed: it could carry a token or a secret to another host.
        Http = new HttpMessageInvoker(NoRedirects(http ?? new Http2Negotiation(new SocketsHttpHandler { UseCookies = false })), http is null);
        Cache = cache as CountedCache ?? (IZitadelCache)new CountedCache(cache ?? new ZitadelMemoryCache(clock: Clock));
        Locker = locker ?? new ZitadelMemoryLocker();
        Timeout = timeout ?? TimeSpan.FromSeconds(10);
    }

    public HttpMessageInvoker Http { get; }

    /// <summary>Turns off redirects, also of a handler of the application.</summary>
    internal static HttpMessageHandler NoRedirects(HttpMessageHandler handler)
    {
        var last = handler;
        while (last is DelegatingHandler { InnerHandler: { } next }) last = next;
        try
        {
            if (last is SocketsHttpHandler { AllowAutoRedirect: true } sockets) sockets.AllowAutoRedirect = false;
            if (last is HttpClientHandler { AllowAutoRedirect: true } client) client.AllowAutoRedirect = false;
        }
        catch (InvalidOperationException cause)
        {
            // A handler that already sent a request cannot be changed.
            throw ZitadelAuthException.Config("http", cause);
        }
        return handler;
    }
    public IZitadelClock Clock { get; }
    public IZitadelRandom Random { get; }
    public IZitadelCache Cache { get; }
    public IZitadelLocker Locker { get; }
    public TimeSpan Timeout { get; }

    internal long Seconds => Clock.Now().ToUnixTimeSeconds();

    internal string RandomText(int bytes = 32)
    {
        var buffer = new byte[bytes];
        Random.Fill(buffer);
        return Base64Url.Encode(buffer);
    }

    internal async Task<(HttpResponseMessage Response, string Body)> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken,
        TimeSpan? timeout = null)
    {
        using var source = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
        source.CancelAfter(timeout ?? Timeout);
        var response = await Http.SendAsync(request, source.Token).ConfigureAwait(false);
        return (response, await ReadBoundedAsync(response.Content, source.Token).ConfigureAwait(false));
    }

    internal static async Task<string> ReadBoundedAsync(HttpContent content, CancellationToken cancellationToken)
    {
        const int max = 1024 * 1024;
        await using var stream = await content.ReadAsStreamAsync(cancellationToken).ConfigureAwait(false);
        using var buffer = new MemoryStream();
        var chunk = new byte[8192];
        int read;
        while ((read = await stream.ReadAsync(chunk, cancellationToken).ConfigureAwait(false)) > 0)
        {
            if (buffer.Length + read > max) throw new IOException("the answer is too large");
            buffer.Write(chunk, 0, read);
        }
        return Encoding.UTF8.GetString(buffer.ToArray());
    }
}
