using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class ProxyTest
{
    private static JsonObject HostedData => JsonNode.Parse("""
    {
      "description": "Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text.",
      "loginPaths": {
        "valid": [
          "/login",
          "/auth/sign-in",
          "/login/",
          "/login?lang=de",
          "/a.b/login"
        ],
        "invalid": [
          "",
          "login",
          "//evil.example",
          "https://evil.example/login",
          "/\\evil.example",
          "/a//b",
          "/../admin",
          "/a/%2e%2e/b",
          "/./login",
          "/\tlogin",
          "/log\nin"
        ]
      },
      "signInOptions": {
        "valid": [
          {},
          {
            "accountName": "ada@example.com",
            "flowPurpose": "reauth",
            "teamId": "acme"
          },
          {
            "flowPurpose": "link_account"
          }
        ],
        "invalid": [
          {
            "flowPurpose": "other"
          },
          {
            "accountName": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
          },
          {
            "accountName": "a\u0000b"
          },
          {
            "accountName": "a\u202eb"
          },
          {
            "teamId": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
          },
          {
            "teamId": "a\nb"
          }
        ]
      },
      "loginRedirects": [
        {
          "name": "next holds the path and the query",
          "loginPath": "/login",
          "request": "/reports?tab=open",
          "options": {},
          "path": "/login",
          "query": {
            "next": "/reports?tab=open"
          }
        },
        {
          "name": "sign-in options go beside next",
          "loginPath": "/login",
          "request": "/a",
          "options": {
            "accountName": "ada@example.com",
            "flowPurpose": "reauth",
            "teamId": "acme"
          },
          "path": "/login",
          "query": {
            "next": "/a",
            "account_name": "ada@example.com",
            "flow_purpose": "reauth",
            "team_id": "acme"
          }
        },
        {
          "name": "an earlier next is not nested",
          "loginPath": "/login",
          "request": "/a?next=%2Fb&x=1",
          "options": {},
          "path": "/login",
          "query": {
            "next": "/a?x=1"
          }
        },
        {
          "name": "the login path keeps its query but not its next",
          "loginPath": "/login?lang=de&next=%2Fz",
          "request": "/a",
          "options": {},
          "path": "/login",
          "query": {
            "lang": "de",
            "next": "/a"
          }
        }
      ],
      "pendingSignIn": {
        "pending": [
          "auth_request=1",
          "flow=abc",
          "flow=",
          "flow_purpose=profiling",
          "flow_purpose=reauth",
          "flow_purpose=link_account"
        ],
        "none": [
          "",
          "flow_purpose=login",
          "flow_purpose=register",
          "flow_purpose=recovery",
          "next=%2Fa"
        ]
      },
      "probe": [
        {
          "name": "live",
          "status": 200,
          "body": {
            "session_id": "s",
            "project_id": "abc",
            "user_id": "ada",
            "user": {
              "identifier": "ada@example.com",
              "identifier_property": "email",
              "display": "Ada"
            }
          },
          "verdict": "live"
        },
        {
          "name": "unauthorized",
          "status": 401,
          "body": {
            "code": "auth.unauthorized"
          },
          "verdict": "refused"
        },
        {
          "name": "session not found",
          "status": 404,
          "body": {
            "code": "sess.not_found"
          },
          "verdict": "refused"
        },
        {
          "name": "route not found",
          "status": 404,
          "body": {
            "code": "req.not_found"
          },
          "verdict": "undecided"
        },
        {
          "name": "bare not found",
          "status": 404,
          "body": {},
          "verdict": "undecided"
        },
        {
          "name": "another project",
          "status": 403,
          "body": {
            "code": "sess.project_mismatch"
          },
          "verdict": "anonymous"
        },
        {
          "name": "forbidden",
          "status": 403,
          "body": {
            "code": "auth.forbidden"
          },
          "verdict": "undecided"
        },
        {
          "name": "answer of another project",
          "status": 200,
          "body": {
            "session_id": "s",
            "project_id": "abcd",
            "user_id": "ada"
          },
          "verdict": "anonymous"
        },
        {
          "name": "no user",
          "status": 200,
          "body": {
            "session_id": "s",
            "project_id": "abc"
          },
          "verdict": "anonymous"
        },
        {
          "name": "not JSON",
          "status": 200,
          "body": "<html>",
          "verdict": "undecided"
        },
        {
          "name": "server error",
          "status": 500,
          "body": {},
          "verdict": "undecided"
        },
        {
          "name": "rate limit",
          "status": 429,
          "body": {},
          "verdict": "undecided"
        }
      ],
      "cookieNames": [
        {
          "project": "abc",
          "secure": true,
          "name": "__Host-zitadel_session_abc",
          "shared": "__Host-zitadel_session"
        },
        {
          "project": "abc",
          "secure": false,
          "name": "zitadel_session_abc",
          "shared": "zitadel_session"
        },
        {
          "project": "a b;c",
          "secure": true,
          "name": "__Host-zitadel_session_a%20b%3Bc",
          "shared": "__Host-zitadel_session"
        }
      ],
      "proxyPaths": {
        "forwarded": [
          "/__nextgen/api/v1/projects/abc/sessions/me",
          "/__nextgen/idp/google/callback",
          "/__nextgen/oauth/abc",
          "/__nextgen/oauth/abc/token",
          "/__nextgen/oauth/abc/.well-known/openid-configuration",
          "/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
          "/__nextgen/.well-known/openid-configuration/oauth/abc",
          "/.well-known/oauth-authorization-server/__nextgen/oauth/abc"
        ],
        "refused": [
          "/__nextgen/oauth",
          "/__nextgen/oauth/abcd",
          "/__nextgen/oauth/abcd/token",
          "/__nextgen/oauth/ab",
          "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
          "/__nextgen/.well-known/openid-configuration/oauth/abcd",
          "/__nextgen/.well-known/oauth-authorization-server/oauth",
          "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
          "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
          "/.well-known/oauth-authorization-server/__nextgen/oauth",
          "/__nextgen/%6Fauth/abc/token",
          "/__nextgen/oauth/abc/../abcd/token",
          "/__nextgen/oauth/abc%2F..%2Fabcd",
          "/__nextgen/admin"
        ]
      },
      "forwardedFor": [
        {
          "name": "not trusted",
          "trust": false,
          "peer": "192.0.2.1",
          "sent": "203.0.113.9",
          "forwarded": "192.0.2.1"
        },
        {
          "name": "trusted",
          "trust": true,
          "peer": "192.0.2.1",
          "sent": "203.0.113.9",
          "forwarded": "203.0.113.9, 192.0.2.1"
        },
        {
          "name": "trusted without a chain",
          "trust": true,
          "peer": "192.0.2.1",
          "sent": "",
          "forwarded": "192.0.2.1"
        }
      ],
      "meReads": {
        "profile": "/api/v1/projects/abc/users/me",
        "userSchema": "/api/v1/projects/abc/users/me/schema",
        "sessionDetails": "/api/v1/projects/abc/sessions/me",
        "sessions": "/api/v1/projects/abc/users/me/sessions",
        "passkeys": "/api/v1/projects/abc/users/me/passkeys",
        "identityLinks": "/api/v1/projects/abc/users/me/identity_links",
        "consents": "/api/v1/projects/abc/users/me/consents",
        "passwordState": "/api/v1/projects/abc/users/me/password",
        "accessTokens": "/api/v1/platform/users/me/personal_access_tokens",
        "teams": "/api/v1/projects/abc/users/me/teams"
      }
    }
    """)!.AsObject();

    private static (ZitadelHostedProxy Proxy, List<HttpRequestMessage> Got) World(bool trust = false, string? peer = null)
    {
        var got = new List<HttpRequestMessage>();
        var services = new ZitadelServices(new Stub(r =>
        {
            got.Add(r);
            return Task.FromResult(Stub.Json("{}"));
        }));
        var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("secret"), services, trustForwardedHeaders: trust)
            .ForServer("https://zitadel.example.com", false);
        return (new ZitadelHostedProxy(hosted, services, "https://zitadel.example.com", "https://app.example.com", clientAddress: _ => peer), got);
    }

    private static HttpRequestMessage Get(string path) => new(HttpMethod.Get, $"https://app.example.com{path}");

    private static TheoryData<string> PathsOf(JsonNode? node)
    {
        var data = new TheoryData<string>();
        foreach (var path in node.Texts()) data.Add(path);
        return data;
    }

    public static TheoryData<string> ForwardedPaths() => PathsOf(HostedData["proxyPaths"]!["forwarded"]);

    public static TheoryData<string> RefusedPaths() => PathsOf(HostedData["proxyPaths"]!["refused"]);

    public static TheoryData<string, bool, string, string, string> ForwardedForCases()
    {
        var data = new TheoryData<string, bool, string, string, string>();
        foreach (var one in HostedData["forwardedFor"]!.AsArray())
            data.Add(one!["name"].Text(), one["trust"]!.GetValue<bool>(), one["peer"].Text(), one["sent"].Text(), one["forwarded"].Text());
        return data;
    }

    [Theory]
    [MemberData(nameof(ForwardedPaths))]
    public async Task PassesEachForwardedPathOn(string path)
    {
        var (proxy, got) = World();
        using var response = await proxy.HandleAsync(Get(path));
        Assert.Equal(200, (int)response.StatusCode);
        Assert.Single(got);
    }

    [Theory]
    [MemberData(nameof(RefusedPaths))]
    public async Task AnswersEachRefusedPathWith404AndCallsNothing(string path)
    {
        var (proxy, got) = World();
        using var response = await proxy.HandleAsync(Get(path));
        Assert.Equal(404, (int)response.StatusCode);
        Assert.Empty(got);
    }

    [Theory]
    [InlineData("/other")]
    [InlineData("/__nextgen")]
    [InlineData("/__nextgen/api%2fv1/x")]
    [InlineData("/__nextgen/api/v1/%zz")]
    public async Task AnswersEachPathWith404(string path)
    {
        var (proxy, _) = World();
        using var response = await proxy.HandleAsync(Get(path));
        Assert.Equal(404, (int)response.StatusCode);
    }

    private sealed class Never : HttpMessageHandler
    {
        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
        {
            await Task.Delay(Timeout.Infinite, cancellationToken);
            throw new InvalidOperationException("not cancelled");
        }
    }

    [Fact]
    public async Task AnswersAsZitadelDoes()
    {
        var response = await new Behind().CallAsync(HttpMethod.Get, "/__nextgen/oauth/abcd/token");
        Assert.Equal("no-store", One(response, "cache-control"));
        Assert.Equal("""{"error":"invalid_request","error_description":"no authorization server at this issuer"}""",
            await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task AsksForTheMetadataOfTheProject()
    {
        var behind = new Behind();
        await behind.CallAsync(HttpMethod.Get, "/.well-known/oauth-authorization-server/__nextgen/oauth/abc");
        Assert.Equal("/.well-known/oauth-authorization-server/oauth/abc", behind.Got[0].Url.AbsolutePath);
    }

    [Fact]
    public async Task ReplacesWhatTheCallerSays()
    {
        var behind = new Behind(loginPath: "/sign-in?lang=de");
        await behind.CallAsync(HttpMethod.Get, Probe, ("x-zitadel-login-path", "/evil"), ("x-zitadel-user", "admin"), ("x-forwarded-host", "evil.example"), ("x-zitadel-csrf", "c"));
        var got = behind.Got[0];
        Assert.Equal(("/sign-in", null, "c"), (got.Get("x-zitadel-login-path"), got.Get("x-zitadel-user"), got.Get("x-zitadel-csrf")));
        Assert.Equal(("/__nextgen", "app.example.com", "https"), (got.Get("x-forwarded-prefix"), got.Get("x-forwarded-host"), got.Get("x-forwarded-proto")));
    }

    [Fact]
    public async Task TellsZitadelLogin()
    {
        var behind = new Behind();
        await behind.CallAsync(HttpMethod.Get, Probe);
        Assert.Equal("/login", behind.Got[0].Get("x-zitadel-login-path"));
    }

    [Theory]
    [InlineData("not trusted", false, "app.internal", "http")]
    [InlineData("trusted", true, "app.example.com", "https")]
    public async Task ReadsHeadersThatAreTrustedOrNot(string name, bool trust, string host, string proto)
    {
        var behind = new Behind(perRequest: true, trust: trust);
        await behind.CallAsync(HttpMethod.Get, Probe, ("x-forwarded-host", "app.example.com"), ("x-forwarded-proto", "https"));
        Assert.Equal((host, proto), (behind.Got[0].Get("x-forwarded-host"), behind.Got[0].Get("x-forwarded-proto")));
    }

    [Theory]
    [MemberData(nameof(ForwardedForCases))]
    public async Task SendsTheChainForEachCase(string name, bool trust, string peer, string sent, string forwarded)
    {
        var (proxy, got) = World(trust, peer);
        var request = Get("/__nextgen/api/v1/projects/abc/sessions/me");
        if (sent.Length > 0) request.Headers.TryAddWithoutValidation("x-forwarded-for", sent);
        using var response = await proxy.HandleAsync(request);
        var found = got.Single().Headers.NonValidated.TryGetValues("x-forwarded-for", out var values) ? string.Join(", ", values.ToArray()) : "";
        Assert.Equal(forwarded, found);
    }

    private static (string, string)[] OneHeader(string name, string value) => name.Length == 0 ? [] : [(name, value)];

    [Theory]
    [InlineData("same origin fetch", "sec-fetch-site", "same-origin")]
    [InlineData("same origin", "origin", "https://app.example.com")]
    [InlineData("no browser", "", "")]
    public async Task AddsItForEachCaller(string name, string header, string value)
    {
        var behind = new Behind();
        await behind.CallAsync(HttpMethod.Post, Exchange, OneHeader(header, value));
        Assert.Equal("Bearer project-secret", behind.Got[0].Get("authorization"));
    }

    [Fact]
    public async Task AddsItForAProjectIdThatAPathEscapes()
    {
        var behind = new Behind(project: "a b");
        await behind.CallAsync(HttpMethod.Post, "/__nextgen/api/v1/projects/a%20b/sessions/exchange");
        Assert.Equal("Bearer project-secret", behind.Got[0].Get("authorization"));
    }

    [Theory]
    [InlineData("cross site", "POST", Exchange, "sec-fetch-site", "cross-site")]
    [InlineData("another origin", "POST", Exchange, "origin", "https://evil.example")]
    [InlineData("not a post", "GET", Exchange, "", "")]
    [InlineData("another path", "POST", Probe, "", "")]
    [InlineData("another project", "POST", "/__nextgen/api/v1/projects/abcd/sessions/exchange", "sec-fetch-site", "same-origin")]
    public async Task GivesNoneForEachCall(string name, string method, string path, string header, string value)
    {
        var behind = new Behind();
        await behind.CallAsync(new HttpMethod(method), path, OneHeader(header, value));
        Assert.Null(Assert.Single(behind.Got).Get("authorization"));
    }

    [Theory]
    [InlineData(Exchange)]
    [InlineData("/__nextgen/oauth/abc/token")]
    public async Task KeepsItOnEachPath(string path)
    {
        var behind = new Behind();
        await behind.CallAsync(HttpMethod.Post, path, ("authorization", "Bearer mine"), ("proxy-authorization", "Basic eA=="));
        Assert.Equal(("Bearer mine", null), (behind.Got[0].Get("authorization"), behind.Got[0].Get("proxy-authorization")));
    }

    [Fact]
    public async Task PassesNoCookieOrHeaderThatMustNotReachZitadel()
    {
        var behind = new Behind();
        await behind.CallAsync(HttpMethod.Post, Exchange, ("connection", "x-foo"), ("x-foo", "hop"),
            ("cookie", $"{OwnCookie}=tok; {SharedCookie}=planted; __Host-zitadel-session=lib; zitadel_session_x=1; app=1; __Host-_zsso=s"));
        Assert.Null(behind.Got[0].Get("x-foo"));
        Assert.Equal($"__Host-_zsso=s; {SharedCookie}=tok", behind.Got[0].Get("cookie"));
    }

    [Theory]
    [InlineData(Probe, SharedCookie + "=console")]
    [InlineData("/__nextgen/api/v1/projects/abc/users/me", null)]
    public async Task HandlesEachSharedCookieCase(string path, string? want)
    {
        var behind = new Behind();
        await behind.CallAsync(HttpMethod.Get, path, ("cookie", $"{SharedCookie}=console"));
        Assert.Equal(want, behind.Got[0].Get("cookie"));
    }

    [Fact]
    public async Task RenamesItAndKeepsItOutOfCaches()
    {
        var behind = new Behind(reply: _ =>
        {
            var response = new HttpResponseMessage();
            response.Headers.TryAddWithoutValidation("set-cookie", $"{SharedCookie}=new; Path=/x; Domain=id.example.com; Max-Age=60");
            response.Headers.TryAddWithoutValidation("set-cookie", "zitadel_session_other=x");
            return response;
        });
        var answer = await behind.CallAsync(HttpMethod.Post, Exchange);
        Assert.Equal([$"{OwnCookie}=new; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure"], CookiesOf(answer));
        Assert.Equal("private, no-store", One(answer, "cache-control"));
    }

    [Fact]
    public async Task LeavesTheAnswerCacheable()
    {
        var behind = new Behind(reply: _ =>
        {
            var response = new HttpResponseMessage { Content = new StringContent("x") };
            response.Headers.TryAddWithoutValidation("cache-control", "public, max-age=60");
            return response;
        });
        Assert.Equal("public, max-age=60", One(await behind.CallAsync(HttpMethod.Get, "/__nextgen/api/v1/x"), "cache-control"));
    }

    [Fact]
    public async Task CopiesTheSessionAndPassesTheAnswerOn()
    {
        var behind = new Behind(reply: _ => Stub.Json(Answer));
        var response = await behind.CallAsync(HttpMethod.Get, Probe, ("cookie", $"{SharedCookie}=tok"));
        Assert.Matches($"^{OwnCookie}=tok; .*Max-Age=[1-9]", CookiesOf(response)[0]);
        Assert.Equal("private, no-store", One(response, "cache-control"));
        Assert.Equal(Answer, await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task Answers502AndCopiesNothing()
    {
        var behind = new Behind(reply: _ => new() { Content = new StringContent(new string('x', (1 << 20) + 1)) });
        using var response = await behind.CallAsync(HttpMethod.Get, Probe, ("cookie", $"{SharedCookie}=tok"));
        Assert.Equal(502, (int)response.StatusCode);
        Assert.False(response.Headers.Contains("set-cookie"));
    }

    [Theory]
    [InlineData("sign in", "POST", Exchange, "abc", true, false)]
    [InlineData("sign out", "DELETE", Probe, "abc", true, true)]
    [InlineData("sign out of another project", "DELETE", Probe, "abcd", false, false)]
    public async Task HandlesEachSignInOrOutCase(string name, string method, string path, string project, bool cleared, bool revoked)
    {
        var behind = new Behind(reply: r =>
        {
            if (r.Method == HttpMethod.Post)
            {
                var made = new HttpResponseMessage();
                made.Headers.TryAddWithoutValidation("set-cookie", $"{SharedCookie}=new");
                return made;
            }
            if (r.Method == HttpMethod.Delete) return new(System.Net.HttpStatusCode.NoContent);
            return r.RequestUri!.AbsolutePath.EndsWith("/csrf", StringComparison.Ordinal)
                ? Stub.Json("""{"csrf_token":"c"}""") : Stub.Json($$"""{"project_id":"{{project}}","user_id":"ada"}""");
        });
        var response = await behind.CallAsync(new HttpMethod(method), path, ("cookie", $"{SharedCookie}=old"));
        Assert.Equal(cleared, CookiesOf(response).Any(c => c.StartsWith($"{SharedCookie}=; Path=/; Max-Age=0", StringComparison.Ordinal)));
        Assert.Equal(revoked, behind.Got.Skip(1).Any(s => s.Method == HttpMethod.Delete));
    }

    public static TheoryData<string, string?> RedirectCases() => new()
    {
        { "https://evil.example.com//x?a=1", "/x?a=1" },
        { "next?flow=1", "/__nextgen/idp/google/next?flow=1" },
        { "javascript:alert(1)", null },
        { "", null },
    };

    [Theory]
    [MemberData(nameof(RedirectCases))]
    public async Task MovesTheRedirectForEachLocation(string location, string? want)
    {
        var behind = new Behind(reply: _ =>
        {
            var response = new HttpResponseMessage { Content = new StringContent("ok") };
            response.Headers.TryAddWithoutValidation("location", location);
            return response;
        });
        Assert.Equal(want, One(await behind.CallAsync(HttpMethod.Get, "/__nextgen/idp/google/callback"), "location"));
    }

    [Fact]
    public void MovesARedirectOfTheHeadersAlone()
    {
        var moved = new ZitadelProxyHeaders(OwnCookie, new Uri("https://a.example")).Response(
            [new("location", ["https://evil.example/ui/login?a=1"])], new Uri("https://a.example/__nextgen/api/v1/x"));
        Assert.Equal("/ui/login?a=1", moved.Single(h => h.Key == "location").Value);
    }

    public class ASlowServerIsCutOff
    {
        [Fact]
        public async Task Answers502AfterTheTimeLimit()
        {
            var services = new ZitadelServices(new Never());
            var limit = TimeSpan.FromMilliseconds(10);
            var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("secret"), services)
                .ForServer("https://zitadel.example.com", false, timeout: limit);
            var proxy = new ZitadelHostedProxy(hosted, services, "https://zitadel.example.com", "https://app.example.com", timeout: limit);
            using var response = await proxy.HandleAsync(Get("/__nextgen/api/v1/projects/abc/sessions/me"));
            Assert.Equal(502, (int)response.StatusCode);
        }

        [Fact]
        public async Task Answers408WhenTheBodyIsNotSentInTime()
        {
            var services = new ZitadelServices(new Never());
            var limit = TimeSpan.FromMilliseconds(10);
            var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("secret"), services)
                .ForServer("https://zitadel.example.com", false, timeout: limit);
            var proxy = new ZitadelHostedProxy(hosted, services, "https://zitadel.example.com", "https://app.example.com", timeout: limit);
            var request = Get("/__nextgen/api/v1/projects/abc/sessions/me");
            request.Content = new Stalled();
            using var response = await proxy.HandleAsync(request, TestContext.Current.CancellationToken);
            Assert.Equal(408, (int)response.StatusCode);
        }

        [Fact]
        public async Task Answers502WhenZitadelCannotBeReachedAnd413ForALargeBody()
        {
            var behind = new Behind(reply: _ => throw new HttpRequestException("down"));
            using var unreachable = await behind.CallAsync(HttpMethod.Get, "/__nextgen/api/v1/x");
            Assert.Equal(502, (int)unreachable.StatusCode);
            using var large = await behind.BodyAsync(HttpMethod.Post, "/__nextgen/api/v1/x", new string('x', (1 << 20) + 1));
            Assert.Equal(413, (int)large.StatusCode);
        }
    }

    private sealed class Stalled : HttpContent
    {
        protected override Task SerializeToStreamAsync(Stream stream, System.Net.TransportContext? context) =>
            SerializeToStreamAsync(stream, context, CancellationToken.None);

        protected override Task SerializeToStreamAsync(Stream stream, System.Net.TransportContext? context, CancellationToken cancellationToken) =>
            Task.Delay(Timeout.Infinite, cancellationToken);

        protected override bool TryComputeLength(out long length)
        {
            length = 0;
            return false;
        }
    }

    public class ASlowProbeAnswerIsCutOff
    {
        [Fact]
        public async Task Answers502AfterTheTimeLimit()
        {
            var behind = new Behind(timeout: TimeSpan.FromMilliseconds(10), reply: _ => new() { Content = new Stalled() });
            using var response = await behind.CallAsync(HttpMethod.Get, Probe, ("cookie", $"{SharedCookie}=tok"));
            Assert.Equal(502, (int)response.StatusCode);
        }
    }

    private sealed class Silent : MemoryStream
    {
        public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken cancellationToken = default)
        {
            await Task.Delay(Timeout.Infinite, cancellationToken);
            return 0;
        }

        public override Task<int> ReadAsync(byte[] buffer, int offset, int count, CancellationToken cancellationToken) =>
            ReadAsync(buffer.AsMemory(offset, count), cancellationToken).AsTask();
    }

    public class AStalledAnswerIsCutOff
    {
        [Fact]
        public async Task FailsTheReadAfterTheTimeLimit()
        {
            var behind = new Behind(timeout: TimeSpan.FromMilliseconds(10), reply: _ => new() { Content = new StreamContent(new Silent()) });
            using var response = await behind.CallAsync(HttpMethod.Get, "/__nextgen/api/v1/projects/abc");
            await using var body = await response.Content.ReadAsStreamAsync(TestContext.Current.CancellationToken);
            await Assert.ThrowsAnyAsync<OperationCanceledException>(async () =>
                await body.ReadExactlyAsync(new byte[1], TestContext.Current.CancellationToken));
        }
    }

    public class ALargeAnswerIsStreamed
    {
        [Fact]
        public async Task IsNotReadBeforeTheCallerReadsIt()
        {
            var sent = new MemoryStream(new byte[8 << 20]);
            var behind = new Behind(reply: _ => new() { Content = new StreamContent(sent) });
            using var response = await behind.CallAsync(HttpMethod.Get, "/__nextgen/api/v1/projects/abc");
            Assert.Equal(0, sent.Position);
            Assert.Equal(8 << 20, (await response.Content.ReadAsByteArrayAsync(TestContext.Current.CancellationToken)).Length);
        }
    }

    public class ADirectlyBuiltProxy
    {
        [Fact]
        public async Task CutsOffASlowServerAfter5Seconds()
        {
            var services = new ZitadelServices(new Never());
            var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("secret"), services)
                .ForServer("https://zitadel.example.com", false);
            var proxy = new ZitadelHostedProxy(hosted, services, "https://zitadel.example.com", "https://app.example.com");
            using var limit = CancellationTokenSource.CreateLinkedTokenSource(TestContext.Current.CancellationToken);
            limit.CancelAfter(TimeSpan.FromSeconds(15));
            using var response = await proxy.HandleAsync(Get("/__nextgen/api/v1/projects/abc/sessions/me"), limit.Token);
            Assert.Equal(502, (int)response.StatusCode);
        }
    }

    private const string Exchange = "/__nextgen/api/v1/projects/abc/sessions/exchange";
    private const string Probe = "/__nextgen/api/v1/projects/abc/sessions/me";
    private const string OwnCookie = "__Host-zitadel_session_abc";
    private const string SharedCookie = "__Host-zitadel_session";
    private const string Answer = """{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z"}""";

    private sealed record Sent(HttpMethod Method, Uri Url, Dictionary<string, string> Headers)
    {
        public string? Get(string name) => Headers.GetValueOrDefault(name);
    }

    private sealed class Behind
    {
        public List<Sent> Got = [];
        private readonly ZitadelHostedProxy _proxy;

        public Behind(bool perRequest = false, string? loginPath = null, bool trust = false, TimeSpan? timeout = null, string? peer = null,
            string project = "abc", Func<HttpRequestMessage, HttpResponseMessage>? reply = null, Func<HttpRequestMessage, Task<HttpResponseMessage>>? send = null)
        {
            var services = new ZitadelServices(new Stub(async r =>
            {
                Got.Add(new(r.Method, r.RequestUri!, r.Headers.NonValidated.ToDictionary(h => h.Key.ToLowerInvariant(), h => string.Join(", ", h.Value))));
                if (send is not null) return await send(r);
                return reply?.Invoke(r) ?? new HttpResponseMessage { Content = new StringContent("ok") };
            }));
            var hosted = new ZitadelHostedSession(ZitadelProjectId.From(project), ZitadelSecret.From("project-secret"), services,
                perRequestOrigin: perRequest, trustForwardedHeaders: trust).ForServer("https://zitadel.example.com", false, trust, timeout);
            _proxy = new(hosted, services, "https://zitadel.example.com", perRequest ? null : "https://app.example.com/auth/callback",
                loginPath, _ => peer, timeout);
        }

        public Task<HttpResponseMessage> CallAsync(HttpMethod method, string path, params (string, string)[] headers) => BodyAsync(method, path, method == HttpMethod.Get ? null : "{}", headers);

        public Task<HttpResponseMessage> BodyAsync(HttpMethod method, string path, string? body, params (string, string)[] headers)
        {
            Got.Clear();
            var request = Support.Request($"http://app.internal{path}", method, headers);
            if (body is not null) request.Content = new StringContent(body);
            return _proxy.HandleAsync(request);
        }
    }

    private static string? One(HttpResponseMessage response, string name) =>
        response.Headers.NonValidated.TryGetValues(name, out var values) ? string.Join(", ", values) : null;
    private static string[] CookiesOf(HttpResponseMessage response) =>
        response.Headers.NonValidated.TryGetValues("set-cookie", out var values) ? [.. values] : [];
}
