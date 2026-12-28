using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class SourcesTest
{
    private static readonly ZitadelLifetime Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));

    private static HttpRequestMessage Cookie(string value)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, "https://app.example.com/");
        request.Headers.TryAddWithoutValidation("cookie", value);
        return request;
    }

    [Fact]
    public async Task CookieVectors()
    {
        var file = Vectors.Load("cookie");
        var payload = file["payloads"]!.AsArray().Single(p => p!["name"].Text() == "session")!;
        var source = new ZitadelCookieSession(new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]), Lifetime,
            Vectors.Clock(payload["now"]!.GetValue<long>()));
        var session = await source.LoadAsync(Cookie($"__Host-zitadel-session={payload["sealed"].Text()}"));
        Assert.Equal("ada", session!.UserId.Value);
        Assert.Equal("acme", session.Team?.Value);
        Assert.Equal("access-1", session.AccessToken().Reveal());
        Assert.Equal("refresh-1", session.ResourceTokens[ZitadelResourceUrl.From("https://api.example.com")].RefreshToken!.Reveal());
    }

    [Fact]
    public async Task CookieVectorPayloadsAndChunks()
    {
        var file = Vectors.Load("cookie");
        var sealer = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]);
        foreach (var (at, one) in file["payloads"]!.AsArray().Index())
        {
            var plain = sealer.Open(one!["purpose"].Text(), one["sealed"].Text());
            Assert.True(JsonNode.DeepEquals(one["json"], JsonNode.Parse(plain!)), one["name"].Text());
            Ran.Case("cookie", "payloads", at);
        }
        var size = file["chunkSize"]!.GetValue<int>();
        var clock = new ZitadelFixedClock();
        var source = new ZitadelCookieSession(sealer, Lifetime, clock);
        ZitadelUserSession Large(int length) => ZitadelFakes.User(clock) with
        {
            Claims = new ZitadelClaims(new JsonObject { ["large"] = new string('x', length) }.Element()),
        };
        var cookies = await source.SaveAsync(Large(2 * size));
        Assert.True(cookies.Count >= 3);
        Assert.StartsWith("__Host-zitadel-session.1=", cookies[0]);
        Assert.Equal(size, cookies[0].Split(';')[0].Split('=')[1].Length);
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(() => source.SaveAsync(Large(size * file["maxChunks"]!.GetValue<int>())));
        Assert.Equal("session_too_large", error.Code);
    }

    [Fact]
    public void ResourceVectorSession()
    {
        var file = Vectors.Load("resources");
        var one = file["payloads"]!.AsArray().First(p => p!["purpose"].Text() == "session")!;
        var plain = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]).Open("session", one["sealed"].Text())!;
        var session = ZitadelUserSession.Decode(plain, new ZitadelFixedClock())!;
        Assert.True(JsonNode.DeepEquals(one["json"]!["resources"], JsonNode.Parse(session.Encode())!["resources"]));
        var payloads = file["payloads"]!.AsArray().ToList();
        Ran.Case("resources", "payloads", payloads.FindIndex(p => p!["purpose"].Text() == "session"));
    }

    private static ZitadelHostedSession Hosted(string project, ZitadelServices services) =>
        new(ZitadelProjectId.From(project), ZitadelSecret.From("x"), services);

    [Fact]
    public async Task ProbeVectors()
    {
        foreach (var (at, one) in Vectors.List("hosted", "probe").Index())
        {
            var (status, body) = (one!["status"]!.GetValue<int>(), one["body"]);
            var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(body is JsonValue v && v.TryGetValue(out string? s) ? s : body?.ToJsonString() ?? "", status))));
            var hosted = Hosted("abc", services).ForServer("https://zitadel.example.com", false);
            var own = hosted.CookieNames(null).Own;
            string got;
            try
            {
                var opened = await hosted.ProbeAsync(Cookie($"{own}=tok"));
                got = opened.Session?.UserId.Value == "ada" ? "live"
                    : opened.Cookies.FirstOrDefault()?.StartsWith($"{own}=; Path=/; Max-Age=0", StringComparison.Ordinal) == true ? "refused" : "anonymous";
            }
            catch (ZitadelAuthException error) when (error.Code == "server_unavailable") { got = "undecided"; }
            Assert.True(one["verdict"].Text() == got, $"{one["name"]}: {got}");
            Ran.Case("hosted", "probe", at);
        }
    }

    [Fact]
    public void CookieNameVectors()
    {
        foreach (var (at, one) in Vectors.List("hosted", "cookieNames").Index())
        {
            var hosted = Hosted(one!["project"].Text(), new ZitadelServices())
                .ForServer("https://zitadel.example.com", !one["secure"]!.GetValue<bool>());
            Assert.Equal((one["name"].Text(), one["shared"].Text()), hosted.CookieNames(null));
            Ran.Case("hosted", "cookieNames", at);
        }
    }

    private static HttpRequestMessage Sent(IReadOnlyList<string> cookies) => Cookie(string.Join("; ",
        cookies.Where(c => !c.Contains("Max-Age=0", StringComparison.Ordinal)).Select(c => c.Split(';')[0])));

    private static readonly ZitadelSealer Sealed = new([ZitadelSecret.From(new string('a', 32))]);
    private static readonly ZitadelLifetime Short = new(TimeSpan.FromMinutes(10), TimeSpan.FromHours(1));

    private static (ZitadelFixedClock Clock, ZitadelCookieSession Source) CookieSource(bool secure = true)
    {
        var clock = new ZitadelFixedClock();
        return (clock, new(Sealed, Short, clock, secure));
    }

    private static ZitadelClaims Big(int length) => new(new JsonObject { ["big"] = new string('x', length) }.Element());
    private static ZitadelClaims NoClaims => new(new JsonObject().Element());
    private static int Count(IReadOnlyList<string> cookies, string pattern) => cookies.Count(c => System.Text.RegularExpressions.Regex.IsMatch(c, pattern));

    [Fact]
    public async Task CookieChunksAndLimit()
    {
        var (clock, source) = CookieSource();
        var large = await source.SaveAsync(ZitadelFakes.User(clock) with { Claims = Big(6000) }, TestContext.Current.CancellationToken);
        Assert.Equal(3, Count(large, @"session\.\d=[^;]"));
        var loaded = (await source.LoadAsync(Sent(large), TestContext.Current.CancellationToken))!;
        Assert.Equal(6000, loaded.Claims.String("big")!.Length);
        var small = await source.SaveAsync(loaded with { Claims = NoClaims }, TestContext.Current.CancellationToken);
        Assert.Equal(3, small.Count(c => c.Contains("Max-Age=0", StringComparison.Ordinal)));

        var login = await source.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken);
        Assert.Equal(9, Count(login, @"session\.\d=;"));
        var again = (await source.LoadAsync(Sent(login), TestContext.Current.CancellationToken))!;
        Assert.Equal(10, (await source.EndAsync(again, TestContext.Current.CancellationToken)).Count);
        await Support.CodeAsync("session_too_large", () => source.SaveAsync(ZitadelFakes.User(clock) with { Claims = Big(40_000) }));
    }

    [Fact]
    public async Task CookieEnds()
    {
        foreach (var seconds in new[] { 600, 3600 })
        {
            var (clock, source) = CookieSource();
            var cookies = await source.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken);
            clock.Advance(TimeSpan.FromSeconds(seconds));
            Assert.Null(await source.LoadAsync(Sent(cookies), TestContext.Current.CancellationToken));
        }
        Assert.Null(await CookieSource().Source.LoadAsync(Cookie("__Host-zitadel-session=abc"), TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task CookieRoundTrip()
    {
        var (clock, source) = CookieSource();
        var cookies = await source.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken);
        Assert.Matches("^__Host-zitadel-session=.*; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure$", cookies[0]);
        Assert.Equal("user-1", (await source.LoadAsync(Sent(cookies), TestContext.Current.CancellationToken))!.UserId.Value);
        var (plainClock, plain) = CookieSource(false);
        var cookie = (await plain.SaveAsync(ZitadelFakes.User(plainClock), TestContext.Current.CancellationToken))[0];
        Assert.StartsWith("zitadel-session=", cookie, StringComparison.Ordinal);
        Assert.DoesNotContain("Secure", cookie, StringComparison.Ordinal);
        var session = ZitadelFakes.User(clock) with { Team = ZitadelTeamId.From("t"), Amr = ["mfa"] };
        Assert.Equal(session.Encode(), ZitadelUserSession.Decode(session.Encode(), clock)!.Encode());
        Assert.DoesNotContain("fake-access-token", session.ToString(), StringComparison.Ordinal);
        Assert.DoesNotContain("fake-access-token", System.Text.Json.JsonSerializer.Serialize(session), StringComparison.Ordinal);
        Assert.Null(ZitadelUserSession.Decode("junk", clock));
    }

    private sealed class DownStore : IZitadelUserSessionStore
    {
        public Task CreateAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) => throw new InvalidOperationException("down");
        public Task<ZitadelUserSessionRecord?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) => Task.FromResult<ZitadelUserSessionRecord?>(null);
        public Task<bool> UpdateIfPresentAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) => Task.FromResult(false);
        public Task DeleteAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) => Task.CompletedTask;
        public Task DeleteByUserAsync(ZitadelUserId id, CancellationToken cancellationToken = default) => Task.CompletedTask;
    }

    [Fact]
    public async Task StoredSession()
    {
        var clock = new ZitadelFixedClock();
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(Sealed, Short, store, clock);
        var session = ZitadelFakes.User(clock);
        var cookies = await source.SaveAsync(session, TestContext.Current.CancellationToken);
        Assert.True(cookies[0].Length < 200);
        Assert.Equal("user-1", (await source.LoadAsync(Sent(cookies), TestContext.Current.CancellationToken))!.UserId.Value);
        await store.DeleteByUserAsync(session.UserId, TestContext.Current.CancellationToken);
        Assert.Null(await source.LoadAsync(Sent(cookies), TestContext.Current.CancellationToken));
        await Support.CodeAsync("login_required", () => source.SaveAsync(session));
        var other = ZitadelFakes.User(clock);
        await source.SaveAsync(other, TestContext.Current.CancellationToken);
        await source.EndAsync(other, TestContext.Current.CancellationToken);
        Assert.Null(await store.ReadAsync(other.Id, TestContext.Current.CancellationToken));
        await Support.CodeAsync("store_unavailable", () => new ZitadelStoredSession(Sealed, Short, new DownStore(), clock).SaveAsync(ZitadelFakes.User(clock)));
    }

    private const string Own = "__Host-zitadel_session_abc";
    private const string Shared = "__Host-zitadel_session";
    private const string Live = """{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z","user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}}""";

    private static (ZitadelHostedSession Source, List<string> Calls) Server(int status = 200, string body = Live)
    {
        var calls = new List<string>();
        var services = new ZitadelServices(new Stub(r =>
        {
            calls.Add($"{r.Method} {r.RequestUri!.AbsolutePath}");
            if (r.RequestUri.AbsolutePath.EndsWith("/csrf", StringComparison.Ordinal)) return Task.FromResult(Stub.Json("""{"csrf_token":"c"}"""));
            if (r.Method == HttpMethod.Delete)
                return Task.FromResult(new HttpResponseMessage(r.Headers.TryGetValues("x-zitadel-csrf", out var v) && v.Single() == "c"
                    ? System.Net.HttpStatusCode.NoContent : System.Net.HttpStatusCode.Forbidden));
            return Task.FromResult(Stub.Json(body, status));
        }));
        return (Hosted("abc", services).ForServer("https://zitadel.example.com", false), calls);
    }

    private static Task<ZitadelOpenedSession> Open(ZitadelHostedSession source, string cookie) => new ZitadelSessions(source).OpenAsync(Cookie(cookie));

    [Fact]
    public async Task AHostedSessionNamesItsUser()
    {
        var opened = await Open(Server().Source, $"{Own}=tok");
        Assert.Empty(opened.Cookies);
        var session = opened.Session!;
        Assert.Equal(("ada", "ada@example.com", "email", "Ada", "tok"),
            (session.UserId.Value, session.Identifier, session.IdentifierProperty, session.Display, session.AccessToken().Reveal()));
    }

    [Fact]
    public async Task AServerThatIsNotReachedDecidesNothing()
    {
        var source = Hosted("abc", new ZitadelServices(new Stub(_ => throw new HttpRequestException("down")))).ForServer("https://zitadel.example.com", false);
        await Support.CodeAsync("server_unavailable", () => Open(source, $"{Own}=tok"));
    }

    [Fact]
    public async Task ASessionOfAnotherProjectIsAskedOnce()
    {
        var (source, calls) = Server(403, """{"code":"sess.project_mismatch"}""");
        var copy = source.ForServer("https://zitadel.example.com", false);
        foreach (var one in new[] { source, copy, source })
        {
            var opened = await Open(one, $"{Shared}=console");
            Assert.Null(opened.Session);
            Assert.Empty(opened.Cookies);
        }
        Assert.Single(calls);
    }

    [Fact]
    public async Task ASharedSessionIsCopiedToTheCookieOfTheApplication()
    {
        var opened = await Open(Server().Source, $"{Shared}=tok");
        Assert.Equal("ada", opened.Session!.UserId.Value);
        Assert.Matches($"^{Own}=tok; Path=/; Max-Age=[1-9]\\d*; HttpOnly; SameSite=Lax; Secure$", Assert.Single(opened.Cookies));
        var endless = Live.Replace("\"expires_at\":\"2100-01-01T00:00:00Z\",", "", StringComparison.Ordinal);
        Assert.Equal([$"{Own}=tok; Path=/; HttpOnly; SameSite=Lax; Secure"], (await Open(Server(200, endless).Source, $"{Shared}=tok")).Cookies);
    }

    [Fact]
    public async Task OnlyARefusedSharedCookieIsCleared() =>
        Assert.Equal([$"{Shared}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"], (await Open(Server(401).Source, $"{Shared}=dead")).Cookies);

    [Fact]
    public void TheCookieNameFollowsTheRequest()
    {
        foreach (var (url, header, trust, want) in new[]
        {
            ("http://localhost:3000/", false, false, "zitadel_session_abc"), ("http://app.example.com/", false, false, Own),
            ("http://localhost:3000/", true, false, "zitadel_session_abc"), ("http://localhost:3000/", true, true, Own),
        })
        {
            var services = new ZitadelServices();
            var source = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("x"), services, perRequestOrigin: true, trustForwardedHeaders: trust)
                .ForServer("https://zitadel.example.com", false, trust);
            var request = header ? Support.Get(url, ("x-forwarded-proto", "https")) : Support.Get(url);
            Assert.Equal(want, source.CookieNames(request).Own);
        }
    }

    [Fact]
    public async Task SignOutEndsTheSessionWithItsCSRFToken()
    {
        var (source, calls) = Server();
        Assert.Equal([$"{Own}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"], await source.SignOutAsync(Cookie($"{Own}=tok"), TestContext.Current.CancellationToken));
        Assert.Contains("DELETE /api/v1/projects/abc/sessions/me", calls);
        var (other, sent) = Server();
        var session = (await other.LoadAsync(Cookie($"{Own}=tok"), TestContext.Current.CancellationToken))!;
        Assert.Contains($"{Own}=; Path=/; Max-Age=0", (await other.EndAsync(session, TestContext.Current.CancellationToken))[0], StringComparison.Ordinal);
        Assert.Contains("DELETE /api/v1/projects/abc/sessions/me", sent);
        Assert.Empty(await other.SaveAsync(session, TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task SignOutRetiresTheSharedSessionOfTheProject()
    {
        foreach (var (status, body, token, cleared) in new[]
        {
            (200, Live, "other", 2), (401, "{}", "other", 2), (403, """{"code":"sess.project_mismatch"}""", "other", 1),
            (500, "{}", "other", 1), (401, "{}", "eyJhbGciOiJSUzI1NiJ9.e30.sig", 1),
        })
        {
            var cookies = await Server(status, body).Source.SignOutAsync(Cookie($"{Own}=tok; {Shared}={token}"), TestContext.Current.CancellationToken);
            Assert.True(cookies.Count == cleared, $"{status} {token}: {cookies.Count}");
        }
    }

    [Fact]
    public void AHostedSessionNeedsItsSettings()
    {
        var (project, secret, services) = (ZitadelProjectId.From("abc"), ZitadelSecret.From("x"), new ZitadelServices());
        Support.Field("projectId", () => new ZitadelHostedSession(default, secret, services));
        Support.Field("projectSecret", () => new ZitadelHostedSession(project, null!, services));
        Support.Field("fetch", () => new ZitadelHostedSession(project, secret, null!));
    }
}
