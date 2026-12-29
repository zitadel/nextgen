using System.Net;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class StoredSessionSpec
{
    [Fact]
    public async Task IsGoneAfterLogoutEvenWithTheOldCookie()
    {
        await using var app = await App.StartAsync(options: new() { SessionSource = App.Stored() }, map: Protect);
        await app.GetAsync("/orders");
        var cookie = app.Cookies();
        await app.Stay.PostAsync(app.Url + "/auth/logout", new FormUrlEncodedContent(new Dictionary<string, string>()));
        var again = await app.SendAsync(HttpMethod.Get, "/orders", cookie);
        Assert.Equal(HttpStatusCode.Found, again.StatusCode);
    }

    [Fact]
    public async Task Answers503AndKeepsTheCookie()
    {
        var store = new FailingStore(new ZitadelMemoryStore());
        var source = new ZitadelStoredSession(new ZitadelSealer([ZitadelSecret.From(App.Seal)]), new(TimeSpan.FromHours(1), TimeSpan.FromHours(2)), store, secure: false);
        await using var app = await App.StartAsync(options: new() { SessionSource = source }, map: Protect);
        await app.GetAsync("/orders");
        store.Down = true;
        var response = await app.SendAsync(HttpMethod.Get, "/orders", app.Cookies());
        Assert.Equal(HttpStatusCode.ServiceUnavailable, response.StatusCode);
        Assert.False(response.Headers.Contains("set-cookie"));
    }

    [Fact]
    public async Task ForgetsASessionThatTheStoreNoLongerHolds()
    {
        await using var app = await App.StartAsync(options: new() { SessionSource = App.Stored() }, map: Protect);
        await app.GetAsync("/orders");
        var cookie = app.Cookies();
        await using var other = await App.StartAsync(options: new() { SessionSource = App.Stored() }, map: Protect);
        var response = await other.SendAsync(HttpMethod.Get, "/orders", cookie);
        Assert.Equal(HttpStatusCode.Found, response.StatusCode);
    }
}

/// <summary>A store that answers as the memory store does until it is taken down.</summary>
public sealed class FailingStore(IZitadelUserSessionStore inner) : IZitadelUserSessionStore
{
    public volatile bool Down;

    public Task CreateAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) =>
        inner.CreateAsync(record, cancellationToken);

    public Task<ZitadelUserSessionRecord?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) =>
        Down ? throw new InvalidOperationException("the store is down") : inner.ReadAsync(id, cancellationToken);

    public Task<bool> UpdateIfPresentAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) =>
        inner.UpdateIfPresentAsync(record, cancellationToken);

    public Task DeleteAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) =>
        inner.DeleteAsync(id, cancellationToken);
}
