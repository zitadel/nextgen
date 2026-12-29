using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class GuardTest
{
    private static JsonObject ErrorsData => JsonNode.Parse("""
    {
      "codes": [
        {
          "code": "assurance_required",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "The login is too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim must contain mfa (RFC 8176)",
          "guard": {
            "status": 401,
            "challenge": "insufficient_user_authentication"
          }
        },
        {
          "code": "callback_invalid",
          "temporary": false,
          "httpStatus": 400,
          "meaning": "The login answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, or no code",
          "guard": {
            "status": 400
          }
        },
        {
          "code": "config_invalid",
          "temporary": false,
          "httpStatus": 500,
          "meaning": "A setting or a part is wrong or missing, or a question about an object has no decider. field names the value",
          "guard": {
            "status": 500
          }
        },
        {
          "code": "credential_failed",
          "temporary": true,
          "httpStatus": 503,
          "meaning": "A signer or a key service of the application failed, so the library cannot prove the identity of the application",
          "guard": {
            "status": 503,
            "retryAfterSeconds": 5
          }
        },
        {
          "code": "issuer_mismatch",
          "temporary": false,
          "httpStatus": 400,
          "meaning": "The metadata or the login answer names another issuer (RFC 9207)",
          "guard": {
            "status": 400
          }
        },
        {
          "code": "issuer_not_allowed",
          "temporary": false,
          "httpStatus": 500,
          "meaning": "An MCP server names a login server that the application does not accept",
          "guard": {
            "status": 500
          }
        },
        {
          "code": "login_refused",
          "temporary": false,
          "httpStatus": 403,
          "meaning": "ZITADEL refused the login, such as with access_denied or invalid_scope, or the login hook refused it",
          "guard": {
            "status": 403
          }
        },
        {
          "code": "login_required",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "There is no session, or it ended. loginUrl starts a new login",
          "guard": {
            "status": 401
          }
        },
        {
          "code": "permission_missing",
          "temporary": false,
          "httpStatus": 403,
          "meaning": "The caller lacks a scope, a role or a team, the caller is of the wrong kind, or the decider said no",
          "guard": {
            "status": 403,
            "challenge": "insufficient_scope"
          }
        },
        {
          "code": "proof_invalid",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "A DPoP proof or an HTTP signature does not match the token or the request",
          "guard": {
            "status": 401
          }
        },
        {
          "code": "proof_limit_reached",
          "temporary": true,
          "httpStatus": 429,
          "meaning": "One user and client hold too many unexpired proofs",
          "guard": {
            "status": 429,
            "retryAfterSeconds": 5
          }
        },
        {
          "code": "proof_repeated",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "A proof or a message was already used",
          "guard": {
            "status": 401
          }
        },
        {
          "code": "renewal_refused",
          "temporary": false,
          "httpStatus": 500,
          "meaning": "ZITADEL refused the renewal of a session. ZITADEL v4 sends invalid_request for this, and the library treats it like invalid_grant",
          "guard": {
            "status": 500
          }
        },
        {
          "code": "server_refused",
          "temporary": false,
          "httpStatus": 502,
          "meaning": "The server refused a standard that the application uses, such as PAR or a client credential, or its metadata lacks a required address. The library never retries with less security",
          "guard": {
            "status": 502
          }
        },
        {
          "code": "server_unavailable",
          "temporary": true,
          "httpStatus": 503,
          "meaning": "The server did not answer in time, the network failed, or the server answered 429 or 5xx",
          "guard": {
            "status": 503,
            "retryAfterSeconds": 5
          }
        },
        {
          "code": "session_too_large",
          "temporary": false,
          "httpStatus": 500,
          "meaning": "The sealed session is larger than a browser accepts in a cookie. The application must keep the session in a store with ZitadelStoredSession",
          "guard": {
            "status": 500
          }
        },
        {
          "code": "store_unavailable",
          "temporary": true,
          "httpStatus": 503,
          "meaning": "The session store, the cache or the locker failed",
          "guard": {
            "status": 503,
            "retryAfterSeconds": 5
          }
        },
        {
          "code": "token_expired",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "The token is no longer valid in time, also after leeway",
          "guard": {
            "status": 401,
            "challenge": "invalid_token"
          }
        },
        {
          "code": "token_invalid",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "The signature, the issuer, the audience, the kind or the algorithm of the token is wrong, or the token cannot be opened",
          "guard": {
            "status": 401,
            "challenge": "invalid_token"
          }
        },
        {
          "code": "try_again",
          "temporary": true,
          "httpStatus": 503,
          "meaning": "Another worker renews the same session at this moment, or the rule of FR-028 applies after a refused renewal. The same request can work a moment later",
          "guard": {
            "status": 503,
            "retryAfterSeconds": 5
          }
        },
        {
          "code": "webhook_invalid",
          "temporary": false,
          "httpStatus": 401,
          "meaning": "The signature or the time of a webhook from ZITADEL is wrong",
          "guard": {
            "status": 401
          }
        }
      ]
    }
    """)!.AsObject();

    [Fact]
    public void Results()
    {
        foreach (var one in ErrorsData["codes"]!.AsArray())
        {
            var error = new ZitadelAuthException(one!["code"]!.Text());
            var refuse = ZitadelRefuse.Refusal(error);
            Assert.Equal(one["httpStatus"]!.GetValue<int>(), refuse.Status);
            Assert.Equal(error.Temporary ? "5" : null, refuse.Headers.FirstOrDefault(h => h.Key == "retry-after").Value);
        }
    }

    [Fact]
    public void BearerToken()
    {
        static HttpRequestMessage With(string value, string url = "https://app.example.com/")
        {
            var request = new HttpRequestMessage(HttpMethod.Get, url);
            request.Headers.TryAddWithoutValidation("authorization", value);
            return request;
        }
        Assert.Equal("abc", Guarding.BearerToken(With("Bearer abc"))!.Reveal());
        Assert.Null(Guarding.BearerToken(With("Basic abc")));
        foreach (var refused in new[] { With("Bearer"), With("Bearer a b"), With("Bearer a", "https://app.example.com/?access_token=a") })
            Assert.Equal("token_invalid", Assert.Throws<ZitadelAuthException>(() => Guarding.BearerToken(refused)).Code);
    }

    [Fact]
    public void ReadsTheTokenOfALowerCaseScheme() =>
        Assert.Equal("abc", Guarding.BearerToken(Support.Get("/", ("authorization", "bearer abc")))!.Reveal());

    [Fact]
    public void CookiesAreSecureExceptOnTheOwnMachine()
    {
        var away = new HttpRequestMessage(HttpMethod.Get, "http://app.example.com/");
        var own = new HttpRequestMessage(HttpMethod.Get, "http://localhost/");
        Assert.Equal(["a=1; Secure"], Guarding.Secured(new HttpRequestMessage(HttpMethod.Get, "http://app.localhost/"), ["a=1"]));
        Assert.Equal(["a=1; Secure"], Guarding.Secured(away, ["a=1"]));
        Assert.Equal(["a=1"], Guarding.Secured(own, ["a=1"]));
        Assert.Equal(["a=1; secure"], Guarding.Secured(away, ["a=1; secure"]));
        using var handled = new HttpResponseMessage();
        handled.Headers.TryAddWithoutValidation("set-cookie", "a=; Max-Age=0");
        Assert.Equal(["a=; Max-Age=0", "b=2"], Guarding.WithSessionCookies(handled, ["a=1", "b=2"]).SetCookies());
    }

    private sealed class CountingSource : IZitadelUserSessionSource
    {
        public int Loads { get; private set; }

        public Task<ZitadelUserSession?> LoadAsync(HttpRequestMessage request, CancellationToken cancellationToken = default)
        {
            Loads++;
            return Task.FromResult<ZitadelUserSession?>(null);
        }

        public Task<IReadOnlyList<string>> SaveAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
            Task.FromResult<IReadOnlyList<string>>([]);

        public Task<IReadOnlyList<string>> EndAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
            Task.FromResult<IReadOnlyList<string>>([]);
    }

    [Fact]
    public async Task ASessionIsOpenedOnceForEachInstance()
    {
        var (first, second) = (new CountingSource(), new CountingSource());
        var (one, other) = (new ZitadelSessions(first), new ZitadelSessions(second));
        var request = new HttpRequestMessage(HttpMethod.Get, "https://app.example.com/");
        foreach (var sessions in new[] { one, other, one })
            await Guarding.OpenAsync(sessions, request, TestContext.Current.CancellationToken);
        Assert.Equal((1, 1), (first.Loads, second.Loads));
    }

    [Fact]
    public void ARefusalHasNoBodyWithoutProblemDetails()
    {
        var error = new ZitadelAuthException(ZitadelErrorCode.PermissionMissing);
        Assert.Null(ZitadelRefuse.Refusal(error).Problem);
        Assert.Equal(403, ZitadelRefuse.Refusal(error, problemDetails: true).Problem!.Status);
    }

    [Fact]
    public void AResultThatPassesCanAddHeaders()
    {
        var proceed = new ZitadelProceed(Headers: new Dictionary<string, string> { ["dpop-nonce"] = "n" });
        Assert.Equal("n", proceed.Headers!["dpop-nonce"]);
    }

    [Fact]
    public void ARefusalBelowFourHundredWritesAServerError() =>
        Assert.Equal(500, (int)Guarding.Response(ZitadelRefuse.Of(200, ZitadelErrorCode.PermissionMissing), Support.Get("/orders")).StatusCode);

    [Fact]
    public void AProblemRefusalWritesItsStatus() =>
        Assert.Equal(503, (int)Guarding.Response(ZitadelRefuse.Of(503, ZitadelErrorCode.TryAgain, problemDetails: true), Support.Get("/orders")).StatusCode);

    [Fact]
    public void WritesEachChallengeOfARefusal()
    {
        var challenges = new[] { new ZitadelChallenge(), new ZitadelChallenge { Scheme = "DPoP" } };
        var response = Guarding.Response(ZitadelRefuse.Of(401, ZitadelErrorCode.LoginRequired, challenges), Support.Get("/orders"));
        Assert.Equal(["Bearer", "DPoP"], response.Headers.NonValidated["www-authenticate"].ToArray());
    }

    [Fact]
    public void ABearerTokenIsNotADPoPToken() => Assert.Null(Guarding.BearerToken(Support.Get("/", ("authorization", "DPoP at"))));

    [Fact]
    public async Task RejectConfiguration()
    {
        var issuer = new ZitadelFakeIssuer();
        var guards = new ZitadelAuth(issuer.Config(), issuer.Options()).Guards;
        Support.Field("expectation", () => guards.Reject(new() { Callers = [ZitadelPrincipalKind.Service] }));
        Support.Code("config_invalid", () => guards.Reject(new() { Callers = [] }));
        Support.Code("config_invalid", () => guards.Reject(new() { Expectation = new(ZitadelIssuer.From("https://i.example"), []) }));
        var result = await guards.Reject().DecideAsync(Support.Get("/orders"), cancellationToken: TestContext.Current.CancellationToken);
        var refused = Assert.IsType<ZitadelRefuse>(result);
        Assert.Equal(401, refused.Status);
        Assert.StartsWith("Bearer", refused.Headers.First(h => h.Key == "www-authenticate").Value, StringComparison.Ordinal);
    }
}
