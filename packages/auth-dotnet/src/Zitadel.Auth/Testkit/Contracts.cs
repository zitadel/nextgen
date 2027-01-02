using System.Text;
using System.Text.Json;

namespace Zitadel.Auth;

/// <summary>One case of a contract kit. Run it with any test framework.</summary>
public sealed record ZitadelContractCase(string Name, Func<Task> RunAsync);

internal static class Expect
{
    public static void Equal<T>(T actual, T expected, string what)
    {
        if (!EqualityComparer<T>.Default.Equals(actual, expected))
            throw new InvalidOperationException($"{what}: expected {expected}, got {actual}");
    }
}

/// <summary>A store that can also end sessions by user or server session.</summary>
public interface IZitadelIndexedStore : IZitadelUserSessionStore, IZitadelSessionIndex;

/// <summary>Tests that every implementation of a port must pass. Run the cases with any test framework.</summary>
public static class ZitadelContracts
{
    private static void Check(bool passed, string what)
    {
        if (!passed) throw new InvalidOperationException(what);
    }

    private static async Task<string?> RefusedAsync(Func<Task> work)
    {
        try
        {
            await work().ConfigureAwait(false);
            return null;
        }
        catch (ZitadelAuthException error) { return error.Code; }
        catch (Exception) { return ""; }
    }

    private static string Unique(string name) => $"contract:{Guid.NewGuid()}:{name}";
    private static IReadOnlyList<ZitadelContractCase> One(string name, Func<Task> run) => [new(name, run)];

    public static IReadOnlyList<ZitadelContractCase> Cache(Func<IZitadelCache> create) =>
    [
        new("does not find a missing key", async () => Check(await create().GetAsync(Unique("missing")) is null, "a missing key")),
        new("gives a value until it expires", async () =>
        {
            var cache = create();
            var key = Unique("value");
            await cache.PutAsync(key, "v", TimeSpan.FromSeconds(1));
            Check(await cache.GetAsync(key) == "v", "the value is lost");
            await Task.Delay(1100);
            Check(await cache.GetAsync(key) is null, "the value does not expire");
        }),
        new("lets one of 1,000 parallel adds win", async () =>
        {
            var cache = create();
            var key = Unique("add");
            var added = await Task.WhenAll(Enumerable.Range(0, 1000)
                .Select(_ => Task.Run(async () => await cache.AddIfAbsentAsync(key, TimeSpan.FromSeconds(60)))));
            Check(added.Count(a => a) == 1, "not exactly one add won");
        }),
        new("adds exactly the limit of 100 parallel keys of one owner", async () =>
        {
            var cache = create();
            var quota = new ZitadelQuota(Unique("owner"), 10);
            var outcomes = await Task.WhenAll(Enumerable.Range(0, 100)
                .Select(_ => Task.Run(async () => await cache.AddWithinLimitAsync(Unique("key"), TimeSpan.FromSeconds(60), quota))));
            Check(outcomes.Count(one => one == ZitadelAddOutcome.Added) == 10, "not exactly the limit");
            Check(outcomes.Count(one => one == ZitadelAddOutcome.OverLimit) == 90, "not over the limit");
        }),
        new("finds a present key at the limit and keeps other owners free", async () =>
        {
            var cache = create();
            var key = Unique("key");
            var minute = TimeSpan.FromSeconds(60);
            var quota = new ZitadelQuota(Unique("owner"), 1);
            Check(await cache.AddWithinLimitAsync(key, minute, quota) == ZitadelAddOutcome.Added, "not added");
            Check(await cache.AddWithinLimitAsync(key, minute, quota) == ZitadelAddOutcome.Present, "a repeat is not found");
            Check(await cache.AddWithinLimitAsync(Unique("key"), minute, quota) == ZitadelAddOutcome.OverLimit, "the limit does not hold");
            Check(await cache.AddWithinLimitAsync(key, minute, quota) == ZitadelAddOutcome.Present, "a used key was removed");
            var other = new ZitadelQuota(Unique("owner"), 1);
            Check(await cache.AddWithinLimitAsync(Unique("key"), minute, other) == ZitadelAddOutcome.Added, "another owner is refused");
        }),
        new("does not count an expired key", async () =>
        {
            var cache = create();
            var second = TimeSpan.FromSeconds(1);
            var quota = new ZitadelQuota(Unique("owner"), 1);
            await cache.AddWithinLimitAsync(Unique("key"), second, quota);
            await Task.Delay(1100);
            Check(await cache.AddWithinLimitAsync(Unique("key"), second, quota) == ZitadelAddOutcome.Added, "no room");
        }),
    ];

