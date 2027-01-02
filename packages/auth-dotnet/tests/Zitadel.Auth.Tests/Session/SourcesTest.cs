using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class SourcesTest
{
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

    private static readonly ZitadelLifetime Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));

    private static HttpRequestMessage Cookie(string value)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, "https://app.example.com/");
        request.Headers.TryAddWithoutValidation("cookie", value);
        return request;
    }

    [Fact]
    public async Task OpensTheSharedSessionCookie()
    {
        var file = CookieData;
        var payload = file["payloads"]!.AsArray().Single(p => p!["name"].Text() == "session")!;
        var source = new ZitadelCookieSession(new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]), Lifetime,
            Support.Clock(payload["now"]!.GetValue<long>()));
        var session = await source.LoadAsync(Cookie($"__Host-zitadel-session={payload["sealed"].Text()}"));
        Assert.Equal("ada", session!.UserId.Value);
        Assert.Equal("acme", session.Team?.Value);
        Assert.Equal("access-1", session.AccessToken().Reveal());
        Assert.Equal("refresh-1", session.ResourceTokens[ZitadelResourceUrl.From("https://api.example.com")].RefreshToken!.Reveal());
    }

    [Fact]
    public async Task HoldsTheSharedClearFormAndChunks()
    {
        var file = CookieData;
        var sealer = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]);
        foreach (var (at, one) in file["payloads"]!.AsArray().Index())
        {
            var plain = sealer.Open(one!["purpose"].Text(), one["sealed"].Text());
            Assert.True(JsonNode.DeepEquals(one["json"], JsonNode.Parse(plain!)), one["name"].Text());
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
    public void KeepsEachEntryOfAnotherLibrary()
    {
        var file = ResourcesData;
        var one = file["payloads"]!.AsArray().First(p => p!["purpose"].Text() == "session")!;
        var plain = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]).Open("session", one["sealed"].Text())!;
        var session = ZitadelUserSession.Decode(plain, new ZitadelFixedClock())!;
        Assert.True(JsonNode.DeepEquals(one["json"]!["resources"], JsonNode.Parse(session.Encode())!["resources"]));
        var payloads = file["payloads"]!.AsArray().ToList();
    }

    private static ZitadelHostedSession Hosted(string project, ZitadelServices services) =>
        new(ZitadelProjectId.From(project), ZitadelSecret.From("x"), services);

    [Fact]
    public async Task JudgesEachProbe()
    {
        foreach (var (at, one) in HostedData["probe"]!.AsArray().Index())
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
        }
    }

    [Fact]
    public void NamesTheCookiesOfTheProject()
    {
        foreach (var (at, one) in HostedData["cookieNames"]!.AsArray().Index())
        {
            var hosted = Hosted(one!["project"].Text(), new ZitadelServices())
                .ForServer("https://zitadel.example.com", !one["secure"]!.GetValue<bool>());
            Assert.Equal((one["name"].Text(), one["shared"].Text()), hosted.CookieNames(null));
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
    public async Task SplitsALargeSessionAndClearsUnusedChunks()
    {
        var (clock, source) = CookieSource();
        var large = await source.SaveAsync(ZitadelFakes.User(clock) with { Claims = Big(6000) }, TestContext.Current.CancellationToken);
        Assert.Equal(3, Count(large, @"session\.\d=[^;]"));
        var loaded = (await source.LoadAsync(Sent(large), TestContext.Current.CancellationToken))!;
        Assert.Equal(6000, loaded.Claims.String("big")!.Length);
        var small = await source.SaveAsync(loaded with { Claims = NoClaims }, TestContext.Current.CancellationToken);
        Assert.Equal(3, small.Count(c => c.Contains("Max-Age=0", StringComparison.Ordinal)));
    }

    [Fact]
    public async Task ClearsThePartsOfAnEarlierLogin()
    {
        var (clock, source) = CookieSource();
        var login = await source.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken);
        Assert.Equal(9, Count(login, @"session\.\d=;"));
        var again = (await source.LoadAsync(Sent(login), TestContext.Current.CancellationToken))!;
        Assert.Equal(10, (await source.EndAsync(again, TestContext.Current.CancellationToken)).Count);
    }

    [Fact]
    public async Task RefusesASessionThatIsTooLarge()
    {
        var (clock, source) = CookieSource();
        await Support.CodeAsync("session_too_large", () => source.SaveAsync(ZitadelFakes.User(clock) with { Claims = Big(40_000) }));
    }

    [Theory]
    [InlineData(600)]
    [InlineData(3600)]
    public async Task EndsAfterSecondsWithoutUse(int seconds)
    {
        var (clock, source) = CookieSource();
        var cookies = await source.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken);
        clock.Advance(TimeSpan.FromSeconds(seconds));
        Assert.Null(await source.LoadAsync(Sent(cookies), TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task TreatsAChangedCookieAsNoSession() =>
        Assert.Null(await CookieSource().Source.LoadAsync(Cookie("__Host-zitadel-session=abc"), TestContext.Current.CancellationToken));

    [Fact]
    public async Task KeepsTheSessionInOneProtectedCookie()
    {
        var (clock, source) = CookieSource();
        var cookies = await source.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken);
        Assert.Matches("^__Host-zitadel-session=.*; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure$", cookies[0]);
        Assert.Equal("user-1", (await source.LoadAsync(Sent(cookies), TestContext.Current.CancellationToken))!.UserId.Value);
    }

    [Fact]
    public async Task HasNoPrefixOverHttp()
    {
        var (clock, plain) = CookieSource(false);
        var cookie = (await plain.SaveAsync(ZitadelFakes.User(clock), TestContext.Current.CancellationToken))[0];
        Assert.StartsWith("zitadel-session=", cookie, StringComparison.Ordinal);
        Assert.DoesNotContain("Secure", cookie, StringComparison.Ordinal);
    }

    [Fact]
    public void RoundTripsTheSealedFormAndHidesTheTokensWhenPrinted()
    {
        var clock = new ZitadelFixedClock();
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
    public async Task KeepsOnlyTheIdInTheCookieAndNeverRevivesADeletedSession()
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
    }

    [Fact]
    public async Task DeletesTheRecordAtTheEnd()
    {
        var clock = new ZitadelFixedClock();
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(Sealed, Short, store, clock);
        var other = ZitadelFakes.User(clock);
        await source.SaveAsync(other, TestContext.Current.CancellationToken);
        await source.EndAsync(other, TestContext.Current.CancellationToken);
        Assert.Null(await store.ReadAsync(other.Id, TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task MapsAFailingStore()
    {
        var clock = new ZitadelFixedClock();
        await Support.CodeAsync("store_unavailable", () => new ZitadelStoredSession(Sealed, Short, new DownStore(), clock).SaveAsync(ZitadelFakes.User(clock)));
    }

    [Fact]
    public void OffersTheIndexOfItsStore() =>
        Assert.NotNull(new ZitadelStoredSession(Sealed, Short, new ZitadelMemoryStore(), new ZitadelFixedClock()).Index);

    private static ZitadelUserSessionRecord MemoryRecord(string user, DateTimeOffset expiresAt) => new(
        ZitadelSessionId.From(Guid.NewGuid().ToString()), ZitadelUserId.From(user), null, "sealed", expiresAt);

    [Fact]
    public async Task DropsTheOldestRecordOfAUserWhoHoldsOneHundred()
    {
        var store = new ZitadelMemoryStore();
        var expires = DateTimeOffset.UtcNow.AddHours(1);
        var records = Enumerable.Range(0, 101).Select(_ => MemoryRecord("ada", expires)).ToList();
        foreach (var record in records) await store.CreateAsync(record, TestContext.Current.CancellationToken);
        Assert.Null(await store.ReadAsync(records[0].Id, TestContext.Current.CancellationToken));
        foreach (var record in records.Skip(1))
        {
            Assert.NotNull(await store.ReadAsync(record.Id, TestContext.Current.CancellationToken));
        }
    }

    [Fact]
    public async Task DropsTheOldestRecordOverallWhenTheStoreIsFull()
    {
        var store = new ZitadelMemoryStore();
        var expires = DateTimeOffset.UtcNow.AddHours(1);
        var records = Enumerable.Range(0, 100_000).Select(index => MemoryRecord($"user-{index}", expires)).ToList();
        foreach (var record in records) await store.CreateAsync(record, TestContext.Current.CancellationToken);
        var newest = MemoryRecord("user-overflow", expires);
        await store.CreateAsync(newest, TestContext.Current.CancellationToken);
        Assert.Null(await store.ReadAsync(records[0].Id, TestContext.Current.CancellationToken));
        Assert.NotNull(await store.ReadAsync(newest.Id, TestContext.Current.CancellationToken));
        foreach (var record in records.Skip(1))
        {
            Assert.NotNull(await store.ReadAsync(record.Id, TestContext.Current.CancellationToken));
        }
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
    public async Task ReadsTheIdentityOfTheUser()
    {
        var opened = await Open(Server().Source, $"{Own}=tok");
        Assert.Empty(opened.Cookies);
        var session = opened.Session!;
        Assert.Equal(("ada", "ada@example.com", "email", "Ada", "tok"),
            (session.UserId.Value, session.Identifier, session.IdentifierProperty, session.Display, session.AccessToken().Reveal()));
    }

    [Fact]
    public async Task FailsWithoutACookieToSet()
    {
        var source = Hosted("abc", new ZitadelServices(new Stub(_ => throw new HttpRequestException("down")))).ForServer("https://zitadel.example.com", false);
        await Support.CodeAsync("server_unavailable", () => Open(source, $"{Own}=tok"));
    }

    [Fact]
    public async Task RemembersTheAnswerInEveryCopy()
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
    public async Task KeepsTheCookieUntilTheSessionEnds()
    {
        var opened = await Open(Server().Source, $"{Shared}=tok");
        Assert.Equal("ada", opened.Session!.UserId.Value);
        Assert.Matches($"^{Own}=tok; Path=/; Max-Age=[1-9]\\d*; HttpOnly; SameSite=Lax; Secure$", Assert.Single(opened.Cookies));
    }

    [Fact]
    public async Task IsACookieOfTheBrowserSessionWithoutAnEnd()
    {
        var endless = Live.Replace("\"expires_at\":\"2100-01-01T00:00:00Z\",", "", StringComparison.Ordinal);
        Assert.Equal([$"{Own}=tok; Path=/; HttpOnly; SameSite=Lax; Secure"], (await Open(Server(200, endless).Source, $"{Shared}=tok")).Cookies);
    }

    [Fact]
    public async Task ClearsADeadCookieOfTheServer() =>
        Assert.Equal([$"{Shared}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"], (await Open(Server(401).Source, $"{Shared}=dead")).Cookies);

    [Fact]
    public void NamesTheCookieForEachRequest()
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
    public async Task EndsItAtZitadelAndClearsTheCookie()
    {
        var (source, calls) = Server();
        Assert.Equal([$"{Own}=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"], await source.SignOutAsync(Cookie($"{Own}=tok"), TestContext.Current.CancellationToken));
        Assert.Contains("DELETE /api/v1/projects/abc/sessions/me", calls);
    }

    [Fact]
    public async Task DoesTheSameForASessionThatItLoaded()
    {
        var (other, sent) = Server();
        var session = (await other.LoadAsync(Cookie($"{Own}=tok"), TestContext.Current.CancellationToken))!;
        Assert.Contains($"{Own}=; Path=/; Max-Age=0", (await other.EndAsync(session, TestContext.Current.CancellationToken))[0], StringComparison.Ordinal);
        Assert.Contains("DELETE /api/v1/projects/abc/sessions/me", sent);
        Assert.Empty(await other.SaveAsync(session, TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task HandlesTheAnswerOfTheProject()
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
    public void NeedsItsSettings()
    {
        var (project, secret, services) = (ZitadelProjectId.From("abc"), ZitadelSecret.From("x"), new ZitadelServices());
        Support.Field("projectId", () => new ZitadelHostedSession(default, secret, services));
        Support.Field("projectSecret", () => new ZitadelHostedSession(project, null!, services));
        Support.Field("fetch", () => new ZitadelHostedSession(project, secret, null!));
    }
}
