using System.Collections.Concurrent;
using System.Globalization;
using System.Text;
using System.Text.Json;

namespace Zitadel.Auth;

internal static class Cookies
{
    public const string SessionName = "zitadel-session";
    public const int ChunkSize = 4000;
    public const int MaxChunks = 9;

    public static Dictionary<string, string> Read(HttpRequestMessage request)
    {
        var found = new Dictionary<string, string>(StringComparer.Ordinal);
        var header = request.Headers.NonValidated.TryGetValues("cookie", out var values) ? string.Join("; ", values) : "";
        foreach (var part in header.Split(';'))
        {
            var at = part.IndexOf('=');
            if (at > 0) found.TryAdd(part[..at].Trim(), part[(at + 1)..].Trim());
        }
        return found;
    }

    public static string Name(string name, bool secure) => secure ? $"__Host-{name}" : name;

    public static string Set(string name, string value, long? maxAge, bool secure) =>
        $"{name}={value}; Path=/{(maxAge is { } age ? $"; Max-Age={age.ToString(CultureInfo.InvariantCulture)}" : "")}; HttpOnly; SameSite=Lax{(secure ? "; Secure" : "")}";

    public static bool IsLoopbackHost(string host) => host is "localhost" or "127.0.0.1" or "[::1]" or "::1";
}

internal static class Lifetimes
{
    public static bool Ended(ZitadelUserSession session, ZitadelLifetime lifetime, DateTimeOffset now) =>
        now >= session.CreatedAt + lifetime.Max || now >= session.LastUsed + lifetime.Idle;

    public static long Remaining(ZitadelUserSession session, ZitadelLifetime lifetime, DateTimeOffset now) =>
        Math.Max(1, (long)Math.Floor((session.CreatedAt - now).TotalSeconds) + (long)lifetime.Max.TotalSeconds);
}

/// <summary>Keeps the session sealed in the cookies of the browser.</summary>
public sealed class ZitadelCookieSession(ZitadelSealer sealer, ZitadelLifetime lifetime, IZitadelClock? clock = null, bool secure = true) : IZitadelUserSessionSource, IZitadelEndedSessionSource
{
    private readonly IZitadelClock _clock = clock ?? SystemClock.Instance;
    private string Name => Cookies.Name(Cookies.SessionName, secure);

    public Task<ZitadelUserSession?> LoadAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        var session = Read(request);
        return Task.FromResult(session is null || Lifetimes.Ended(session, lifetime, _clock.Now()) ? null : session);
    }

    public Task<IReadOnlyList<string>> EndedAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        var session = Read(request);
        return Task.FromResult<IReadOnlyList<string>>(session is not null && Lifetimes.Ended(session, lifetime, _clock.Now()) ? Clear() : []);
    }

    private ZitadelUserSession? Read(HttpRequestMessage request)
    {
        var cookies = Cookies.Read(request);
        var value = cookies.GetValueOrDefault(Name) ?? "";
        var chunks = 0;
        if (value.Length == 0)
        {
            var joined = new StringBuilder();
            for (var index = 1; index <= Cookies.MaxChunks; index++)
            {
                if (!cookies.TryGetValue($"{Name}.{index}", out var part)) break;
                joined.Append(part);
                chunks = index;
            }
            value = joined.ToString();
        }
        var plain = value.Length == 0 ? null : sealer.Open("session", value);
        var session = plain is null ? null : ZitadelUserSession.Decode(plain, _clock);
        if (session is null) return null;
        session.State.Chunks = chunks;
        session.State.Stored = true;
        return session;
    }

    public Task<IReadOnlyList<string>> SaveAsync(ZitadelUserSession session, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        var value = sealer.Seal("session", session.Encode());
        if (value.Length > Cookies.ChunkSize * Cookies.MaxChunks) throw new ZitadelAuthException(ZitadelErrorCode.SessionTooLarge);
        var age = Lifetimes.Remaining(session, lifetime, _clock.Now());
        var old = session.State.Chunks;
        var result = new List<string>();
        var used = 0;
        if (value.Length <= Cookies.ChunkSize)
        {
            result.Add(Cookies.Set(Name, value, age, secure));
        }
        else
        {
            for (; used * Cookies.ChunkSize < value.Length; used++)
                result.Add(Cookies.Set($"{Name}.{used + 1}", value.Substring(used * Cookies.ChunkSize, Math.Min(Cookies.ChunkSize, value.Length - (used * Cookies.ChunkSize))), age, secure));
            result.Add(Cookies.Set(Name, "", 0, secure));
        }
        var last = session.State.Stored ? old : Cookies.MaxChunks;
        for (var index = used + 1; index <= last; index++) result.Add(Cookies.Set($"{Name}.{index}", "", 0, secure));
        session.State.Chunks = used;
        return Task.FromResult<IReadOnlyList<string>>(result);
    }

    public Task<IReadOnlyList<string>> EndAsync(ZitadelUserSession session, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        return Task.FromResult<IReadOnlyList<string>>(Clear());
    }

    private List<string> Clear()
    {
        var result = new List<string> { Cookies.Set(Name, "", 0, secure) };
        for (var index = 1; index <= Cookies.MaxChunks; index++) result.Add(Cookies.Set($"{Name}.{index}", "", 0, secure));
        return result;
    }
}