    public static IReadOnlyList<ZitadelContractCase> Locker(Func<IZitadelLocker> create)
    {
        var time = TimeSpan.FromSeconds(60);
        return
        [
            new("runs every job and never two at once", async () =>
            {
                var locker = create();
                var key = Unique("lock");
                int running = 0, most = 0, ran = 0;
                await Task.WhenAll(Enumerable.Range(0, 200).Select(_ => locker.WithLockAsync(key, async _ =>
                {
                    most = Math.Max(most, Interlocked.Increment(ref running));
                    await Task.Yield();
                    Interlocked.Increment(ref ran);
                    Interlocked.Decrement(ref running);
                    return true;
                }, time, time)));
                Check(most == 1, "two jobs ran at once");
                Check(ran == 200, "a job did not run");
            }),
            new("keeps the error of the job", async () =>
            {
                var wanted = new InvalidOperationException("job failed");
                Exception? found = null;
                try { await create().WithLockAsync<bool>(Unique("lock"), _ => Task.FromException<bool>(wanted), time, time); }
                catch (Exception error) { found = error; }
                Check(ReferenceEquals(found, wanted), "the error of the job is lost");
            }),
        ];
    }

    private static void Verifies(IZitadelAlgorithm algorithm, ZitadelPublicKey key, byte[] data, byte[] signature)
    {
        Check(algorithm.Name is not ("" or "none"), "the name");
        Check(algorithm.Verify(key, data, signature), "a valid signature is refused");
        var changed = signature.ToArray();
        changed[changed.Length / 2] ^= 1;
        Check(!algorithm.Verify(key, data, changed), "a changed signature passes");
        Check(!algorithm.Verify(key, [.. data, 120], signature), "changed data passes");
        Check(!algorithm.Verify(key, data, []), "an empty signature passes");
    }

    public static IReadOnlyList<ZitadelContractCase> Algorithm(IZitadelAlgorithm algorithm, ZitadelPublicKey key, byte[] data, byte[] signature) =>
        One("accepts only the signature of the data", () =>
        {
            Verifies(algorithm, key, data, signature);
            return Task.CompletedTask;
        });

    public static IReadOnlyList<ZitadelContractCase> Signer(Func<IZitadelSigner> create,
        IReadOnlyList<IZitadelAlgorithm>? algorithms = null) => One("signs what its public key verifies", async () =>
    {
        var signer = create();
        var data = Encoding.UTF8.GetBytes("header.payload");
        var signature = await signer.SignAsync(data);
        var key = signer.PublicKey();
        var algorithm = (algorithms ?? ZitadelStandardAlgorithms.All).FirstOrDefault(a => a.Name == key.Algorithm);
        Check(algorithm is not null, $"unknown algorithm {key.Algorithm}");
        Verifies(algorithm!, key, data, signature);
    });

    public static IReadOnlyList<ZitadelContractCase> Decrypter(Func<IZitadelDecrypter> create, string jwe, string plaintext) =>
        One("opens its token and no changed one", async () =>
        {
            var decrypter = create();
            Check(await decrypter.DecryptAsync(jwe) == plaintext, "another text");
            var at = jwe.LastIndexOf('.') + 3;
            var changed = $"{jwe[..at]}{(jwe[at] == 'A' ? 'B' : 'A')}{jwe[(at + 1)..]}";
            foreach (var bad in new[] { changed, "a.b.c.d.e", "" })
                Check(await RefusedAsync(async () => await decrypter.DecryptAsync(bad)) is not null, "a changed token opens");
        });

