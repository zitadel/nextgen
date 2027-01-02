using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class FailureTest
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

    private static JsonObject ChallengeData => JsonNode.Parse("""
    {
      "build": [
        {
          "challenge": {},
          "header": "Bearer"
        },
        {
          "challenge": {
            "error": "insufficient_scope",
            "scope": [
              "a",
              "b"
            ],
            "resourceMetadata": "https://api.example.com/.well-known/oauth-protected-resource"
          },
          "header": "Bearer error=\"insufficient_scope\", scope=\"a b\", resource_metadata=\"https://api.example.com/.well-known/oauth-protected-resource\""
        },
        {
          "challenge": {
            "error": "insufficient_user_authentication",
            "acrValues": [
              "mfa"
            ],
            "maxAgeSeconds": 300
          },
          "header": "Bearer error=\"insufficient_user_authentication\", acr_values=\"mfa\", max_age=300"
        }
      ],
      "read": [
        {
          "headers": [
            "Bearer"
          ],
          "found": true,
          "challenge": {}
        },
        {
          "headers": [
            "Basic realm=\"x\""
          ],
          "found": false
        },
        {
          "headers": [
            "bearer error=\"invalid_token\", error_description=\"a \\\"quoted\\\", text\""
          ],
          "found": true,
          "challenge": {
            "error": "invalid_token",
            "errorDescription": "a \"quoted\", text"
          }
        },
        {
          "headers": [
            "Basic x",
            "Bearer scope=\"a b\", resource_metadata=\"https://m.example.com/x\", max_age=\"0\""
          ],
          "found": true,
          "challenge": {
            "scope": [
              "a",
              "b"
            ],
            "resourceMetadata": "https://m.example.com/x",
            "maxAgeSeconds": 0
          }
        },
        {
          "headers": [
            "DPoP error=\"use_dpop_nonce\""
          ],
          "found": true,
          "challenge": {
            "error": "use_dpop_nonce"
          }
        }
      ]
    }
    """)!.AsObject();

    public static TheoryData<int, string> ErrorRows => Support.Rows(ErrorsData["codes"]!.AsArray());

    public static TheoryData<int> BuildRows() => Indexes(ChallengeData["build"]!.AsArray().Count);

    public static TheoryData<int> ReadRows() => Indexes(ChallengeData["read"]!.AsArray().Count);

    private static TheoryData<int> Indexes(int count)
    {
        var data = new TheoryData<int>();
        for (var index = 0; index < count; index++) data.Add(index);
        return data;
    }

    public static TheoryData<string> TemporaryCodes => ["credential_failed", "server_unavailable", "store_unavailable", "try_again"];

    public static TheoryData<string, int, bool> StatusRows => new()
    {
        { "callback_invalid", 400, false }, { "token_expired", 401, false }, { "permission_missing", 403, false },
        { "config_invalid", 500, false }, { "server_refused", 502, false }, { "try_again", 503, true },
        { "proof_limit_reached", 429, true }, { "store_unavailable", 503, true },
    };

    [Theory]
    [MemberData(nameof(ErrorRows))]
    public void ErrorVectors(int index, string name)
    {
        var one = ErrorsData["codes"]!.AsArray()[index]!;
        var error = new ZitadelAuthException(one["code"].Text());
        Assert.True(one["temporary"]!.GetValue<bool>() == error.Temporary, name);
        Assert.True(one["httpStatus"]!.GetValue<int>() == error.HttpStatus, name);
    }

    [Fact]
    public void CarriesTheCodeTheDetailsAndTheCause()
    {
        var cause = new InvalidOperationException("x");
        var error = new ZitadelAuthException("config_invalid", "issuer", cause);
        Assert.Equal(("issuer", "config_invalid (issuer)", false), (error.Field, error.Message, error.Temporary));
        Assert.Same(cause, error.InnerException);
    }

    [Fact]
    public void IsRecognizedByCode()
    {
        var token = new ZitadelAuthException("token_invalid");
        Assert.True(ZitadelAuthException.Is(token, "token_invalid"));
        Assert.False(ZitadelAuthException.Is(token, "token_expired"));
        Assert.False(ZitadelAuthException.Is(new InvalidOperationException("x"), "token_invalid"));
    }

    [Fact]
    public void NeverPutsTheServerDescriptionIntoTheMessage() =>
        Assert.DoesNotContain("s3cret", new ZitadelAuthException("server_refused", serverDescription: "s3cret").Message, StringComparison.Ordinal);

    [Fact]
    public void ListsTheTwentyCodesOfTheContract()
    {
        var codes = typeof(ZitadelErrorCode).GetFields().Select(f => (string)f.GetRawConstantValue()!).Distinct().ToList();
        Assert.Equal(21, codes.Count);
    }

    [Theory]
    [MemberData(nameof(TemporaryCodes))]
    public void MarksAsTemporary(string code) => Assert.True(new ZitadelAuthException(code).Temporary);

    [Theory]
    [MemberData(nameof(StatusRows))]
    public void GivesTheStatus(string code, int status, bool temporary)
    {
        var error = new ZitadelAuthException(code);
        Assert.Equal((status, temporary), (error.HttpStatus, error.Temporary));
    }

    [Fact]
    public void HasTheSameCodes()
    {
        var codes = typeof(ZitadelErrorCode).GetFields().Select(f => (string)f.GetRawConstantValue()!).Order();
        var contract = ErrorsData["codes"]!.AsArray().Select(one => one!["code"].Text()).Order();
        Assert.Equal(contract, codes);
    }

    [Fact]
    public void ReadsTheCodeOfAnErrorOfThisLibraryOnly()
    {
        Exception error = new ZitadelAuthException("login_refused");
        Assert.Equal("login_refused", (error as ZitadelAuthException)?.Code);
        Assert.Null((new InvalidOperationException("x") as Exception as ZitadelAuthException)?.Code);
    }

    [Fact]
    public async Task WritesAProblemResponse()
    {
        using var response = new ZitadelProblem("Closed", 409).ToResponse();
        Assert.Equal((409, "application/problem+json"), ((int)response.StatusCode, response.Content.Headers.ContentType!.ToString()));
        Assert.Equal("""{"title":"Closed","status":409}""", await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
    }

    [Theory]
    [InlineData(200)]
    [InlineData(600)]
    public void RefusesTheStatus(int status) => Support.Field("status", () => new ZitadelProblem("x", status));

    [Fact]
    public void WritesTheExtensionsWhichCannotReplaceAMember()
    {
        var extended = new ZitadelProblem("Closed", 409, extensions: new Dictionary<string, object?> { ["status"] = 200, ["order"] = "1" }).ToJson();
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse("""{"title":"Closed","status":409,"order":"1"}"""), JsonNode.Parse(extended)), extended);
    }

    [Fact]
    public void ReadsWhatItWrites()
    {
        var made = new ZitadelChallenge { Error = "insufficient_scope", Scope = ["a"], Realm = "x \"y\"" };
        var read = ZitadelChallenge.Parse(made.ToString())!;
        Assert.Equal((made.Error, made.Realm, "a"), (read.Error, read.Realm, read.Scope!.Single()));
    }

    [Fact]
    public void ReadsEveryMemberThatItWrites()
    {
        var made = new ZitadelChallenge
        {
            Error = "insufficient_user_authentication",
            ErrorDescription = "say \"hi\"",
            Scope = ["a", "b"],
            AcrValues = ["mfa"],
            MaxAgeSeconds = 300,
            ResourceMetadata = "https://x/.well-known/oauth-protected-resource",
        };
        Assert.Equal(made.ToString(), ZitadelChallenge.Parse(made.ToString())!.ToString());
    }

    [Fact]
    public void CannotAddAHeaderLine() => Assert.Equal("Bearer error=\"ab\"", new ZitadelChallenge { Error = "a\r\nb" }.ToString());

    [Fact]
    public void CannotAddAHeaderLineThroughTheRealm()
    {
        var realm = new ZitadelChallenge { Realm = "a\r\nX: y" }.ToString();
        Assert.DoesNotContain('\r', realm);
        Assert.DoesNotContain('\n', realm);
    }

    [Fact]
    public void ReadsOnlyABearerOrDPoPChallenge()
    {
        Assert.Equal(60, ZitadelChallenge.Parse("DPoP max_age=60")!.MaxAgeSeconds);
        Assert.Equal("Bearer", ZitadelChallenge.Parse("Basic x", "Bearer")!.ToString());
        Assert.Null(ZitadelChallenge.Parse("Basic x"));
    }

    [Theory]
    [InlineData("a run of dashes")]
    [InlineData("quoted values that never end")]
    public void ReadsQuickly(string name)
    {
        var header = name == "a run of dashes" ? "Bearer " + new string('-', 200_000) : "Bearer " + string.Concat(Enumerable.Repeat("a=\"\\", 50_000));
        var clock = System.Diagnostics.Stopwatch.StartNew();
        Assert.Null(ZitadelChallenge.Parse(header)?.Error);
        Assert.True(clock.ElapsedMilliseconds < 1000);
    }

    [Theory]
    [MemberData(nameof(BuildRows))]
    public void BuildsChallenge(int index)
    {
        var one = ChallengeData["build"]!.AsArray()[index]!;
        var fields = one["challenge"]!.AsObject();
        string? Get(string name) => fields[name]?.ToString();
        IReadOnlyList<string>? List(string name) => fields[name] switch
        {
            JsonArray a => [.. a.Select(v => v.Text())],
            JsonValue v => v.ToString().Split(' '),
            _ => null,
        };
        var challenge = new ZitadelChallenge
        {
            Scheme = Get("scheme") ?? "Bearer",
            Realm = Get("realm"),
            Error = Get("error"),
            ErrorDescription = Get("errorDescription") ?? Get("error_description"),
            Scope = List("scope"),
            AcrValues = List("acrValues") ?? List("acr_values"),
            MaxAgeSeconds = long.TryParse(Get("maxAgeSeconds") ?? Get("maxAge") ?? Get("max_age"), out var age) ? age : null,
            ResourceMetadata = Get("resourceMetadata") ?? Get("resource_metadata"),
            Algs = List("algs"),
        };
        if (one["header"] is { } header) Assert.Equal(header.Text(), challenge.ToString());
    }

    [Theory]
    [MemberData(nameof(ReadRows))]
    public void ReadsHeaders(int index)
    {
        var one = ChallengeData["read"]!.AsArray()[index]!;
        var found = ZitadelChallenge.Parse(one["headers"].Texts());
        Assert.Equal(one["found"]!.GetValue<bool>(), found is not null);
        if (found is null || one["challenge"] is not JsonObject want) return;
        foreach (var (name, value) in want)
        {
            var got = name.Replace("_", "").ToLowerInvariant() switch
            {
                "scheme" => found.Scheme,
                "realm" => found.Realm,
                "error" => found.Error,
                "errordescription" => found.ErrorDescription,
                "scope" => string.Join(' ', found.Scope ?? []),
                "acrvalues" => string.Join(' ', found.AcrValues ?? []),
                "maxageseconds" or "maxage" => found.MaxAgeSeconds?.ToString(),
                "resourcemetadata" => found.ResourceMetadata,
                "algs" => string.Join(' ', found.Algs ?? []),
                _ => throw new InvalidOperationException(name),
            };
            var expected = value is JsonArray a ? string.Join(' ', a.Select(v => v.Text())) : value?.ToString();
            Assert.Equal(expected, got);
        }
    }

    [Fact]
    public void WritesThemAfterTheAddressOfTheMetadataAndReadsThemBack()
    {
        var header = new ZitadelChallenge { Scheme = "DPoP", ResourceMetadata = "https://a.example/m", Algs = ["ES256", "EdDSA"] }.ToString();
        Assert.Equal("DPoP resource_metadata=\"https://a.example/m\", algs=\"ES256 EdDSA\"", header);
        Assert.Equal(["ES256", "EdDSA"], ZitadelChallenge.Parse(header)!.Algs!);
    }
}