/// <summary>A source that clears the cookies of a session its idle or maximum lifetime has ended.</summary>
internal interface IZitadelEndedSessionSource
{
    Task<IReadOnlyList<string>> EndedAsync(HttpRequestMessage request, CancellationToken cancellationToken = default);
}

public sealed record ZitadelUserSessionRecord(ZitadelSessionId Id, ZitadelUserId UserId, ZitadelServerSessionId? ServerSessionId,
    string Data, DateTimeOffset ExpiresAt)
{
    public override string ToString() => $"ZitadelUserSessionRecord {Id}";
}

public interface IZitadelUserSessionStore
{
    Task CreateAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default);
    Task<ZitadelUserSessionRecord?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default);
    Task<bool> UpdateIfPresentAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default);
    Task DeleteAsync(ZitadelSessionId id, CancellationToken cancellationToken = default);
}

/// <summary>A store that can also end sessions by user or server session, which back-channel logout needs.</summary>
public interface IZitadelSessionIndex
{
    Task DeleteByUserAsync(ZitadelUserId id, CancellationToken cancellationToken = default);
    Task DeleteByServerSessionAsync(ZitadelServerSessionId id, CancellationToken cancellationToken = default);
}

public sealed class ZitadelMemoryStore : IZitadelIndexedStore
{
    private const int MaxRecords = 100_000;
    private const int MaxRecordsPerUser = 100;

    private sealed record Entry(ZitadelUserSessionRecord Record, long Sequence);

    private static readonly IComparer<Entry> BySequence = Comparer<Entry>.Create(static (a, b) => a.Sequence.CompareTo(b.Sequence));

    private readonly object _gate = new();
    private readonly Dictionary<ZitadelSessionId, Entry> _records = new();
    private readonly SortedSet<Entry> _bySequence = new(BySequence);
    private readonly Dictionary<ZitadelUserId, SortedSet<Entry>> _byUser = new();
    private long _sequence;