    public static IReadOnlyList<ZitadelContractCase> Credential(Func<IZitadelCredential> create) => One("adds its proof and never changes its input", async () =>
    {
        var credential = create();
        const string url = "https://id.example.com/oauth/v2/token";
        var body = new Dictionary<string, string> { ["grant_type"] = "client_credentials" };
        var headers = new Dictionary<string, string>();
        for (var round = 0; round < 2; round++)
        {
            var result = await credential.AuthenticateAsync(new ZitadelTokenRequest(url, headers, body));
            Check(result.Url == url && result.Body.ContainsKey("grant_type"), "the request is lost");
            Check(body.Count == 1 && headers.Count == 0, "the input is changed");
        }
    });

    public static IReadOnlyList<ZitadelContractCase> ProofSender(Func<IZitadelProofSender> create) => One("adds a proof and keeps the request", async () =>
    {
        const string url = "https://api.example.com/orders?page=1";
        using var request = new HttpRequestMessage(HttpMethod.Post, url) { Content = new StringContent("""{"a":1}""") };
        var before = request.Headers.ToString() + request.Content.Headers;
        await create().ProveAsync(request, ZitadelAccessToken.From("access"), "nonce");
        Check(request.Method == HttpMethod.Post && request.RequestUri!.AbsoluteUri == url, "the request is changed");
        Check(request.Headers.ToString() + request.Content.Headers != before, "no proof is added");
        Check(await request.Content.ReadAsStringAsync() == """{"a":1}""", "the body is lost");
    });

    public static IReadOnlyList<ZitadelContractCase> ProofChecker(Func<IZitadelProofChecker> create, ZitadelClaims claims,
        Func<Task<HttpRequestMessage>> proven) => One("accepts only a valid proof", async () =>
    {
        var checker = create();
        await checker.CheckAsync(await proven(), claims);
        var changed = await proven();
        changed.Method = HttpMethod.Delete;
        foreach (var request in new[] { changed, new HttpRequestMessage(HttpMethod.Get, "https://api.example.com/") })
        {
            var code = await RefusedAsync(() => checker.CheckAsync(request, claims));
            Check(!string.IsNullOrEmpty(code), "a request passes or fails without a code");
        }
    });

    public static IReadOnlyList<ZitadelContractCase> AuthorizeStep(Func<IZitadelAuthorizeStep> create) => One("accepts its own answer and keeps parameters", async () =>
    {
        var step = create();
        var result = await step.PrepareAsync(new([new("client_id", "app")]));
        Check(result.Params.Any(p => p.Key == "client_id" && p.Value == "app"), "a parameter is lost");
        await step.AcceptAsync(new([new("code", "c"), new("state", result.State)], result.State, result.Nonce, result.Verifier,
            "https://id.example.com", false));
    });

    public static IReadOnlyList<ZitadelContractCase> Grant(Func<IZitadelGrant> create) => One("names its grant type and no client", async () =>
    {
        var grant = create();
        for (var round = 0; round < 2; round++)
        {
            var parameters = await grant.ParametersAsync();
            Check(parameters.Any(p => p.Key == "grant_type" && p.Value.Length > 0), "no grant_type");
            foreach (var name in new[] { "client_id", "client_secret", "client_assertion" })
                Check(parameters.All(p => p.Key != name), $"the credential adds {name}, and the grant does not");
        }
    });

    public static IReadOnlyList<ZitadelContractCase> TokenSource(Func<IZitadelTokenSource> create) => One("gives a token each time", async () =>
    {
        var source = create();
        for (var round = 0; round < 2; round++) Check((await source.TokenAsync()).Reveal() != "", "no token");
    });

