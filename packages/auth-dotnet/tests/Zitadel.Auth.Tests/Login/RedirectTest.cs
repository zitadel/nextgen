using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class RedirectTest
{
    private static JsonObject ReturnToData => JsonNode.Parse("""
    {
      "origin": "https://app.example.com/auth/callback",
      "safe": [
        {
          "value": "/",
          "path": "/"
        },
        {
          "value": "/orders",
          "path": "/orders"
        },
        {
          "value": "/orders?page=2#top",
          "path": "/orders"
        },
        {
          "value": "https://app.example.com/orders",
          "path": "/orders"
        }
      ],
      "refused": [
        "",
        "orders",
        "https://evil.example.com/",
        "//evil.com",
        "/\\evil.com",
        "\\\\evil.com",
        "/%5Cevil.com",
        "/\tevil.com",
        "/\n/evil.com",
        " /orders",
        "https://user@app.example.com/",
        "javascript:alert(1)",
        "http://app.example.com/orders",
        "/%2F%2Fevil.com"
      ]
    }
    """)!.AsObject();

    private static JsonObject CookieData => JsonNode.Parse("""
    {
      "cases": [
        {
          "plaintext": "{\"sub\":\"ada\"}",
          "purpose": "session",
          "sealed": "AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66"
        },
        {
          "plaintext": "",
          "purpose": "attempt",
          "sealed": "AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo"
        }
      ],
      "secret": "0123456789abcdef0123456789abcdef",
      "names": {
        "session": "__Host-zitadel-session",
        "chunk": "__Host-zitadel-session.{1..9}",
        "attempt": "__Host-zitadel-attempt",
        "logout": "__Host-zitadel-logout"
      },
      "chunkSize": 4000,
      "maxChunks": 9,
      "loopbackDropsPrefix": true,
      "purposes": [
        "session",
        "session-id",
        "attempt",
        "logout",
        "renewal",
        "service-token",
        "mcp-question",
        "mcp-client",
        "dpop-nonce"
      ],
      "payloads": [
        {
          "name": "session",
          "purpose": "session",
          "now": 1700000000,
          "sealed": "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
          "json": {
            "id": "s1",
            "user_id": "ada",
            "server_session_id": "z1",
            "team": "acme",
            "auth_time": 1700000000,
            "acr": "mfa",
            "amr": [
              "pwd",
              "mfa"
            ],
            "claims": {
              "sub": "ada"
            },
            "tokens": {
              "access_token": "access-1",
              "expires_at": 1700003600,
              "refresh_token": "refresh-1",
              "id_token": "id-1"
            },
            "resources": {
              "https://api.example.com": {
                "access_token": "access-1",
                "expires_at": 1700003600,
                "refresh_token": "refresh-1",
                "id_token": "id-1"
              }
            },
            "created_at": 1700000000,
            "last_used": 1700000000
          }
        },
        {
          "name": "login attempts",
          "purpose": "attempt",
          "now": 1700000000,
          "sealed": "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
          "json": [
            {
              "state": "state-1",
              "nonce": "nonce-1",
              "verifier": "verifier-1",
              "return_to": "/home",
              "scopes": ["openid", "offline_access"],
              "created_at": 1700000000,
              "team": "acme",
              "assurance": {
                "mfa": true,
                "maxAgeSeconds": 300,
                "acrValues": [
                  "mfa"
                ]
              }
            }
          ]
        }
      ]
    }
    """)!.AsObject();

    private static JsonObject ResourcesData => JsonNode.Parse("""
    {
      "audience": [
        {
          "accepted": true,
          "aud": [
            "287456"
          ],
          "dialect": "v4",
          "name": "v4 with a project",
          "project": "287456",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "https://payroll.example.com"
          ],
          "dialect": "v4",
          "name": "v4 with a project, only the resource",
          "project": "287456",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": true,
          "aud": [
            "https://payroll.example.com"
          ],
          "dialect": "v4",
          "name": "v4 without a project",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "287456"
          ],
          "dialect": "v4",
          "name": "v4 without a project, another audience",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "287456"
          ],
          "dialect": "v5",
          "name": "v5 ignores the project",
          "project": "287456",
          "resource": "https://payroll.example.com"
        },
        {
          "accepted": false,
          "aud": [
            "https://payroll.example.com/"
          ],
          "dialect": "v5",
          "name": "a slash is another address",
          "resource": "https://payroll.example.com"
        }
      ],
      "payloads": [
        {
          "json": {
            "id": "s1",
            "user_id": "ada",
            "tokens": {
              "access_token": "access-1",
              "expires_at": 1700003600,
              "refresh_token": "refresh-1"
            },
            "resources": {
              "https://api.example.com": {
                "access_token": "access-2",
                "expires_at": 1700003600
              },
              "https://calendar.example.com": {},
              "https://payroll.example.com": {
                "project": "287456"
              }
            },
            "created_at": 1700000000,
            "last_used": 1700000000
          },
          "name": "session",
          "now": 1700000000,
          "purpose": "session",
          "sealed": "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ"
        },
        {
          "json": [
            {
              "state": "state-1",
              "nonce": "nonce-1",
              "verifier": "verifier-1",
              "return_to": "/home",
              "created_at": 1700000000,
              "resources": [
                "https://calendar.example.com",
                "https://payroll.example.com"
              ],
              "projects": {
                "https://payroll.example.com": "287456"
              }
            }
          ],
          "name": "login attempts",
          "now": 1700000000,
          "purpose": "attempt",
          "sealed": "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o"
        }
      ],
      "secret": "0123456789abcdef0123456789abcdef"
    }
    """)!.AsObject();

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

    [Fact]
    public void AcceptsEachSafeValue()
    {
        var file = ReturnToData;
        var origin = file["origin"].Text();
        foreach (var (at, one) in file["safe"]!.AsArray().Index())
        {
            var result = ZitadelReturnTo.Resolve(one!["value"].Text(), origin, "/fallback");
            Assert.Equal(one["path"].Text(), new Uri(new Uri(origin), result).AbsolutePath);
        }
    }

    [Fact]
    public void RefusesEachVectorValue()
    {
        var file = ReturnToData;
        var origin = file["origin"].Text();
        foreach (var (at, value) in file["refused"].Texts().Index())
        {
            Assert.Equal("/fallback", ZitadelReturnTo.Resolve(value, origin, "/fallback"));
        }
    }

    private static IReadOnlyList<LoginAttempt> Read(string secret, JsonNode payload)
    {
        var cookie = new AttemptCookie(new ZitadelSealer([ZitadelSecret.From(secret)]), Support.Clock(payload["now"]!.GetValue<long>()), secure: false);
        var request = new HttpRequestMessage(HttpMethod.Get, "http://localhost/auth/callback");
        request.Headers.TryAddWithoutValidation("cookie", $"zitadel-attempt={payload["sealed"].Text()}");
        return cookie.Read(request);
    }

    [Fact]
    public void ReadsTheAttemptOfAnotherLibrary()
    {
        var file = CookieData;
        var list = Read(file["secret"].Text(), file["payloads"]!.AsArray().Single(p => p!["name"].Text() == "login attempts")!);
        var attempt = Assert.Single(list);
        Assert.Equal("state-1", attempt.State);
        Assert.Equal("verifier-1", attempt.Verifier);
        Assert.True(attempt.Assurance!.Mfa);
        Assert.Equal(300, attempt.Assurance.MaxAgeSeconds);
        Assert.Equal(["mfa"], attempt.Assurance.Acr!);
    }

    [Fact]
    public void ReadsTheResourcesAndProjectsOfAnotherLibrary()
    {
        var file = ResourcesData;
        var attempt = Assert.Single(Read(file["secret"].Text(), file["payloads"]!.AsArray()[1]!));
        Assert.Equal(2, attempt.Resources!.Count);
        Assert.Equal("287456", attempt.Projects!["https://payroll.example.com"]);
    }

    [Fact]
    public void LoginPageVectors()
    {
        const string app = "https://app.example.com";
        foreach (var (at, one) in HostedData["loginRedirects"]!.AsArray().Index())
        {
            var page = LoginPages.Url(one!["loginPath"].Text(), new Uri(new Uri(app), one["request"].Text()), ConfigTest.Options(one["options"]!));
            Assert.StartsWith("/", page);
            var parsed = new Uri(new Uri(app), page);
            Assert.Equal(one["path"].Text(), parsed.AbsolutePath);
            Assert.Equal(one["query"]!.AsObject().Select(p => (p.Key, p.Value.Text())).Order(),
                Query.Parse(parsed.Query).Select(p => (p.Key, p.Value)).Order());
        }
    }

    [Fact]
    public void HasWorkForTheQuery()
    {
        var file = HostedData["pendingSignIn"]!;
        foreach (var (at, query) in file["pending"].Texts().Index())
        {
            Assert.True(LoginPages.Pending(new Uri($"https://app.example.com/?{query}")), query);
        }
    }

    [Fact]
    public void HasNoneForTheQuery()
    {
        var file = HostedData["pendingSignIn"]!;
        foreach (var (at, query) in file["none"].Texts().Index())
        {
            Assert.False(LoginPages.Pending(new Uri($"https://app.example.com/?{query}")), query);
        }
    }

    [Fact]
    public void NeverNamesAnotherHostInNext() =>
        Assert.Equal("/login?next=%2Fevil.example", LoginPages.Url("/login", new Uri("https://app.example.com//evil.example")));

    private static string To(string? value) => ZitadelReturnTo.Resolve(value, "https://app.example.com/auth/callback", "/d");

    [Theory]
    [InlineData("/orders?a=1#b")]
    [InlineData("/")]
    public void KeepsTheValue(string value) => Assert.Equal(value, To(value));

    public static TheoryData<string?> UnsafeReturnTargets => new()
    {
        (string?)null, "https://evil.example", "//evil.example", "/\\evil.com", "\\\\evil.com", "/%5Cevil.com", "/a\tb", "/a\nb", "orders",
        "http://app.example.com/a", "/%2F%2Fevil", "javascript:alert(1)", "/a\n", " /a", "", "https://u@app.example.com/a", "https://app.example.com//evil",
    };

    [Theory]
    [MemberData(nameof(UnsafeReturnTargets))]
    public void RefusesTheValue(string? value) => Assert.True(To(value) == "/d", value);

    [Fact]
    public void KeepsOnlyThePathOfAnAddressOfItsOwnOrigin() => Assert.Equal("/a", To("https://app.example.com/a"));

    [Fact]
    public void WritesTheAssuranceInTheFormThatAllLibrariesShare()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var clock = new ZitadelFixedClock();
        var attempts = new AttemptCookie(sealer, clock);
        var attempt = new LoginAttempt { State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = clock.Now().ToUnixTimeSeconds() };
        var header = attempts.Write([attempt with { Assurance = new(true, 2, ["x"]) }]);
        var pair = header.Split(';')[0];
        Assert.Contains("\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":2,\"acrValues\":[\"x\"]}",
            sealer.Open("attempt", pair[(pair.IndexOf('=') + 1)..]), StringComparison.Ordinal);
    }

    public static TheoryData<string, bool> AssuranceWires => new()
    {
        { "{}", false },
        { """{"mfa":true,"maxAgeSeconds":3,"acrValues":["x"]}""", true },
    };

    [Theory]
    [MemberData(nameof(AssuranceWires))]
    public void ReadsTheAssurance(string wire, bool mfa)
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var clock = new ZitadelFixedClock();
        var attempts = new AttemptCookie(sealer, clock);
        var value = sealer.Seal("attempt", $$"""[{"state":"s","nonce":"n","verifier":"v","return_to":"/","created_at":{{clock.Now().ToUnixTimeSeconds()}},"assurance":{{wire}}}]""");
        var found = attempts.Read(Support.Get("/auth/callback", ("cookie", $"__Host-zitadel-attempt={value}"))).Single().Assurance;
        if (mfa) Assert.Equal((true, 3, "x"), (found!.Mfa, found.MaxAgeSeconds, found.Acr!.Single()));
        else Assert.Null(found);
    }

    [Fact]
    public void IsAProtectedCookieWithTheHostPrefix()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var clock = new ZitadelFixedClock();
        var attempts = new AttemptCookie(sealer, clock);
        var attempt = new LoginAttempt { State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = clock.Now().ToUnixTimeSeconds() };
        var header = attempts.Write([attempt]);
        Assert.StartsWith("__Host-zitadel-attempt=", header, StringComparison.Ordinal);
        Assert.Contains("Secure", header, StringComparison.Ordinal);
        Assert.Contains("HttpOnly", header, StringComparison.Ordinal);
    }

    [Fact]
    public void KeepsTheNewestFiveAttempts()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var clock = new ZitadelFixedClock();
        var attempts = new AttemptCookie(sealer, clock);
        var attempt = new LoginAttempt { State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = clock.Now().ToUnixTimeSeconds() };
        var many = "abcdefg".Select(state => attempt with { State = state.ToString() }).ToList();
        Assert.Equal(["c", "d", "e", "f", "g"], attempts.Read(Support.Get("/auth/callback", ("cookie", attempts.Write(many).Split(';')[0]))).Select(a => a.State));
    }

    [Fact]
    public void ForgetsAnAttemptAfterTenMinutes()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var clock = new ZitadelFixedClock();
        var attempts = new AttemptCookie(sealer, clock);
        var attempt = new LoginAttempt { State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = clock.Now().ToUnixTimeSeconds() };
        var request = Support.Get("/auth/callback", ("cookie", attempts.Write([attempt]).Split(';')[0]));
        clock.Advance(TimeSpan.FromMinutes(11));
        Assert.Empty(attempts.Read(request));
    }

    [Fact]
    public void ClearsTheCookieForAnEmptyList()
    {
        var attempts = new AttemptCookie(new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]), new ZitadelFixedClock());
        Assert.Contains("Max-Age=0", attempts.Write([]), StringComparison.Ordinal);
    }

}