    public Task CreateAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default)
    {
        lock (_gate)
        {
            if (_records.TryGetValue(record.Id, out var same)) Remove(same);
            if (_byUser.TryGetValue(record.UserId, out var owned))
            {
                while (owned.Count >= MaxRecordsPerUser) Remove(owned.Min!);
            }
            if (_records.Count >= MaxRecords) Remove(_bySequence.Min!);
            Add(record, ++_sequence);
            return Task.CompletedTask;
        }
    }

    public Task<ZitadelUserSessionRecord?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default)
    {
        lock (_gate)
        {
            return Task.FromResult(_records.TryGetValue(id, out var found) ? found.Record : null);
        }
    }

    public Task<bool> UpdateIfPresentAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default)
    {
        lock (_gate)
        {
            if (!_records.TryGetValue(record.Id, out var old)) return Task.FromResult(false);
            Remove(old);
            Add(record, old.Sequence);
            return Task.FromResult(true);
        }
    }

    public Task DeleteAsync(ZitadelSessionId id, CancellationToken cancellationToken = default)
    {
        lock (_gate)
        {
            if (_records.TryGetValue(id, out var found)) Remove(found);
            return Task.CompletedTask;
        }
    }

    public Task DeleteByUserAsync(ZitadelUserId id, CancellationToken cancellationToken = default) => DeleteWhere(r => r.UserId == id);
    public Task DeleteByServerSessionAsync(ZitadelServerSessionId id, CancellationToken cancellationToken = default) => DeleteWhere(r => r.ServerSessionId == id);

    private Task DeleteWhere(Func<ZitadelUserSessionRecord, bool> matches)
    {
        lock (_gate)
        {
            foreach (var found in _records.Values.Where(e => matches(e.Record)).ToList()) Remove(found);
            return Task.CompletedTask;
        }
    }

    private void Add(ZitadelUserSessionRecord record, long sequence)
    {
        var entry = new Entry(record, sequence);
        _records[record.Id] = entry;
        _bySequence.Add(entry);
        if (!_byUser.TryGetValue(record.UserId, out var owned))
        {
            owned = new SortedSet<Entry>(BySequence);
            _byUser[record.UserId] = owned;
        }
        owned.Add(entry);
    }

    private void Remove(Entry entry)
    {
        _records.Remove(entry.Record.Id);
        _bySequence.Remove(entry);
        if (_byUser.TryGetValue(entry.Record.UserId, out var owned))
        {
            owned.Remove(entry);
            if (owned.Count == 0) _byUser.Remove(entry.Record.UserId);
        }
    }
}

/// <summary>Keeps the session in a store of the application; the cookie holds the sealed ID only.</summary>
public sealed class ZitadelStoredSession(ZitadelSealer sealer, ZitadelLifetime lifetime, IZitadelUserSessionStore store,
    IZitadelClock? clock = null, bool secure = true) : IZitadelUserSessionSource, IZitadelEndedSessionSource
{
    private readonly IZitadelClock _clock = clock ?? SystemClock.Instance;
    private string Name => Cookies.Name(Cookies.SessionName, secure);

    public IZitadelSessionIndex? Index => store as IZitadelSessionIndex;

    private static async Task<T> Stored<T>(Func<Task<T>> work)
    {
        try
        {
            return await work().ConfigureAwait(false);
        }
        catch (Exception cause) when (cause is not ZitadelAuthException and not OperationCanceledException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.StoreUnavailable, cause: cause);
        }
    }

    public async Task<ZitadelUserSession?> LoadAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        var value = Cookies.Read(request).GetValueOrDefault(Name);
        var id = value is null ? null : sealer.Open("session-id", value);
        return string.IsNullOrEmpty(id) ? null : await ReadAsync(ZitadelSessionId.From(id), cancellationToken).ConfigureAwait(false);
    }

    public async Task<ZitadelUserSession?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default)
    {
        var session = await Recorded(id, cancellationToken).ConfigureAwait(false);
        if (session is null || Lifetimes.Ended(session, lifetime, _clock.Now())) return null;
        session.State.Stored = true;
        return session;
    }

    private async Task<ZitadelUserSession?> Recorded(ZitadelSessionId id, CancellationToken cancellationToken)
    {
        var record = await Stored(() => store.ReadAsync(id, cancellationToken)).ConfigureAwait(false);
        var plain = record is null ? null : sealer.Open("session", record.Data);
        var session = plain is null ? null : ZitadelUserSession.Decode(plain, _clock);
        return session is null || session.Id != id ? null : session;
    }

    public async Task<IReadOnlyList<string>> EndedAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        var value = Cookies.Read(request).GetValueOrDefault(Name);
        var id = value is null ? null : sealer.Open("session-id", value);
        if (string.IsNullOrEmpty(id)) return [];
        var session = await Recorded(ZitadelSessionId.From(id), cancellationToken).ConfigureAwait(false);
        return session is not null && Lifetimes.Ended(session, lifetime, _clock.Now()) ? await EndAsync(session, cancellationToken).ConfigureAwait(false) : [];
    }

    public async Task<IReadOnlyList<string>> SaveAsync(ZitadelUserSession session, CancellationToken cancellationToken = default)
    {
        var record = new ZitadelUserSessionRecord(session.Id, session.UserId, session.ServerSessionId,
            sealer.Seal("session", session.Encode()), session.CreatedAt + lifetime.Max);
        if (session.State.Stored)
        {
            if (!await Stored(() => store.UpdateIfPresentAsync(record, cancellationToken)).ConfigureAwait(false))
                throw new ZitadelAuthException(ZitadelErrorCode.LoginRequired);
        }
        else
        {
            await Stored(async () => { await store.CreateAsync(record, cancellationToken).ConfigureAwait(false); return true; }).ConfigureAwait(false);
            session.State.Stored = true;
        }
        var id = sealer.Seal("session-id", session.Id.Value);
        return [Cookies.Set(Name, id, Lifetimes.Remaining(session, lifetime, _clock.Now()), secure)];
    }

    public async Task<IReadOnlyList<string>> EndAsync(ZitadelUserSession session, CancellationToken cancellationToken = default)
    {
        await Stored(async () => { await store.DeleteAsync(session.Id, cancellationToken).ConfigureAwait(false); return true; }).ConfigureAwait(false);
        return [Cookies.Set(Name, "", 0, secure)];
    }
}