    public static IReadOnlyList<ZitadelContractCase> LoginHook(Func<IZitadelLoginHook> create) => One("keeps the user or refuses with a code", async () =>
    {
        var session = ZitadelFakes.User();
        ZitadelUserSession? result = null;
        var code = await RefusedAsync(async () => result = await create().AfterLoginAsync(session));
        if (code is null) Check(result?.UserId == session.UserId && result.Id == session.Id, "another session");
        else Check(code != "", "a refusal has a code, such as login_refused");
    });

    private static HttpRequestMessage WithCookies(IReadOnlyList<string> cookies)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, "https://app.example.com/");
        var kept = cookies.Select(c => c.Split(';')[0]).Where(p => !p.EndsWith('=')).ToList();
        if (kept.Count > 0) request.Headers.TryAddWithoutValidation("cookie", string.Join("; ", kept));
        return request;
    }

    public static IReadOnlyList<ZitadelContractCase> SessionSource(Func<IZitadelUserSessionSource> create) => One("saves, loads and ends a session", async () =>
    {
        var source = create();
        Check(await source.LoadAsync(WithCookies([])) is null, "a session without a cookie");
        var user = ZitadelFakes.User();
        var cookies = await source.SaveAsync(user);
        Check(cookies.Count > 0, "no cookie");
        foreach (var cookie in cookies)
        {
            Check(cookie.Contains("; HttpOnly", StringComparison.OrdinalIgnoreCase) && cookie.Contains("; Path=/;", StringComparison.OrdinalIgnoreCase), "cookie attributes");
            Check(!cookie.Contains("; Domain=", StringComparison.OrdinalIgnoreCase), "a cookie for a domain");
        }
        var loaded = await source.LoadAsync(WithCookies(cookies));
        Check(loaded?.UserId == user.UserId, "the session is not loaded");
        var ended = await source.EndAsync(loaded!);
        Check(ended.Any(c => c.Contains("; Max-Age=0", StringComparison.OrdinalIgnoreCase)), "the cookie is not cleared");
    });

    private static ZitadelUserSessionRecord Record(string id) => new(ZitadelSessionId.From(Unique(id)), ZitadelUserId.From(Unique("user")),
        ZitadelServerSessionId.From(Unique($"sid-{id}")), "sealed", DateTimeOffset.UtcNow.AddHours(1));

    public static IReadOnlyList<ZitadelContractCase> SessionStore(Func<IZitadelUserSessionStore> create) => One("never brings a deleted session back", async () =>
    {
        var store = create();
        var first = Record("one");
        Check(await store.ReadAsync(first.Id) is null, "a record that was never created");
        Check(!await store.UpdateIfPresentAsync(first), "updated a missing record");
        await store.CreateAsync(first);
        var found = await store.ReadAsync(first.Id);
        Check(found?.UserId == first.UserId && found.Data == "sealed", "the record is lost");
        Check(await store.UpdateIfPresentAsync(first with { Data = "renewed" }), "no update");
        Check((await store.ReadAsync(first.Id))?.Data == "renewed", "the update is lost");
        await store.DeleteAsync(first.Id);
        await store.DeleteAsync(first.Id);
        Check(!await store.UpdateIfPresentAsync(first), "updated a deleted session");
        Check(await store.ReadAsync(first.Id) is null, "the session is back");
    });

    public static IReadOnlyList<ZitadelContractCase> SessionIndex(Func<IZitadelIndexedStore> create) => One("deletes by server session and by user", async () =>
    {
        var store = create();
        var first = Record("one");
        var second = Record("two") with { UserId = first.UserId };
        var other = Record("other");
        foreach (var each in new[] { first, second, other }) await store.CreateAsync(each);
        async Task<string> LeftAsync()
        {
            var text = "";
            foreach (var each in new[] { first, second, other }) text += await store.ReadAsync(each.Id) is null ? "0" : "1";
            return text;
        }
        await store.DeleteByServerSessionAsync(first.ServerSessionId!.Value);
        Check(await LeftAsync() == "011", "by server session");
        await store.DeleteByUserAsync(first.UserId);
        Check(await LeftAsync() == "001", "by user");
        await store.DeleteByUserAsync(ZitadelUserId.From(Unique("nobody")));
    });

    public static IReadOnlyList<ZitadelContractCase> LogoutReceiver(Func<IZitadelLogoutReceiver> create) => One("refuses what is not a logout message", async () =>
    {
        var receiver = create();
        const string url = "https://app.example.com/auth/backchannel-logout";
        HttpRequestMessage Form(string body) => new(HttpMethod.Post, url)
        {
            Content = new StringContent(body, Encoding.UTF8, "application/x-www-form-urlencoded"),
        };
        foreach (var request in new[] { new HttpRequestMessage(HttpMethod.Get, url), Form(""), Form("logout_token=nonsense"), Form("logout_token=eyJhbGciOiJub25lIn0.e30.") })
            Check((int)(await receiver.ReceiveAsync(request)).StatusCode >= 400, "accepted");
    });

    public static IReadOnlyList<ZitadelContractCase> TokenVerifier(Func<IZitadelTokenVerifier> create, ZitadelAccessToken valid, ZitadelExpectation want) =>
        One("accepts a token for its audience only", async () =>
        {
            var verifier = create();
            Check((await verifier.VerifyAsync(valid, want)).Id.Value != "", "no principal");
            var other = want with { Audiences = [ZitadelAudience.From("https://another.example.com")] };
            Check(await RefusedAsync(() => verifier.VerifyAsync(valid, other)) is not null, "a token for another audience passes");
            var code = await RefusedAsync(() => verifier.VerifyAsync(ZitadelAccessToken.From("nonsense"), want));
            Check(!string.IsNullOrEmpty(code), "nonsense passes or fails without a code");
        });

    public static IReadOnlyList<ZitadelContractCase> Decider(Func<IZitadelDecider> create, IReadOnlyList<ZitadelQuestion> questions) =>
        One("answers each question the same way each time", async () =>
        {
            var decider = create();
            Check((await decider.DecideAsync([])).Count == 0, "an answer without a question");
            var first = await decider.DecideAsync(questions);
            Check(first.Count == questions.Count, "not one answer for each question");
            Check((await decider.DecideAsync(questions)).SequenceEqual(first), "changes");
        });

    public static IReadOnlyList<ZitadelContractCase> Guard(Func<IZitadelGuard> create) => One("lets no request pass without a caller", async () =>
    {
        var guard = create();
        foreach (var method in new[] { HttpMethod.Get, HttpMethod.Post })
        {
            var result = await guard.DecideAsync(new HttpRequestMessage(method, "https://app.example.com/private"));
            Check(result is not ZitadelProceed, $"{method} passes without a caller");
        }
    });

    public static IReadOnlyList<ZitadelContractCase> Dialect(Func<IZitadelDialect> create) => One("reads the caller of the claims", async () =>
    {
        var dialect = create();
        var token = ZitadelAccessToken.From("t");
        using var ada = JsonDocument.Parse("""{"sub":"ada"}""");
        using var none = JsonDocument.Parse("{}");
        Check(dialect.Principal(new ZitadelClaims(ada.RootElement), token).Id.Value == "ada", "another caller");
        var claims = new ZitadelClaims(none.RootElement);
        Check(await RefusedAsync(() => Task.FromResult(dialect.Principal(claims, token))) is not null, "claims without sub give a caller");
        Check(dialect.Scopes(null, null, []).All(s => s.Value != ""), "an empty scope");
    });

    public static IReadOnlyList<ZitadelContractCase> Clock(Func<IZitadelClock> create) => One("never goes back", async () =>
    {
        var clock = create();
        var first = clock.Now();
        await Task.Delay(5);
        Check(clock.Now() >= first, "the time goes back");
    });
}