/// <summary>The hosted mode: ZITADEL holds the session, and its cookie is asked about on every request.</summary>
public sealed class ZitadelHostedSession : IZitadelUserSessionSource
{
    private const string ServerCookie = "zitadel_session";

    private sealed record Probed(string SessionId, string ProjectId, string UserId, DateTimeOffset? ExpiresAt,
        string? Identifier, string? IdentifierProperty, string? Display);

    private readonly record struct Answer(int Status, string Body)
    {
        public ZitadelClaims? Parsed()
        {
            try
            {
                using var document = JsonDocument.Parse(Body);
                return document.RootElement.ValueKind == JsonValueKind.Object ? new ZitadelClaims(document.RootElement) : null;
            }
            catch (JsonException) { return null; }
        }
    }

    private readonly ZitadelServices _services;
    private readonly bool _perRequestOrigin;
    private readonly bool _insecure;
    private readonly string? _server;
    private readonly ConcurrentDictionary<string, DateTimeOffset> _foreign;
    private readonly TimeSpan _timeout;

    public ZitadelHostedSession(ZitadelProjectId projectId, ZitadelSecret projectSecret, ZitadelServices services,
        bool perRequestOrigin = false, bool trustForwardedHeaders = false, TimeSpan? timeout = null)
        : this(projectId, projectSecret, services, perRequestOrigin, trustForwardedHeaders, timeout, null, false, new()) { }

    private ZitadelHostedSession(ZitadelProjectId projectId, ZitadelSecret projectSecret, ZitadelServices services, bool perRequestOrigin,
        bool trustForwardedHeaders, TimeSpan? timeout, string? server, bool insecure, ConcurrentDictionary<string, DateTimeOffset> foreign)
    {
        if (projectId.Value.Length == 0) throw ZitadelAuthException.Config("projectId");
        ProjectId = projectId;
        ProjectSecret = projectSecret ?? throw ZitadelAuthException.Config("projectSecret");
        _services = services ?? throw ZitadelAuthException.Config("fetch");
        _perRequestOrigin = perRequestOrigin;
        TrustsForwardedHeaders = trustForwardedHeaders;
        _timeout = timeout ?? TimeSpan.FromSeconds(5);
        _server = server;
        _insecure = insecure;
        _foreign = foreign;
    }

    public ZitadelProjectId ProjectId { get; }
    public ZitadelSecret ProjectSecret { get; }
    public bool TrustsForwardedHeaders { get; }
    public string CookieName => CookieNames(null).Own;

    public ZitadelHostedSession ForServer(string server, bool insecure, bool? trustForwardedHeaders = null, TimeSpan? timeout = null) =>
        new(ProjectId, ProjectSecret, _services, _perRequestOrigin, trustForwardedHeaders ?? TrustsForwardedHeaders,
            timeout ?? _timeout, server, insecure, _foreign);

    /// <summary>The address of the application as the browser sees it.</summary>
    public Uri Origin(HttpRequestMessage request)
    {
        var url = request.RequestUri!;
        var scheme = url.Scheme;
        var host = url.Authority;
        string First(string name) => (Messages.Header(request, name) ?? "").Split(',')[0].Trim();
        if (TrustsForwardedHeaders)
        {
            if (First("x-forwarded-proto").ToLowerInvariant() is { Length: > 0 } proto) scheme = proto;
            if (First("x-forwarded-host") is { Length: > 0 } forwarded) host = forwarded;
        }
        return Uri.TryCreate($"{(scheme == "http" ? "http" : "https")}://{host}", UriKind.Absolute, out var found)
            ? found : new Uri(url.GetLeftPart(UriPartial.Authority));
    }

    public (string Own, string Shared) CookieNames(HttpRequestMessage? request)
    {
        var shared = Cookies.Name(ServerCookie, Secure(request));
        var escaped = new StringBuilder();
        foreach (var b in Encoding.UTF8.GetBytes(ProjectId.Value))
        {
            if (char.IsAsciiLetterOrDigit((char)b) || b is (byte)'_' or (byte)'-') escaped.Append((char)b);
            else escaped.Append(CultureInfo.InvariantCulture, $"%{b:X2}");
        }
        return ($"{shared}_{escaped}", shared);
    }

    public string Cookie(HttpRequestMessage? request, string name, string value, long? maxAge = null) =>
        Cookies.Set(name, value, maxAge, Secure(request));

    private bool Secure(HttpRequestMessage? request)
    {
        if (!_perRequestOrigin || request is null) return !_insecure;
        var origin = Origin(request);
        var host = origin.Host;
        return origin.Scheme != "http" || !Cookies.IsLoopbackHost(host);
    }

    public async Task<ZitadelOpenedSession> ProbeAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        var jar = Cookies.Read(request);
        var (own, shared) = CookieNames(request);
        var name = string.IsNullOrEmpty(jar.GetValueOrDefault(own)) ? shared : own;
        var value = jar.GetValueOrDefault(name);
        var now = _services.Clock.Now();
        if (string.IsNullOrEmpty(value) || (_foreign.TryGetValue(Crypto.Sha256(value), out var until) && now < until)) return ZitadelOpenedSession.None;
        var answer = await CallAsync(HttpMethod.Get, "sessions/me", value, null, cancellationToken).ConfigureAwait(false);
        var (kind, me) = Judge(value, answer);
        if (kind == "undecided") throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
        if (kind == "refused") return new(null, [Cookie(request, name, "", 0)]);
        if (me is null) return ZitadelOpenedSession.None;
        var id = me.SessionId.Length > 0 ? me.SessionId : Crypto.Sha256(value);
        var session = new ZitadelUserSession
        {
            Id = ZitadelSessionId.From(id),
            UserId = ZitadelUserId.From(me.UserId),
            ServerSessionId = ZitadelServerSessionId.From(id),
            Identifier = me.Identifier,
            IdentifierProperty = me.IdentifierProperty,
            Display = me.Display,
            Tokens = new(ZitadelAccessToken.From(value)) { ExpiresAt = me.ExpiresAt },
            CreatedAt = now,
            LastUsed = now,
            Clock = _services.Clock,
        };
        session.State.Origin = Origin(request).GetLeftPart(UriPartial.Authority);
        return new(session, name == shared ? [Cookie(request, own, value, Life(me))] : []);
    }

    public async Task<ZitadelUserSession?> LoadAsync(HttpRequestMessage request, CancellationToken cancellationToken = default) =>
        (await ProbeAsync(request, cancellationToken).ConfigureAwait(false)).Session;

    /// <summary>The own cookie for a token that the proxy saw being accepted.</summary>
    internal string? Copy(HttpRequestMessage request, string token, int status, string body)
    {
        var (_, me) = Judge(token, new(status, body));
        return me is null ? null : Cookie(request, CookieNames(request).Own, token, Life(me));
    }

    /// <summary>Whether the shared cookie with this value is to be cleared.</summary>
    internal async Task<bool> RetireAsync(string token, bool signOut, CancellationToken cancellationToken = default)
    {
        // A JWT-shaped shared cookie is not the one of this mode and stays.
        if (IsJwt(token)) return false;
        Answer answer;
        try { answer = await CallAsync(HttpMethod.Get, "sessions/me", token, null, cancellationToken).ConfigureAwait(false); }
        catch (ZitadelAuthException) { return false; }
        if (answer.Status == 401) return true;
        if (answer.Status is 404 or 403) return answer.Parsed()?.String("code") == "sess.not_found";
        if (answer.Status != 200 || answer.Parsed()?.String("project_id") != ProjectId.Value) return false;
        if (signOut)
        {
            try { await RevokeAsync(token, cancellationToken).ConfigureAwait(false); }
            catch (ZitadelAuthException) { /* The cookie is cleared also when ZITADEL does not answer. */ }
        }
        return true;
    }

    public async Task<IReadOnlyList<string>> SignOutAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
    {
        cancellationToken.ThrowIfCancellationRequested();
        var jar = Cookies.Read(request);
        var (own, shared) = CookieNames(request);
        var result = new List<string>();
        if (jar.GetValueOrDefault(own) is { Length: > 0 } mine)
        {
            try { await RevokeAsync(mine, cancellationToken).ConfigureAwait(false); }
            catch (ZitadelAuthException) { /* The cookie is cleared also when ZITADEL does not answer. */ }
            result.Add(Cookie(request, own, "", 0));
        }
        if (jar.GetValueOrDefault(shared) is { Length: > 0 } theirs && await RetireAsync(theirs, true, cancellationToken).ConfigureAwait(false))
            result.Add(Cookie(request, shared, "", 0));
        return result;
    }

    public Task<IReadOnlyList<string>> SaveAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
        Task.FromResult<IReadOnlyList<string>>([]);

    public async Task<IReadOnlyList<string>> EndAsync(ZitadelUserSession session, CancellationToken cancellationToken = default)
    {
        await RevokeAsync(session.Tokens.AccessToken.Reveal(), cancellationToken).ConfigureAwait(false);
        return [Cookie(null, CookieName, "", 0)];
    }

    public ZitadelMe? Me(ZitadelUserSession? session) => session is null ? null : new ZitadelMe(async (path, inProject, query, ct) =>
    {
        var values = new Dictionary<string, string>(query ?? new Dictionary<string, string>(), StringComparer.Ordinal);
        var basePath = "api/v1/platform";
        if (inProject)
        {
            var project = values.GetValueOrDefault("project_id") is { Length: > 0 } other ? other : ProjectId.Value;
            values.Remove("project_id");
            basePath = $"api/v1/projects/{Uri.EscapeDataString(project)}";
        }
        var search = values.Count > 0 ? "?" + string.Join('&', values.Select(v => $"{Uri.EscapeDataString(v.Key)}={Uri.EscapeDataString(v.Value)}")) : "";
        var answer = await SendAsync(HttpMethod.Get, $"{basePath}/{path}{search}", session.Tokens.AccessToken.Reveal(), null, ct).ConfigureAwait(false);
        return Json(answer);
    });

    private static JsonElement Json(Answer answer)
    {
        if (answer.Status is < 200 or > 299)
            throw new ZitadelAuthException(answer.Status >= 500 || answer.Status == 429 ? ZitadelErrorCode.ServerUnavailable : ZitadelErrorCode.ServerRefused);
        try
        {
            using var document = JsonDocument.Parse(answer.Body);
            return document.RootElement.Clone();
        }
        catch (JsonException) { throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused); }
    }

    private long? Life(Probed me) => me.ExpiresAt is { } end ? Math.Max(1, (long)Math.Floor((end - _services.Clock.Now()).TotalSeconds)) : null;

    private static bool IsJwt(string token)
    {
        var parts = token.Split('.');
        if (parts.Length < 3) return false;
        try
        {
            using var header = ZitadelJwt.Record(parts[0].TrimEnd('='));
            return new ZitadelClaims(header.RootElement).String("alg") is { Length: > 0 };
        }
        catch (Exception error) when (error is FormatException or JsonException or ArgumentException) { return false; }
    }

    private (string Kind, Probed? Me) Judge(string token, Answer answer)
    {
        var body = answer.Parsed();
        if (answer.Status == 401 || (answer.Status == 404 && body?.String("code") == "sess.not_found")) return ("refused", null);
        var foreign = answer.Status == 403 && body?.String("code") == "sess.project_mismatch";
        if (!foreign && (answer.Status != 200 || body is null)) return ("undecided", null);
        var now = _services.Clock.Now();
        if (foreign || body!.String("project_id") != ProjectId.Value)
        {
            // Remembered for a while, so that a session of another project is asked about once.
            foreach (var (key, until) in _foreign.ToArray())
                if (until <= now || _foreign.Count >= 1024) _foreign.TryRemove(key, out _);
            _foreign[Crypto.Sha256(token)] = now.AddMinutes(5);
            return ("anonymous", null);
        }
        DateTimeOffset? end = DateTimeOffset.TryParse(body.String("expires_at"), CultureInfo.InvariantCulture, DateTimeStyles.AssumeUniversal, out var parsed) ? parsed : null;
        var userId = body.String("user_id");
        if (string.IsNullOrEmpty(userId) || (end is { } over && !(now < over))) return ("anonymous", null);
        var user = body.Get("user") is { ValueKind: JsonValueKind.Object } u ? new ZitadelClaims(u) : null;
        return ("live", new Probed(body.String("session_id") ?? "", ProjectId.Value, userId, end,
            Claim(user, "identifier"), Claim(user, "identifier_property"), Claim(user, "display")));
        static string? Claim(ZitadelClaims? claims, string name) => claims is null ? null : Principals.Text(claims, name);
    }

    private async Task RevokeAsync(string token, CancellationToken cancellationToken)
    {
        var csrf = await CallAsync(HttpMethod.Get, "sessions/me/csrf", token, null, cancellationToken).ConfigureAwait(false);
        if (csrf.Status == 401) return;
        var proof = new ZitadelClaims(Json(csrf)).String("csrf_token") ?? "";
        var ended = await CallAsync(HttpMethod.Delete, "sessions/me", token, proof, cancellationToken).ConfigureAwait(false);
        if (ended.Status >= 300 && ended.Status is not (401 or 404)) throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
    }

    private Task<Answer> CallAsync(HttpMethod method, string path, string token, string? csrf, CancellationToken cancellationToken) =>
        SendAsync(method, $"api/v1/projects/{Uri.EscapeDataString(ProjectId.Value)}/{path}", token, csrf, cancellationToken);

    private async Task<Answer> SendAsync(HttpMethod method, string path, string token, string? csrf, CancellationToken cancellationToken)
    {
        if (_server is null) throw ZitadelAuthException.Config("server");
        try
        {
            using var request = new HttpRequestMessage(method, $"{_server.TrimEnd('/')}/{path}");
            if (!request.Headers.TryAddWithoutValidation("cookie", $"__Host-{ServerCookie}={token}")) throw new FormatException("cookie");
            if (csrf is not null) request.Headers.TryAddWithoutValidation("x-zitadel-csrf", csrf);
            var (response, body) = await _services.SendAsync(request, cancellationToken, _timeout).ConfigureAwait(false);
            return new((int)response.StatusCode, body);
        }
        catch (Exception cause)
        {
            cancellationToken.ThrowIfCancellationRequested();
            throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable, cause: cause);
        }
    }
}
