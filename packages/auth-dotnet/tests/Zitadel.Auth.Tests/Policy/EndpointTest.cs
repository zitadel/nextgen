using System.Diagnostics;
using System.IO.Pipelines;
using System.Text;
using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;
using static Zitadel.Auth.Tests.McpGate;
using static Zitadel.Auth.Tests.McpServers;

namespace Zitadel.Auth.Tests;

public class EndpointTest
{
    private static JsonObject McpData => JsonNode.Parse("""
    {
      "rules": {
        "open": {
          "public": true
        },
        "plain": null,
        "admin": {
          "roles": [
            "admin",
            "owner"
          ]
        },
        "scoped": {
          "scopes": [
            "todos:delete"
          ]
        },
        "strong": {
          "login": {
            "mfa": true
          }
        },
        "team": {
          "team": {
            "argument": "team_id"
          }
        },
        "broken": {
          "public": "yes"
        }
      },
      "callers": {
        "ada": {
          "team": "acme",
          "roles": [],
          "scopes": [],
          "mfa": false
        },
        "boss": {
          "team": "acme",
          "roles": [
            "admin",
            "owner"
          ],
          "scopes": [
            "todos:delete"
          ],
          "mfa": true
        },
        "lead": {
          "team": "acme",
          "roles": [
            "owner"
          ],
          "scopes": [],
          "mfa": false
        }
      },
      "malformedRules": [
        {
          "rols": [
            "a"
          ]
        },
        {
          "public": "false"
        },
        {
          "roles": [
            ""
          ]
        },
        {
          "login": {
            "maxAgeSeconds": 0
          }
        },
        {
          "callers": []
        },
        {
          "callers": [
            "robot"
          ]
        },
        {
          "public": true,
          "roles": [
            "a"
          ]
        },
        "public",
        null
      ],
      "cases": [
        {
          "name": "list without a token",
          "caller": null,
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/list"
          },
          "contains": "open"
        },
        {
          "name": "public without a token",
          "caller": null,
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "open",
              "arguments": {}
            }
          }
        },
        {
          "name": "no token",
          "caller": null,
          "status": 401,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "plain",
              "arguments": {}
            }
          },
          "contains": "resource_metadata"
        },
        {
          "name": "unknown tool without a token",
          "caller": null,
          "status": 401,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "nope",
              "arguments": {}
            }
          }
        },
        {
          "name": "token",
          "caller": "ada",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "plain",
              "arguments": {}
            }
          }
        },
        {
          "name": "no role",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "admin",
              "arguments": {}
            }
          }
        },
        {
          "name": "role",
          "caller": "boss",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "admin",
              "arguments": {}
            }
          }
        },
        {
          "name": "one of two roles",
          "caller": "lead",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "admin",
              "arguments": {}
            }
          }
        },
        {
          "name": "no scope",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "scoped",
              "arguments": {}
            }
          },
          "contains": "insufficient_scope"
        },
        {
          "name": "scope",
          "caller": "boss",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "scoped",
              "arguments": {}
            }
          }
        },
        {
          "name": "weak login",
          "caller": "ada",
          "status": 401,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "strong",
              "arguments": {}
            }
          },
          "contains": "insufficient_user_authentication"
        },
        {
          "name": "strong login",
          "caller": "boss",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "strong",
              "arguments": {}
            }
          }
        },
        {
          "name": "own team",
          "caller": "ada",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "team",
              "arguments": {
                "team_id": "acme"
              }
            }
          }
        },
        {
          "name": "other team",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "team",
              "arguments": {
                "team_id": "evil"
              }
            }
          }
        },
        {
          "name": "unknown tool",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "nope",
              "arguments": {}
            }
          }
        },
        {
          "name": "unknown resource subscription",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "subscriptions/listen",
            "params": {
              "notifications": {
                "resourceSubscriptions": [
                  "todo://x"
                ]
              }
            }
          }
        },
        {
          "name": "unknown completion reference",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "completion/complete",
            "params": {
              "ref": {
                "type": "ref/other"
              }
            }
          }
        },
        {
          "name": "subscribe to unknown resource",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/subscribe",
            "params": {
              "uri": "todo://x"
            }
          }
        },
        {
          "name": "broken rule",
          "caller": "ada",
          "status": 500,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/call",
            "params": {
              "name": "broken",
              "arguments": {}
            }
          }
        },
        {
          "name": "repeated key",
          "caller": "boss",
          "status": 400,
          "request": "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\",\"method\":\"tools/call\"}"
        },
        {
          "name": "key in another case",
          "caller": "boss",
          "status": 400,
          "request": "{\"jsonrpc\":\"2.0\",\"id\":1,\"Method\":\"tools/call\"}"
        },
        {
          "name": "name in another case",
          "caller": "boss",
          "status": 400,
          "request": "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"NAME\":\"admin\"}}"
        },
        {
          "name": "batch",
          "caller": "boss",
          "status": 400,
          "request": "[{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}]"
        },
        {
          "name": "resources/subscribe on a protected resource",
          "caller": "ada",
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/subscribe",
            "params": {
              "uri": "todo://secret"
            }
          },
          "status": 403
        },
        {
          "name": "resources/unsubscribe on a protected resource",
          "caller": "ada",
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/unsubscribe",
            "params": {
              "uri": "todo://secret"
            }
          },
          "status": 403
        },
        {
          "name": "resources/read on a protected resource",
          "caller": "ada",
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "todo://secret"
            }
          },
          "status": 403
        },
        {
          "name": "completion on a protected prompt",
          "caller": "ada",
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "completion/complete",
            "params": {
              "ref": {
                "type": "ref/prompt",
                "name": "audit"
              },
              "argument": {
                "name": "a",
                "value": ""
              }
            }
          },
          "status": 403
        },
        {
          "name": "protected prompt",
          "caller": "ada",
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "prompts/get",
            "params": {
              "name": "audit"
            }
          },
          "status": 403
        },
        {
          "name": "protected prompt with the role",
          "caller": "boss",
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "prompts/get",
            "params": {
              "name": "audit"
            }
          },
          "status": 200
        },
        {
          "name": "invalid UTF-8",
          "caller": "boss",
          "requestBase64": "eyJqc29ucnBjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==",
          "status": 400
        },
        {
          "name": "completion on a protected resource template",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "completion/complete",
            "params": {
              "ref": {
                "type": "ref/resource",
                "uri": "todo://item/{id}"
              },
              "argument": {
                "name": "id",
                "value": "1"
              }
            }
          }
        },
        {
          "name": "read of a protected resource template",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "todo://item/7"
            }
          }
        },
        {
          "name": "a template serves another address",
          "caller": "ada",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://public"
            }
          }
        },
        {
          "name": "the static resource with the role",
          "caller": "boss",
          "status": 200,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://secret"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc://secret/",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://secret/"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc://secret?x=1",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://secret?x=1"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc://./secret",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://./secret"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc://../secret",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://../secret"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc:///secret",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc:///secret"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc:/secret",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc:/secret"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc:secret",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc:secret"
            }
          }
        },
        {
          "name": "another spelling of a static resource: doc://%2E/secret",
          "caller": "ada",
          "status": 403,
          "body": {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "resources/read",
            "params": {
              "uri": "doc://%2E/secret"
            }
          }
        }
      ],
      "resources": {
        "doc://secret": {
          "roles": [
            "owner"
          ]
        },
        "todo://secret": {
          "roles": [
            "owner"
          ]
        }
      },
      "prompts": {
        "audit": {
          "roles": [
            "owner"
          ]
        }
      },
      "resourceTemplates": {
        "doc://{+path}": {},
        "todo://item/{id}": {
          "roles": [
            "owner"
          ]
        }
      }
    }
    """)!.AsObject();

    private static JsonObject McpGateData => JsonNode.Parse("""
    {
      "callers": {
        "ada": { "team": "acme", "roles": [], "scopes": [] },
        "boss": { "team": "acme", "roles": ["admin"], "scopes": ["todos:delete"] }
      },
      "visibility": {
        "entries": {
          "open": { "public": true },
          "plain": null,
          "admin": { "roles": ["admin"] },
          "admin_shown": { "roles": ["admin"], "visibleToEveryone": true },
          "admin_hidden": { "roles": ["admin"], "visibleToEveryone": false },
          "team_shown": { "team": { "required": true }, "visibleToEveryone": true },
          "scoped": { "scopes": ["todos:delete"] },
          "plain_shown": { "visibleToEveryone": true }
        },
        "lists": [
          { "visibleToEveryone": false, "caller": null, "names": ["admin_shown", "open", "plain", "plain_shown", "team_shown"] },
          { "visibleToEveryone": false, "caller": "ada", "names": ["admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": false, "caller": "boss", "names": ["admin", "admin_hidden", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": true, "caller": null, "names": ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": true, "caller": "ada", "names": ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] },
          { "visibleToEveryone": true, "caller": "boss", "names": ["admin", "admin_hidden", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"] }
        ],
        "calls": [
          { "caller": null, "tool": "admin_shown", "status": 401 },
          { "caller": null, "tool": "plain_shown", "status": 401 },
          { "caller": "ada", "tool": "admin_shown", "status": 403 },
          { "caller": "ada", "tool": "admin", "status": 403 },
          { "caller": "ada", "tool": "plain_shown", "status": 200 },
          { "caller": "boss", "tool": "admin_shown", "status": 200 }
        ],
        "malformed": [
          { "visibleToEveryone": "yes" },
          { "visibleToEveryone": null },
          { "public": true, "visibleToEveryone": true }
        ]
      },
      "policy": {
        "entries": {
          "open": { "rule": { "public": true } },
          "plain": {},
          "admin": { "rule": { "roles": ["admin"] } },
          "admin_shown": { "rule": { "roles": ["admin"], "visibleToEveryone": true } },
          "plain_hidden": { "rule": { "visibleToEveryone": false } }
        },
        "anonymousLists": [
          { "visibleToEveryone": false, "names": ["admin_shown", "open", "plain"] },
          { "visibleToEveryone": true, "names": ["admin", "admin_shown", "open", "plain"] }
        ],
        "anonymousCalls": [
          { "name": "plain", "status": 401 },
          { "name": "open", "status": 200 }
        ]
      },
      "sessions": [
        {
          "name": "the first token claims a session without one",
          "opener": null,
          "requests": [
            { "caller": null, "method": "tools/list", "status": 200 },
            { "caller": "ada", "method": "tools/call", "status": 200 },
            { "caller": "ada", "method": "tools/list", "status": 200 },
            { "caller": "boss", "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/call", "status": 401 },
            { "caller": "ada", "method": "tools/call", "status": 200 }
          ]
        },
        {
          "name": "a session opened with a token",
          "opener": "ada",
          "requests": [
            { "caller": "boss", "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/list", "status": 404 },
            { "caller": null, "method": "tools/call", "status": 401 },
            { "caller": "ada", "method": "tools/list", "status": 200 }
          ]
        }
      ],
      "streams": [
        { "opener": null, "caller": null, "method": "GET", "status": 200 },
        { "opener": null, "caller": null, "method": "DELETE", "status": 204 },
        { "opener": "ada", "caller": null, "method": "GET", "status": 404 },
        { "opener": "ada", "caller": null, "method": "DELETE", "status": 404 },
        { "opener": "ada", "caller": "boss", "method": "DELETE", "status": 404 }
      ],
      "uris": {
        "resources": {
          "https://tools.example/secret": { "roles": ["admin"] },
          "note://vault/secret": { "roles": ["admin"] },
          "file:///docs/admin": { "roles": ["admin"] },
          "http://tools.example/plain": { "roles": ["admin"] },
          "https://[::1]/secret": { "roles": ["admin"] },
          "doc://list": null
        },
        "templates": ["doc://{+path}", "https://{+rest}", "http://{+rest}", "note://{+rest}", "file://{+rest}"],
        "cases": [
          { "caller": "ada", "uri": "doc://a%20b", "status": 200 },
          { "caller": "ada", "uri": "doc://a%3Ab", "status": 200 },
          { "caller": "ada", "uri": "doc://list", "status": 200 },
          { "caller": "ada", "uri": "doc://list?page=2", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example/other", "status": 200 },
          { "caller": "boss", "uri": "https://tools.example/secret", "status": 200 },
          { "caller": "ada", "uri": "https://tools.example/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example./secret", "status": 403 },
          { "caller": "ada", "uri": "https://u@tools.example/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:443/secret", "status": 403 },
          { "caller": "ada", "uri": "https://u@tools.example.:443/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:0443/secret", "status": 403 },
          { "caller": "ada", "uri": "file://u@/docs/admin", "status": 403 },
          { "caller": "ada", "uri": "https://u:pw@tools.example/secret/", "status": 403 },
          { "caller": "ada", "uri": "http://tools.example:80/plain", "status": 403 },
          { "caller": "ada", "uri": "https://[::1]:443/secret", "status": 403 },
          { "caller": "ada", "uri": "https://tools.example:8443/secret", "status": 200 },
          { "caller": "ada", "uri": "https://tools.example.org/secret", "status": 200 },
          { "caller": "ada", "uri": "note://vault./secret", "status": 403 },
          { "caller": "ada", "uri": "note://u@vault/secret", "status": 403 },
          { "caller": "ada", "uri": "note://vault/other", "status": 200 }
        ]
      },
      "noAnonymousListing": { "method": "tools/list", "status": 401 },
      "addresses": [
        { "resource": "https://tools.example.com:443/mcp", "allowed": [], "host": "tools.example.com", "origin": "https://tools.example.com", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": [], "host": "tools.example.com:443", "origin": "https://tools.example.com:443", "status": 204 },
        { "resource": "http://localhost:80/mcp", "allowed": [], "host": "localhost", "origin": "http://localhost", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": ["https://app.example.com:443"], "host": "tools.example.com", "origin": "https://app.example.com", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": ["http://app.example.com"], "host": "tools.example.com", "origin": "http://app.example.com:80", "status": 204 },
        { "resource": "https://tools.example.com/mcp", "allowed": ["https://app.example.com:8443"], "host": "tools.example.com", "origin": "https://app.example.com", "status": 403 },
        { "resource": "https://tools.example.com:443/mcp", "allowed": [], "host": "other.example.com", "origin": "https://tools.example.com", "status": 421 }
      ]
    }
    """)!.AsObject();

    private const string Url = McpGate.Url;

    private static readonly JsonObject User = [];
    private static readonly Uri Metadata = new("https://mcp.example.com/.well-known/oauth-protected-resource/mcp");

    private static JsonObject Sub(string name) => new() { ["sub"] = name };

    private static JsonObject Machine => Claims("""{"sub":"s","client_id":"s","sid":null,"auth_time":null}""");

    private static (string, string)[] Session(string id = "s1") => [("mcp-session-id", id)];

    private static Task<HttpResponseMessage> Empty(string? session = null)
    {
        var response = new HttpResponseMessage { Content = new ByteArrayContent([]) };
        if (session is not null) response.Headers.TryAddWithoutValidation("mcp-session-id", session);
        return Task.FromResult(response);
    }

    /// <summary>Opens the session s1 and answers everything else with nothing.</summary>
    private static Task<HttpResponseMessage> Sessionful(HttpRequestMessage request, CancellationToken cancellationToken) =>
        Empty(request.Headers.Contains("mcp-session-id") ? null : "s1");

    private static async Task<JsonObject> ReadAsync(HttpRequestMessage request) =>
        request.Content is null ? [] : JsonNode.Parse(await request.Content.ReadAsStringAsync())!.AsObject();

    private sealed class Verifier(string claims) : IZitadelTokenVerifier
    {
        public Task<ZitadelPrincipal> VerifyAsync(ZitadelAccessToken token, ZitadelExpectation want, CancellationToken cancellationToken = default) =>
            Task.FromResult(new ZitadelV5Dialect().Principal(new ZitadelClaims(JsonNode.Parse(claims)!.AsObject().Element()), token));
    }

    private sealed class Refusing : IZitadelProofChecker
    {
        public List<string?> Seen { get; } = [];
        public bool Passes { get; init; }
        public bool BindsKey => false;

        public Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims,
            CancellationToken cancellationToken = default)
        {
            Seen.Add(claims.Get("sub")?.GetString());
            return Passes
                ? Task.FromResult<IReadOnlyDictionary<string, string>>(new Dictionary<string, string>())
                : throw new ZitadelAuthException(ZitadelErrorCode.ProofInvalid);
        }
    }

    public class Configuration
    {
        [Theory]
        [InlineData("resourceUrl")]
        [InlineData("metadataUrl")]
        [InlineData("bodyLimit")]
        [InlineData("callers")]
        [InlineData("origins")]
        public void RefusesToStartWithAWrong(string field) => Support.Field(field, () => new McpGate(Tools(), o => field switch
        {
            "resourceUrl" => o with { ResourceUrl = ZitadelResourceUrl.From("http://mcp.example.com") },
            "metadataUrl" => o with { MetadataUrl = "https://other.example/x" },
            "bodyLimit" => o with { BodyLimit = 1 },
            "callers" => o with { Callers = [] },
            _ => o with { Origins = ["not an origin"] },
        }));
    }

    public class DiscoveryDocumentsAndHosts
    {
        [Fact]
        public async Task ServesItsMetadataWithTheScopesOfTheRules()
        {
            var answer = await new McpGate(Todos()).SendAsync(HttpMethod.Get, url: Metadata.AbsoluteUri);
            var document = JsonNode.Parse(answer.Text)!;
            Assert.Equal(Url, document["resource"].Text());
            Assert.Equal(["todos:delete"], document["scopes_supported"].Texts());
        }

        [Fact]
        public async Task RefusesAnotherHost()
        {
            var gate = new McpGate(Todos());
            Assert.Equal(421, (await gate.RequestAsync("ping", headers: [("host", "evil.example")])).Status);
            // Without a token a GET reaches the server.
            Assert.Equal(200, (await gate.SendAsync(HttpMethod.Get)).Status);
        }

        [Theory]
        [InlineData(Url, "mcp.example.com:443", 200)]
        [InlineData("https://mcp.example.com:443/mcp", "mcp.example.com", 200)]
        [InlineData("http://localhost:80/mcp", "localhost", 200)]
        [InlineData("http://[::1]:80/mcp", "[::1]", 200)]
        [InlineData("http://[::1]/mcp", "[::1]:80", 200)]
        [InlineData(Url, "mcp.example.com:80", 421)]
        [InlineData(Url, "mcp.example.com:8443", 421)]
        public async Task ServesTheHost(string resource, string host, int status)
        {
            var gate = new McpGate(Hard(), o => o with { ResourceUrl = ZitadelResourceUrl.From(resource) });
            Assert.Equal(status, (await gate.RequestAsync("tools/list", headers: [("host", host)])).Status);
        }

        [Fact]
        public async Task TakesATokenForThePortlessFormOfAnAddressWithTheDefaultPort()
        {
            var gate = new McpGate(Hard(), o => o with
            {
                ResourceUrl = ZitadelResourceUrl.From("https://mcp.example.com:443/mcp"),
                Audiences = null,
            });
            Assert.Equal(200, (await gate.RequestAsync("ping", claims: new() { ["aud"] = Url })).Status);
        }

        [Theory]
        [InlineData("other", Url, 401)]
        [InlineData("other", "other", 200)]
        [InlineData(null, Url, 200)]
        public async Task AcceptsOnlyTheConfiguredAudiences(string? listed, string audience, int status)
        {
            var gate = new McpGate(Hard(), o => o with { Audiences = listed is null ? [] : [ZitadelAudience.From(listed)] });
            Assert.Equal(status, (await gate.RequestAsync("ping", claims: new() { ["aud"] = audience })).Status);
        }

        [Fact]
        public async Task TakesAConfiguredHostWithTheDefaultPort()
        {
            var gate = new McpGate(Hard(), o => o with { Hosts = ["Other.example:443"] });
            Assert.Equal(200, (await gate.RequestAsync("tools/list", headers: [("host", "other.example")])).Status);
        }
    }

    public class ATemporaryErrorOfTheDeciderDoesNotClaimASession
    {
        private sealed class FailsOnce : IZitadelDecider
        {
            private bool _failed;

            public IReadOnlyList<string> Answers => ["scope"];

            public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default)
            {
                if (!_failed)
                {
                    _failed = true;
                    throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable);
                }
                return Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(_ => new ZitadelAnswer(true))]);
            }
        }

        [Fact]
        public async Task AnswersTheTemporaryErrorInsteadOfContinuingWithAnAnonymousSession()
        {
            var gate = new McpGate(Sessionful, o => o with { Scopes = [ZitadelScope.From("todos:delete")] }, auth: o => o with { Decider = new FailsOnce() });
            await gate.RequestAsync("initialize");
            Assert.Equal(503, (await gate.RequestAsync("ping", claims: User, headers: Session())).Status);
        }
    }

    public class Gate
    {
        [Fact]
        public async Task LetsAnybodyListAndCallPublicTools()
        {
            var gate = new McpGate(Todos());
            Assert.Equal(200, (await gate.RequestAsync("tools/list")).Status);
            Assert.Contains("open by nobody", (await gate.CallAsync("open")).Text);
        }

        [Fact]
        public async Task GivesTheToolItsCaller() =>
            Assert.Contains("plain by user-1", (await new McpGate(Todos()).CallAsync("plain", User)).Text);

        [Theory]
        [InlineData("plain", null, "{}", 401)]
        [InlineData("unknown", null, "{}", 401)]
        [InlineData("unknown", "{}", "{}", 403)]
        [InlineData("admin", "{}", "{}", 403)]
        [InlineData("admin", """{"urn:zitadel:iam:org:project:roles":{"admin":{"t":"x"}},"urn:zitadel:iam:user:resourceowner:id":"t"}""", "{}", 200)]
        [InlineData("scoped", "{}", "{}", 403)]
        [InlineData("scoped", """{"scope":"todos:delete"}""", "{}", 200)]
        [InlineData("own_team", """{"urn:zitadel:iam:user:resourceowner:id":"t"}""", """{"team_id":"other"}""", 403)]
        [InlineData("own_team", """{"urn:zitadel:iam:user:resourceowner:id":"t"}""", """{"team_id":"t"}""", 200)]
        [InlineData("strong", "{}", "{}", 401)]
        [InlineData("strong", """{"amr":["mfa"]}""", "{}", 200)]
        [InlineData("broken", "{}", "{}", 500)]
        [InlineData("plain", """{"sub":"s","client_id":"s","sid":null,"auth_time":null}""", "{}", 403)]
        [InlineData("plain", """{"aud":"other"}""", "{}", 401)]
        public async Task Answers(string name, string? claims, string arguments, int status)
        {
            var answer = await new McpGate(Todos()).CallAsync(name, claims is null ? null : Claims(claims), Claims(arguments));
            Assert.Equal(status, answer.Status);
        }

        [Fact]
        public async Task NamesTheMissingScopeAndTheNeededLoginInTheChallenge()
        {
            var gate = new McpGate(Todos());
            Assert.Contains("scope=\"todos:delete\"", (await gate.CallAsync("scoped")).Header("www-authenticate"));
            Assert.Contains("error=\"insufficient_user_authentication\", acr_values=\"mfa\"",
                (await gate.CallAsync("strong", User)).Header("www-authenticate"));
            Assert.True(string.IsNullOrEmpty((await gate.CallAsync("admin", User)).Header("www-authenticate")));
        }

        [Theory]
        [InlineData("plain", null, 401)]
        [InlineData("scoped", "{}", 403)]
        [InlineData("plain", """{"aud":"other"}""", 401)]
        public async Task RefusesByAnEmptyBody(string name, string? claims, int status)
        {
            var answer = await new McpGate(Todos()).CallAsync(name, claims is null ? null : Claims(claims));
            Assert.Equal((status, ""), (answer.Status, answer.Text));
        }

        [Fact]
        public async Task AppliesTheRuleOfAResource() => Assert.Equal(403,
            (await new McpGate(Todos()).RequestAsync("resources/read", new() { ["uri"] = "todo://archive" }, User)).Status);

        [Fact]
        public async Task RefusesAnUnknownMethodThatNamesAnEntry() => Assert.Equal(403,
            (await new McpGate(Todos()).RequestAsync("tools/run", new() { ["name"] = "plain" }, User)).Status);

        [Fact]
        public async Task RefusesABatch() =>
            Assert.Equal(400, (await new McpGate(Todos()).PostAsync($"[{Message("ping")}]")).Status);

        [Theory]
        [InlineData("repeated", 400)]
        [InlineData("too large", 413)]
        [InlineData("[]", 400)]
        public async Task RefusesTheBody(string kind, int status)
        {
            var body = kind switch
            {
                "repeated" => """{"method":"ping","method":"tools/call"}""",
                "too large" => $$"""{"a":"{{new string('x', 70_000)}}"}""",
                _ => kind,
            };
            var gate = new McpGate(Todos(), o => o with { BodyLimit = 64 * 1024 });
            Assert.Equal(status, (await gate.PostAsync(body)).Status);
        }

        [Fact]
        public async Task RefusesATokenThatIsBoundToAKeyWithoutAChecker() => Assert.Equal(401,
            (await new McpGate(Todos()).SendAsync(HttpMethod.Get, claims: Claims("""{"cnf":{"jkt":"x"}}"""))).Status);

        [Fact]
        public async Task AsksEveryChecker()
        {
            var checker = new Refusing();
            var gate = new McpGate(Todos(), o => o with { Proofs = [checker] });
            Assert.Equal(401, (await gate.SendAsync(HttpMethod.Get, claims: User)).Status);
            Assert.Equal(["user-1"], checker.Seen);
        }

        [Fact]
        public async Task AnswersFromAHandlerThatRejectsTheOldProtocol()
        {
            var server = Hard();
            var gate = new McpGate((request, cancellationToken) =>
                request.Headers.Contains("mcp-protocol-version")
                    ? server.HandleAsync(request, cancellationToken)
                    : Task.FromResult(new HttpResponseMessage(System.Net.HttpStatusCode.BadRequest) { Content = new StringContent("old") }));
            // The call itself is in the old form, so the server refuses it, and not the gate.
            Assert.NotEqual(503, (await gate.RequestAsync("tools/call", new() { ["name"] = "plain" }, User)).Status);
        }

        [Theory]
        [InlineData(null, """{"urn:zitadel:iam:org:project:roles":{"admin":{"t":"x"}}}""")]
        [InlineData("""{"sub":"u","sid":"s","roles":["admin"]}""", "{}")]
        public async Task GivesTheToolNoRolesWithoutATeam(string? verified, string claims)
        {
            bool? holds = null;
            var gate = new McpGate((request, _) =>
            {
                holds = ZitadelMcpEndpoint.Caller(request)?.Holds(ZitadelRole.From("admin"));
                return Empty();
            }, o => verified is null ? o : o with { Verifier = new Verifier(verified) });
            await gate.RequestAsync("ping", claims: Claims(claims));
            Assert.False(holds);
        }

        [Fact]
        public async Task RefusesABoundTokenWhenNoCheckerBindsKeys()
        {
            var gate = new McpGate(Hard(), o => o with { Proofs = [new Refusing { Passes = true }] });
            var answer = await gate.RequestAsync("tools/call", new() { ["name"] = "plain" }, Claims("""{"cnf":{}}"""));
            Assert.Equal(401, answer.Status);
        }

        [Fact]
        public async Task ReturnsOnlyAPrincipalThatTheGateWrote()
        {
            var callers = new List<string?>();
            var gate = new McpGate((request, _) =>
            {
                callers.Add(ZitadelMcpEndpoint.Caller(request)?.Id.Value);
                return Empty();
            });
            await gate.RequestAsync("ping", headers: [("x-principal", "u")]);
            await gate.RequestAsync("ping", claims: User);
            Assert.Equal([null, "user-1"], callers);
        }
    }

    public class ACustomDeciderAnswersTheRolesAndScopesOfACall
    {
        private sealed class Ruling(string kind, Func<ZitadelQuestion, ZitadelAnswer> answer) : IZitadelDecider
        {
            public IReadOnlyList<string> Answers => [kind];

            public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
                Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(answer)]);
        }

        private static McpGate Gated(string kind, Func<ZitadelQuestion, ZitadelAnswer> answer) =>
            new(Todos().HandleAsync, auth: o => o with { Decider = new Ruling(kind, answer) });

        [Fact]
        public async Task RefusesARoleTheDeciderDenies() =>
            Assert.Equal(403, (await Gated("role", _ => new(false, "denied")).CallAsync("admin", TeamAdmin)).Status);

        [Fact]
        public async Task RefusesAScopeTheDeciderDenies() =>
            Assert.Equal(403, (await Gated("scope", _ => new(false, "denied")).CallAsync("scoped", Claims("""{"scope":"todos:delete"}"""))).Status);

        [Fact]
        public async Task AnswersATemporaryErrorOfTheDeciderAsTheGuardsDo() =>
            Assert.Equal(503, (await Gated("role", _ => throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable)).CallAsync("admin", TeamAdmin)).Status);

        [Fact]
        public async Task RefusesAnErrorOfTheDeciderThatIsNotTemporary() =>
            Assert.Equal(403, (await Gated("role", _ => throw new InvalidOperationException("broken")).CallAsync("admin", TeamAdmin)).Status);
    }

    public class AResourceAddressMustBeInNormalForm
    {
        [Fact]
        public async Task AppliesEveryRuleOfBothFormsOfAUri() => Assert.Equal(403,
            (await new McpGate(Todos()).RequestAsync("resources/read", new() { ["uri"] = "todo://arch\tive" }, User)).Status);

        [Theory]
        [InlineData("https://files.example/public/../secret")]
        [InlineData("https://files.example/public/%2e%2e/secret")]
        public async Task RefusesAUriThatIsNotWrittenAsItIsServed(string uri)
        {
            var gate = new McpGate(Hard());
            Assert.Equal(403, (await gate.RequestAsync("resources/read", new() { ["uri"] = uri }, User)).Status);
            Assert.Equal(403, (await gate.RequestAsync("resources/subscribe", new() { ["uri"] = uri }, User)).Status);
        }
    }

    public class TheRulesAreReadOnceAndAgainAfterAChange
    {
        [Fact]
        public async Task ListsTheRulesAsTheCallerWhenTheyDifferPerCaller()
        {
            var server = Todos();
            var seen = new List<bool>();
            var gate = new McpGate((request, cancellationToken) =>
            {
                seen.Add(request.Headers.Contains("authorization"));
                return server.HandleAsync(request, cancellationToken);
            }, o => o with { RulesPerRequest = true });
            await gate.CallAsync("plain", User);
            Assert.Equal([true, true, true, true, true], seen);
        }

        private sealed class Slowly(byte[] bytes) : MemoryStream(bytes)
        {
            public override ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken cancellationToken = default) =>
                base.ReadAsync(buffer[..Math.Min(30, buffer.Length)], cancellationToken);
        }

        [Fact]
        public async Task ReadsTheRulesAgainAfterListChangedAlsoAcrossChunks()
        {
            var lists = 0;
            var announce = false;
            var gate = new McpGate(async (request, _) =>
            {
                var method = (await ReadAsync(request))["method"].Text();
                if (method.EndsWith("/list", StringComparison.Ordinal))
                {
                    lists++;
                    return Stub.Json("""{"result":{"tools":[{"name":"a"}]}}""");
                }
                if (!announce) return Stub.Json("{}");
                var content = new StreamContent(new Slowly("data: {\"method\":\"notifications/tools/list_changed\"}\n\n"u8.ToArray()));
                content.Headers.TryAddWithoutValidation("content-type", "text/event-stream");
                return new HttpResponseMessage { Content = content };
            });
            await gate.CallAsync("a", User);
            await gate.CallAsync("a", User);
            var once = lists;
            announce = true;
            await gate.CallAsync("a", User);
            await gate.CallAsync("a", User);
            Assert.Equal(once * 2, lists);
        }
    }

    public class SubscriptionsAndCallersWithoutAToken
    {
        [Theory]
        [InlineData("""["todo://archive"]""", 403)]
        [InlineData("""["nothing://x"]""", 403)]
        [InlineData("[1]", 400)]
        public async Task AppliesTheRuleOfEachResource(string uris, int status)
        {
            var parameters = new JsonObject { ["notifications"] = new JsonObject { ["resourceSubscriptions"] = JsonNode.Parse(uris) } };
            Assert.Equal(status, (await new McpGate(Todos()).RequestAsync("subscriptions/listen", parameters, User)).Status);
        }

        private static JsonObject Listen(int count) => new()
        {
            ["notifications"] = new JsonObject
            {
                ["resourceSubscriptions"] = new JsonArray([.. Enumerable.Range(0, count).Select(at => (JsonNode)$"todo://{at}")]),
            },
        };

        [Fact]
        public async Task DoesNotRefuseNineteenSubscriptionsOfOneCall() =>
            Assert.NotEqual(400, (await new McpGate(Todos()).RequestAsync("subscriptions/listen", Listen(19), User)).Status);

        [Fact]
        public async Task RefusesTwentySubscriptionsOfOneCall() =>
            Assert.Equal(400, (await new McpGate(Todos()).RequestAsync("subscriptions/listen", Listen(20), User)).Status);
    }

    private static FakeMcpServer Vectored()
    {
        var file = McpData;
        var server = new FakeMcpServer();
        foreach (var (name, rule) in file["rules"]!.AsObject()) server.Tools.Add((name, rule is null ? null : Access(rule.ToJsonString())));
        var malformed = file["malformedRules"]!.AsArray();
        // A rule that is `null` is broken, and not a missing rule.
        for (var index = 0; index < malformed.Count; index++)
            server.Tools.Add(($"malformed{index}", Access(malformed[index]?.ToJsonString() ?? "null")));
        foreach (var (uri, rule) in file["resources"]!.AsObject()) server.Resources.Add((uri, rule is null ? null : Access(rule.ToJsonString())));
        foreach (var (name, rule) in file["prompts"]!.AsObject()) server.Prompts.Add((name, rule is null ? null : Access(rule.ToJsonString())));
        foreach (var (uri, rule) in file["resourceTemplates"]!.AsObject())
            server.Templates.Add((uri, rule is null || rule.AsObject().Count == 0 ? null : Access(rule.ToJsonString())));
        return server;
    }

    private static JsonObject VectorCaller(McpGate gate, string name)
    {
        var caller = McpData["callers"]![name]!;
        var team = caller["team"].Text();
        return new()
        {
            ["sub"] = name,
            ["aud"] = new JsonArray(Url),
            ["scope"] = string.Join(' ', caller["scopes"].Texts()),
            ["amr"] = caller["mfa"]?.GetValue<bool>() == true ? new JsonArray("pwd", "mfa") : new JsonArray("pwd"),
            ["auth_time"] = gate.Issuer.Clock.Now().ToUnixTimeSeconds(),
            ["urn:zitadel:iam:user:resourceowner:id"] = team,
            ["urn:zitadel:iam:org:project:roles"] = new JsonObject(caller["roles"].Texts()
                .Select(r => KeyValuePair.Create(r, (JsonNode?)new JsonObject { [team] = "x" }))),
        };
    }

    public class MCPVectors
    {
        public static TheoryData<int, string> Cases => Support.Rows(McpData["cases"]!.AsArray());
        public static TheoryData<int> Malformed => [.. Enumerable.Range(0, McpData["malformedRules"]!.AsArray().Count)];

        [Theory, MemberData(nameof(Cases))]
        public async Task RunsTheCase(int index, string name)
        {
            var one = McpData["cases"]![index]!;
            var gate = new McpGate(Vectored(), o => o with { Audiences = null });
            var bytes = one["requestBase64"] is { } encoded ? Convert.FromBase64String(encoded.Text())
                : Encoding.UTF8.GetBytes(one["request"]?.Text() ?? one["body"]!.ToJsonString());
            var caller = one["caller"]?.GetValue<string>();
            var request = await gate.BuildAsync(HttpMethod.Post, null, caller is null ? null : VectorCaller(gate, caller));
            request.Content = new ByteArrayContent(bytes);
            request.Content.Headers.TryAddWithoutValidation("content-type", "application/json");
            var answer = await gate.AnswerAsync(request);
            Assert.True(one["status"]!.GetValue<int>() == answer.Status, $"{name}: {answer.Status} {answer.Text}");
            Assert.Contains(one["contains"]?.Text() ?? "", answer.Text + answer.Header("www-authenticate"));
        }

        [Theory, MemberData(nameof(Malformed))]
        public async Task AnswersTheBrokenRuleWith500(int index)
        {
            var gate = new McpGate(Vectored(), o => o with { Audiences = null });
            var answer = await gate.CallAsync($"malformed{index}", VectorCaller(gate, "boss"));
            Assert.Equal(500, answer.Status);
        }
    }

    private static JsonNode Shared => McpGateData;

    private static JsonObject? SharedCaller(JsonNode? name)
    {
        if (name?.GetValue<string>() is not { } known) return null;
        var caller = Shared["callers"]![known]!;
        var team = caller["team"].Text();
        return new()
        {
            ["sub"] = known,
            ["urn:zitadel:iam:user:resourceowner:id"] = team,
            ["urn:zitadel:iam:org:project:roles"] = new JsonObject(caller["roles"].Texts()
                .Select(r => KeyValuePair.Create(r, (JsonNode?)new JsonObject { [team] = "x" }))),
            ["scope"] = string.Join(' ', caller["scopes"].Texts()),
        };
    }

    private static FakeMcpServer SharedEntries()
    {
        var server = new FakeMcpServer();
        foreach (var (name, rule) in Shared["visibility"]!["entries"]!.AsObject())
            server.Tools.Add((name, rule is null ? null : Access(rule.ToJsonString())));
        server.Sessions = true;
        return server;
    }

    private static TheoryData<int> Indexes(string section) =>
        [.. Enumerable.Range(0, section.Split('.').Aggregate(Shared, (node, key) => node[key]!).AsArray().Count)];

    public class SharedSessionVectors
    {
        public static TheoryData<int> Sessions => Indexes("sessions");

        [Theory, MemberData(nameof(Sessions))]
        public async Task KeepsTheSession(int index)
        {
            var session = Shared["sessions"]![index]!;
            var gate = new McpGate(SharedEntries());
            await gate.RequestAsync("tools/list", claims: SharedCaller(session["opener"]));
            var statuses = new List<int>();
            foreach (var one in session["requests"]!.AsArray())
            {
                var method = one!["method"].Text();
                var parameters = method == "tools/call" ? new JsonObject { ["name"] = "plain" } : null;
                statuses.Add((await gate.RequestAsync(method, parameters, SharedCaller(one["caller"]), Session())).Status);
            }
            Assert.Equal(session["requests"]!.AsArray().Select(r => r!["status"]!.GetValue<int>()), statuses);
        }
    }

    public class SharedURIVectors
    {
        public static TheoryData<int> Cases => Indexes("uris.cases");

        [Theory, MemberData(nameof(Cases))]
        public async Task AnswersTheRead(int index)
        {
            var uris = Shared["uris"]!;
            var server = new FakeMcpServer();
            foreach (var (uri, rule) in uris["resources"]!.AsObject()) server.Resources.Add((uri, rule is null ? null : Access(rule.ToJsonString())));
            foreach (var template in uris["templates"].Texts()) server.Templates.Add((template, null));
            var one = uris["cases"]![index]!;
            var answer = await new McpGate(server).RequestAsync("resources/read", new() { ["uri"] = one["uri"]!.DeepClone() },
                SharedCaller(one["caller"]));
            Assert.Equal(one["status"]!.GetValue<int>(), answer.Status);
        }

        // The SDK routes the scheme in any case.
        [Fact]
        public void MatchesTheSchemeInAnyCase() => Assert.True(Addresses.Template("note://{id}")("NOTE://1"));
    }

    public class SharedAddressVectors
    {
        public static TheoryData<int> Cases => Indexes("addresses");

        [Theory, MemberData(nameof(Cases))]
        public async Task AnswersThePreflight(int index)
        {
            var one = Shared["addresses"]![index]!;
            var resource = one["resource"].Text();
            var allowed = one["allowed"].Texts();
            var gate = new McpGate(SharedEntries(), o => o with { Origins = allowed, ResourceUrl = ZitadelResourceUrl.From(resource) });
            var answer = await gate.SendAsync(HttpMethod.Options, url: resource,
                headers: [("host", one["host"].Text()), ("origin", one["origin"].Text()), ("access-control-request-method", "POST")]);
            Assert.Equal(one["status"]!.GetValue<int>(), answer.Status);
        }
    }

    public class SharedNoAnonymousListingVectors
    {
        [Fact]
        public async Task RefusesAListWithoutAToken()
        {
            var gate = new McpGate(SharedEntries(), o => o with { AnonymousListing = false });
            var want = Shared["noAnonymousListing"]!;
            Assert.Equal(want["status"]!.GetValue<int>(), (await gate.RequestAsync(want["method"].Text())).Status);
        }
    }

    public class ACallerWithoutATokenReadsAndEndsItsSession
    {
        public static TheoryData<int> Streams => Indexes("streams");

        [Theory, MemberData(nameof(Streams))]
        public async Task AnswersTheRequestOfASession(int index)
        {
            var one = Shared["streams"]![index]!;
            var gate = new McpGate(SharedEntries());
            await gate.RequestAsync("tools/list", claims: SharedCaller(one["opener"]));
            var answer = await gate.SendAsync(new HttpMethod(one["method"].Text()), claims: SharedCaller(one["caller"]), headers: Session());
            Assert.Equal(one["status"]!.GetValue<int>(), answer.Status);
        }
    }

    public class ATemplateDoesNotBypassTheRuleOfAResource
    {
        private static Task<McpAnswer> Read(McpGate gate, string uri, JsonObject? claims = null, string method = "resources/read") =>
            gate.RequestAsync(method, new() { ["uri"] = uri }, claims);

        [Theory]
        [InlineData("note://payroll?x", 200)]
        [InlineData("note://payroll#x", 401)]
        public async Task AppliesTheRuleOfTheTemplateThatMatches(string uri, int anonymous)
        {
            // The .NET SDK does not route a query to {id}, but to the public {+rest}.
            Assert.Equal(anonymous, (await Read(new McpGate(Hard()), uri)).Status);
            var admins = new FakeMcpServer();
            admins.Templates.Add(("note://{id}", Rule(new() { Roles = ["admin"] })));
            Assert.Equal(403, (await Read(new McpGate(admins), uri, User)).Status);
        }

        [Fact]
        public async Task ReadsTheHostOfAnOwnSchemeWithoutItsCase()
        {
            var server = new FakeMcpServer();
            server.Templates.Add(("note://{+rest}", Rule(new() { Public = true })));
            server.Resources.Add(("note://vault", Rule(new() { Roles = ["admin"] })));
            Assert.Equal(401, (await Read(new McpGate(server), "note://VAULT")).Status);
        }

        [Theory]
        [InlineData("https://files.example./admin")]
        [InlineData("https://user@files.example/admin")]
        [InlineData("https://user:pw@files.example/admin")]
        [InlineData("https://files.example:443/admin")]
        [InlineData("https://u%2Fx@files.example.:443/admin")]
        [InlineData("note://files.example./admin")]
        [InlineData("note://user@files.example/admin")]
        [InlineData("note://user:pw@files.example./admin")]
        public async Task DoesNotLetItStepAroundTheRuleOfOneResource(string uri)
        {
            var gate = new McpGate(Exact());
            foreach (var method in new[] { "resources/read", "resources/subscribe" })
            {
                Assert.Equal(401, (await Read(gate, uri, method: method)).Status);
                Assert.Equal(403, (await Read(gate, uri, User, method)).Status);
            }
        }

        [Theory]
        [InlineData("https://other.example./admin")]
        [InlineData("https://user@files.example/open")]
        [InlineData("note://other.example/admin")]
        public async Task StillServesItByTheTemplate(string uri) => Assert.Equal(200, (await Read(new McpGate(Exact()), uri)).Status);

        [Theory]
        [InlineData("note://vault")]
        [InlineData("note://va\nult")]
        [InlineData("note://vault?x")]
        [InlineData("note://vault/")]
        [InlineData("note://vault//")]
        [InlineData("note://vault#x")]
        [InlineData("note://x/../vault")]
        [InlineData("note://vault/.")]
        [InlineData("note:////vault")]
        [InlineData("note://a//b")]
        [InlineData("note://%76ault")]
        [InlineData("note://./vault")]
        [InlineData("note://../vault")]
        [InlineData("note://%2E/vault")]
        [InlineData("NOTE://vault")]
        public async Task DoesNotReadTheAdminResourceAs(string uri) =>
            Assert.Equal(403, (await Read(new McpGate(Outgoing()), uri, User)).Status);

        [Fact]
        public async Task ReadsAnotherResourceOfTheTemplate() =>
            Assert.Equal(200, (await Read(new McpGate(Outgoing()), "note://shelf/1?page=2", User)).Status);

        [Theory]
        [InlineData("note://x/a%20b")]
        [InlineData("note://x/%C3%A9")]
        [InlineData("note://x/%c3%a9")]
        public async Task DoesNotReadAnAdminResourceByTheEncodedAddress(string uri)
        {
            var server = Outgoing();
            foreach (var admin in new[] { "note://x/a b", "note://x/\u00e9" }) server.Resources.Add((admin, Rule(new() { Roles = ["admin"] })));
            Assert.Equal(403, (await Read(new McpGate(server), uri, User)).Status);
        }
    }

    public class TheNamedEntryIsTheOneThatIsChecked
    {
        [Fact]
        public async Task DoesNotLetParamsRefReplaceTheNamedEntry()
        {
            var gate = new McpGate(Hard());
            static JsonObject Ref() => new() { ["type"] = "ref/prompt", ["name"] = "ask" };
            Assert.Equal(403, (await gate.RequestAsync("tools/call", new() { ["name"] = "admin", ["ref"] = Ref() }, User)).Status);
            Assert.Equal(403, (await gate.RequestAsync("resources/read", new() { ["uri"] = "note://x", ["ref"] = Ref() }, User)).Status);
        }

        [Theory]
        [InlineData("""{"City":{}}""")]
        [InlineData("""{"city":{"ZIP":"1"}}""")]
        public async Task RefusesArgumentsInAnotherLetterCase(string arguments) =>
            Assert.Equal(400, (await new McpGate(Outgoing()).CallAsync("typed", User, Claims(arguments))).Status);

    }

    public class AnotherSiteIsRefused
    {
        private const string Own = "https://mcp.example.com";

        private static Task<McpAnswer> From(McpGate gate, string origin, string method = "tools/list") =>
            gate.RequestAsync(method, headers: [("origin", origin)]);

        private static McpGate Allowing(params string[] origins) => new(Hard(), o => o with { Origins = origins });

        [Theory]
        [InlineData("https://evil.example")]
        [InlineData("null")]
        [InlineData("http://mcp.example.com")]
        public async Task RefusesTheOrigin(string origin) => Assert.Equal(403, (await From(Allowing(), origin)).Status);

        [Fact]
        public async Task TakesItsOwnOriginAndTheConfiguredOnes()
        {
            Assert.Equal(200, (await From(Allowing(), Own)).Status);
            var other = Allowing("https://app.example");
            foreach (var origin in new[] { "https://app.example", Own })
            {
                var answer = await From(other, origin);
                Assert.Equal((200, origin), (answer.Status, answer.Header("access-control-allow-origin")));
            }
        }

        [Theory]
        [InlineData("https://app.example:443", "https://app.example")]
        [InlineData("https://app.example", "https://app.example:443")]
        [InlineData("http://app.example:80", "http://app.example")]
        [InlineData(null, "https://mcp.example.com:443")]
        public async Task TakesTheOriginWithTheDefaultPort(string? allowed, string origin)
        {
            var answer = await From(Allowing(allowed is null ? [] : [allowed]), origin);
            Assert.Equal((200, origin), (answer.Status, answer.Header("access-control-allow-origin")));
        }

        [Theory]
        [InlineData("https://mcp.example.com:8443")]
        [InlineData("https://user@mcp.example.com")]
        [InlineData("https://mcp.example.com/path")]
        [InlineData("https://mcp.example.com/")]
        public async Task RefusesTheOtherSpellingOfItsOrigin(string origin) =>
            Assert.Equal(403, (await From(Allowing(), origin)).Status);

        [Fact]
        public async Task AllowsTheParameterHeadersThatTheBrowserAsksForAndNoOthers()
        {
            var answer = await Allowing().SendAsync(HttpMethod.Options, headers:
            [
                ("origin", Own), ("access-control-request-method", "POST"),
                ("access-control-request-headers", "content-type, mcp-param-region, x-evil, Mcp-Param-Tenant-Id, mcp-param-, mcp-param-a b"),
            ]);
            Assert.Equal("Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, Mcp-Protocol-Version, "
                + "Mcp-Method, Mcp-Name, mcp-param-region, Mcp-Param-Tenant-Id", answer.Header("access-control-allow-headers"));
        }

        [Fact]
        public async Task AnswersThePreflightOfAnAllowedOriginItselfWithoutAToken()
        {
            var reached = 0;
            var gate = new McpGate((_, _) =>
            {
                reached++;
                return Empty();
            });
            Task<McpAnswer> Preflight(string origin) =>
                gate.SendAsync(HttpMethod.Options, headers: [("origin", origin), ("access-control-request-method", "POST")]);
            var answer = await Preflight(Own);
            Assert.Equal(204, answer.Status);
            Assert.Equal(Own, answer.Header("access-control-allow-origin"));
            Assert.Equal("GET, POST, DELETE", answer.Header("access-control-allow-methods"));
            Assert.Equal("600", answer.Header("access-control-max-age"));
            Assert.Equal("Origin", answer.Header("vary"));
            Assert.Equal(403, (await Preflight("https://evil.example")).Status);
            Assert.Equal(0, reached);
        }

        [Fact]
        public async Task GivesThePreflightTheFixedAllowedAndExposedHeaders()
        {
            var answer = await Allowing().SendAsync(HttpMethod.Options, headers:
            [
                ("origin", Own), ("access-control-request-method", "POST"),
            ]);
            Assert.Equal("Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, Mcp-Protocol-Version, "
                + "Mcp-Method, Mcp-Name", answer.Header("access-control-allow-headers"));
            Assert.Equal("Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce", answer.Header("access-control-expose-headers"));
        }

        [Theory]
        [InlineData("tools/list", 200)]
        [InlineData("logging/setLevel", 401)]
        public async Task LetsABrowserOfAnAllowedOriginReadTheAnswer(string method, int status)
        {
            var answer = await From(Allowing("https://app.example"), "https://app.example", method);
            Assert.Equal(status, answer.Status);
            Assert.Equal("https://app.example", answer.Header("access-control-allow-origin"));
            Assert.Equal("Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce", answer.Header("access-control-expose-headers"));
            Assert.Contains("Origin", answer.Header("vary"));
        }
    }

    public class TheChallengeNamesTheScopes
    {
        private static JsonObject? Params(string? name) => name is null ? null : new() { ["name"] = name };

        [Theory]
        [InlineData("logging/setLevel", null, null)]
        [InlineData("tools/call", "plain", null)]
        [InlineData("tools/call", "scoped", null)]
        [InlineData("tools/call", "plain", "other")]
        public async Task NamesTheConfiguredScopesInThe401(string method, string? name, string? audience)
        {
            var gate = new McpGate(Hard(), o => o with { Scopes = [ZitadelScope.From("mcp")] });
            var answer = await gate.RequestAsync(method, Params(name), audience is null ? null : new() { ["aud"] = audience });
            Assert.Equal(401, answer.Status);
            Assert.Matches("scope=\"mcp[ \"]", answer.Header("www-authenticate"));
        }

        [Theory]
        [InlineData("logging/setLevel", null, null)]
        [InlineData("tools/call", "plain", null)]
        [InlineData("tools/call", "plain", "other")]
        public async Task NamesTheScopesOfTheRulesInThe401(string method, string? name, string? audience)
        {
            var answer = await new McpGate(Hard()).RequestAsync(method, Params(name),
                audience is null ? null : new() { ["aud"] = audience });
            Assert.Equal(401, answer.Status);
            Assert.Contains("scope=\"todos:delete\"", answer.Header("www-authenticate"));
        }
    }

    public class ASessionBelongsToOneCaller
    {
        private static async Task<int> Ping(McpGate gate, JsonObject? claims = null, string id = "s1") =>
            (await gate.RequestAsync("ping", claims: claims, headers: Session(id))).Status;

        private static async Task<McpGate> Opened(JsonObject? claims = null)
        {
            var gate = new McpGate(Sessionful);
            Assert.Equal(200, (await gate.RequestAsync("initialize", claims: claims)).Status);
            return gate;
        }

        [Fact]
        public async Task RefusesAnotherClientOfTheSameUser()
        {
            static JsonObject As(string client) => new() { ["sub"] = "alice", ["client_id"] = client };
            var gate = await Opened(As("first"));
            Assert.Equal(200, await Ping(gate, As("first")));
            Assert.Equal(404, await Ping(gate, As("second")));
            Assert.Equal(200, await Ping(gate, As("first")));
        }

        [Fact]
        public async Task RefusesTheSameClientWithOtherScopes()
        {
            static JsonObject With(string scope) => new() { ["sub"] = "alice", ["client_id"] = "first", ["scope"] = scope };
            var gate = await Opened(With("todos:read"));
            Assert.Equal(200, await Ping(gate, With("todos:read")));
            Assert.Equal(404, await Ping(gate, With("todos:read todos:delete")));
        }

        [Fact]
        public async Task DropsTheOldestSessionOfAnOwnerPastItsLimitOnly()
        {
            var made = 0;
            var closed = new List<string>();
            var gate = new McpGate((request, _) =>
            {
                var id = request.Headers.TryGetValues("mcp-session-id", out var found) ? found.First() : null;
                if (request.Method == HttpMethod.Delete)
                {
                    closed.Add(id!);
                    return Empty();
                }
                return Empty(id ?? $"s{++made}");
            });
            static JsonObject As(string user) => new() { ["sub"] = user };
            for (var index = 0; index < 100; index++) Assert.Equal(200, (await gate.RequestAsync("initialize", claims: As("alice"))).Status);
            Assert.Equal(200, (await gate.RequestAsync("initialize", claims: As("bob"))).Status);
            Assert.Empty(closed);
            Assert.Equal(200, (await gate.RequestAsync("initialize", claims: As("alice"))).Status);
            Assert.Equal(["s1"], closed);
        }

        [Fact]
        public async Task GivesASessionWithoutATokenToOneClientOfTheUserOnly()
        {
            static JsonObject As(string client) => new() { ["sub"] = "alice", ["client_id"] = client };
            var gate = await Opened();
            Assert.Equal(200, await Ping(gate, As("first")));
            Assert.Equal(404, await Ping(gate, As("second")));
            Assert.Equal(200, await Ping(gate, As("first")));
        }

        private sealed class Down : IZitadelCache
        {
            private readonly ZitadelMemoryCache _inner = new();
            private static void Fail(string key)
            {
                if (key.Contains("session", StringComparison.Ordinal)) throw new InvalidOperationException("down");
            }
            public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default)
            {
                Fail(key);
                return _inner.GetAsync(key, cancellationToken);
            }
            public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default)
            {
                Fail(key);
                return _inner.PutAsync(key, value, life, cancellationToken);
            }
            public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
                _inner.AddIfAbsentAsync(key, life, cancellationToken);

            public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
                _inner.AddWithinLimitAsync(key, life, quota, cancellationToken);
        }

        [Fact]
        public async Task RefusesASessionWhenTheCacheFails()
        {
            var gate = new McpGate((_, _) => Empty("s1"), auth: o => o with { Cache = new Down() });
            Assert.Equal(503, (await gate.SendAsync(HttpMethod.Get, claims: User)).Status);
            Assert.Equal(503, (await gate.SendAsync(HttpMethod.Get, claims: User, headers: Session())).Status);
        }

        [Theory]
        [InlineData("GET")]
        [InlineData("DELETE")]
        public async Task GivesASessionToItsUserOnly(string method)
        {
            var gate = await Opened(Sub("alice"));
            async Task<int> Use(JsonObject? claims = null, string id = "s1") =>
                (await gate.SendAsync(new HttpMethod(method), claims: claims, headers: Session(id))).Status;
            Assert.Equal(200, await Use(Sub("alice")));
            Assert.Equal(404, await Use(Sub("bob")));
            Assert.Equal(404, await Use(Sub("alice"), "other"));
            Assert.Equal(404, await Use());
        }

        [Fact]
        public async Task HidesTheSessionOfAUserFromACallerWithoutAToken() =>
            Assert.Equal(404, await Ping(await Opened(Sub("alice"))));

        [Fact]
        public async Task KeepsASessionWithoutATokenForCallersWithoutOne() => Assert.Equal(200, await Ping(await Opened()));

        [Fact]
        public async Task GivesASessionWithoutATokenToTheFirstCallerWithOne()
        {
            var gate = await Opened();
            Assert.Equal(200, await Ping(gate, Sub("alice")));
            Assert.Equal(404, await Ping(gate, Sub("bob")));
            Assert.Equal(404, await Ping(gate));
            Assert.Equal(200, await Ping(gate, Sub("alice")));
        }

        [Fact]
        public async Task GivesItToOnlyOneOfTwoCallersAtTheSameTime()
        {
            var gate = await Opened();
            var statuses = await Task.WhenAll(Ping(gate, Sub("alice")), Ping(gate, Sub("bob")));
            Assert.Equal([200, 404], statuses.Order());
        }

        [Fact]
        public async Task KeepsTheClaimAgainstACallerWithoutATokenAtTheSameTime()
        {
            var gate = await Opened();
            await Task.WhenAll(Ping(gate, Sub("alice")), Ping(gate));
            Assert.Equal(404, await Ping(gate));
            Assert.Equal(200, await Ping(gate, Sub("alice")));
        }

        [Fact]
        public async Task DoesNotGiveItToACallerThatTheGateRefuses()
        {
            var gate = await Opened();
            Assert.Equal(403, await Ping(gate, Machine));
            Assert.Equal(200, await Ping(gate));
        }

        [Fact]
        public async Task NeverReadsTheRulesInASessionThatTheCallerDoesNotOwn()
        {
            var used = new List<string?>();
            var gate = new McpGate((request, _) =>
            {
                used.Add(request.Headers.TryGetValues("mcp-session-id", out var found) ? found.First() : null);
                return Task.FromResult(new HttpResponseMessage(System.Net.HttpStatusCode.BadRequest) { Content = new ByteArrayContent([]) });
            });
            await gate.RequestAsync("tools/call", new() { ["name"] = "plain" }, User, Session("of-another"));
            Assert.DoesNotContain("of-another", used);
        }

        [Fact]
        public async Task Answers404ForASessionThatAStatefulServerDoesNotKnow()
        {
            var answer = await new McpGate(SharedEntries()).RequestAsync("tools/call", new() { ["name"] = "plain" }, User, Session("expired"));
            Assert.Equal(404, answer.Status);
        }
    }

    public class ARoleRuleNeedsAnActiveTeam
    {
        [Fact]
        public async Task RefusesARoleRuleWhenTheCallerHasNoActiveTeam()
        {
            // A nextgen token without a team claim has roles that belong to no team.
            var gate = new McpGate(Hard(), o => o with { Verifier = new Verifier("""{"sub":"u","sid":"s","roles":["admin"]}""") });
            Assert.Equal(403, (await gate.CallAsync("admin", User)).Status);
        }

        [Theory]
        [InlineData("""{"urn:zitadel:iam:org:project:roles":{"admin":{"t":"x"}},"urn:zitadel:iam:user:resourceowner:id":"t"}""", 403)]
        [InlineData("""{"urn:zitadel:iam:org:project:roles":{"admin":{"t":"x"},"editor":{"u":"x"}},"urn:zitadel:iam:user:resourceowner:id":"t"}""", 403)]
        [InlineData("""{"urn:zitadel:iam:org:project:roles":{"admin":{"t":"x"},"editor":{"t":"x"}},"urn:zitadel:iam:user:resourceowner:id":"t"}""", 200)]
        public async Task NeedsEveryListedRoleInTheActiveTeam(string claims, int status)
        {
            var server = new FakeMcpServer();
            server.Tools.Add(("do", Rule(new() { Roles = ["admin", "editor"] })));
            Assert.Equal(status, (await new McpGate(server).CallAsync("do", Claims(claims))).Status);
        }
    }

    public class AStatefulSessionWorksWithTheSDKClient
    {
        [Fact]
        public async Task AnswersACallInTheSessionThatTheServerOpened()
        {
            var gate = new McpGate(SharedEntries());
            await gate.RequestAsync("initialize", claims: User);
            var answer = await gate.RequestAsync("tools/call", new() { ["name"] = "plain" }, User, Session());
            Assert.Equal(200, answer.Status);
            Assert.Contains("plain by user-1", answer.Text);
        }
    }

    public class AClientThatLogsInAfterConnectingKeepsItsSession
    {
        [Fact]
        public async Task LetsAClientLogInWithoutANewSession()
        {
            var server = Hard();
            server.Sessions = true;
            var gate = new McpGate(server);
            await gate.RequestAsync("initialize");
            Task<McpAnswer> Call(JsonObject? claims = null) =>
                gate.RequestAsync("tools/call", new() { ["name"] = "plain" }, claims, Session());
            Assert.Equal(401, (await Call()).Status);
            Assert.Contains("plain", (await Call(Sub("alice"))).Text);
            Assert.Equal(404, (await Call(Sub("bob"))).Status);
        }
    }

    public class ASessionKeepsTheRulesOfItsServer
    {
        [Fact]
        public async Task KeepsTheRulesWhenALaterRequestAsksForAnotherServer()
        {
            // A session keeps the server that it was opened on.
            var strict = new FakeMcpServer();
            strict.Tools.Add(("do", Rule(new() { Roles = ["admin"] })));
            var open = new FakeMcpServer();
            open.Tools.Add(("do", Rule(new() { Public = true })));
            var sessions = new Dictionary<string, FakeMcpServer>();
            var gate = new McpGate(async (request, cancellationToken) =>
            {
                var id = request.Headers.TryGetValues("mcp-session-id", out var found) ? found.First() : null;
                var chosen = id is null ? request.Headers.Contains("x-open") ? open : strict : sessions.GetValueOrDefault(id);
                if (chosen is null) return new HttpResponseMessage(System.Net.HttpStatusCode.NotFound) { Content = new ByteArrayContent([]) };
                var initialize = id is null && (await ReadAsync(request))["method"].Text() == "initialize";
                // This server lists its entries only inside a session.
                if (id is null && !initialize)
                    return new HttpResponseMessage(System.Net.HttpStatusCode.BadRequest) { Content = new ByteArrayContent([]) };
                var answer = await chosen.HandleAsync(request, cancellationToken);
                if (!initialize) return answer;
                sessions["s1"] = chosen;
                answer.Headers.TryAddWithoutValidation("mcp-session-id", "s1");
                return answer;
            });
            await gate.RequestAsync("initialize", claims: User);
            async Task<int> Call(string session) =>
                (await gate.RequestAsync("tools/call", new() { ["name"] = "do" }, User, [("mcp-session-id", session), ("x-open", "1")])).Status;
            Assert.Equal(403, await Call("s1"));
            Assert.Equal(404, await Call("unknown"));
        }
    }

    public class ASpanCarriesTheReasonOfARefusal
    {
        [Fact]
        public async Task PublishesTheCodeOfARefusedCall()
        {
            var codes = new List<object?>();
            using var parent = new Activity("test").Start();
            using var listener = new ActivityListener
            {
                ShouldListenTo = source => source.Name == ZitadelAttributes.SourceName,
                Sample = (ref ActivityCreationOptions<ActivityContext> _) => ActivitySamplingResult.AllData,
                ActivityStopped = activity =>
                {
                    if (activity.OperationName == ZitadelAttributes.SpanMcpCall && activity.TraceId == parent.TraceId)
                        codes.Add(activity.GetTagItem(ZitadelAttributes.ErrorCode));
                },
            };
            ActivitySource.AddActivityListener(listener);
            var gate = new McpGate(Todos());
            await gate.CallAsync("strong", User);
            await gate.RequestAsync("tools/call", new() { ["name"] = "strong" }, headers: [("authorization", "Bearer broken")]);
            await gate.CallAsync("strong");
            Assert.Equal(["assurance_required", "token_invalid", "login_required"], codes.Select(c => c?.ToString()));
        }
    }

    public class AnEntryOfANewKindIsFoundAfterTheFirstRead
    {
        [Fact]
        public async Task ReadsTheRulesAgainForAnEntryThatItDoesNotKnow()
        {
            var server = Tools("plain");
            var gate = new McpGate(server);
            Assert.Equal(200, (await gate.CallAsync("plain", User)).Status);
            server.Prompts.Add(("late", null));
            var answer = await gate.RequestAsync("prompts/get", new() { ["name"] = "late" }, User);
            Assert.Equal(200, answer.Status);
            Assert.Contains("\"messages\":[]", answer.Text);
        }

        [Fact]
        public async Task ReadsTheRulesForUnknownEntriesAtMostOnceASecond()
        {
            var server = Tools();
            var gate = new McpGate(server);
            Task<McpAnswer> Call() => gate.CallAsync("gone", User);
            await Call();
            var first = server.Asked.Count;
            await Call();
            await Call();
            Assert.Equal(first, server.Asked.Count);
            gate.Issuer.Clock.Advance(TimeSpan.FromSeconds(1));
            await Call();
            Assert.True(server.Asked.Count > first);
        }
    }

    public class SessionsWithoutATokenAreBounded
    {
        [Fact]
        public async Task ClosesTheLeastRecentlyUsedOneForOneMoreThan1000()
        {
            var made = 0;
            var closed = new List<string>();
            var gate = new McpGate((request, _) =>
            {
                var id = request.Headers.TryGetValues("mcp-session-id", out var found) ? found.First() : null;
                if (request.Method == HttpMethod.Delete)
                {
                    closed.Add(id!);
                    return Empty();
                }
                return Empty(id ?? $"s{++made}");
            });
            async Task Open(int count)
            {
                for (var index = 0; index < count; index++) Assert.Equal(200, (await gate.RequestAsync("initialize")).Status);
            }
            async Task<int> Use(string id) => (await gate.RequestAsync("ping", headers: Session(id))).Status;
            await Open(1000);
            gate.Issuer.Clock.Advance(TimeSpan.FromSeconds(1));
            Assert.Equal(200, await Use("s1"));
            await Open(1);
            Assert.Equal(["s2"], closed);
            int[] after = [await Use("s2"), await Use("s1"), await Use("s1001")];
            Assert.Equal([404, 200, 200], after);
        }
    }

    public class AClaimedSessionClosesItsAnonymousStream
    {
        private static readonly (string, string)[] InSession = [("mcp-session-id", "s1")];

        private static async Task<(McpGate, Task<int>)> ListeningAsync()
        {
            var gate = new McpGate((request, _) =>
            {
                if (request.Method != HttpMethod.Get) return Empty(request.Headers.Contains("mcp-session-id") ? null : "s1");
                // A stream that stays open.
                var content = new StreamContent(new Pipe().Reader.AsStream());
                content.Headers.TryAddWithoutValidation("content-type", "text/event-stream");
                return Task.FromResult(new HttpResponseMessage { Content = content });
            });
            await gate.RequestAsync("initialize");
            var stream = await gate.Endpoint.HandleAsync(await gate.BuildAsync(HttpMethod.Get, null, null, InSession),
                TestContext.Current.CancellationToken);
            var body = await stream.Content.ReadAsStreamAsync(TestContext.Current.CancellationToken);
            return (gate, body.ReadAsync(new byte[64], TestContext.Current.CancellationToken).AsTask());
        }

        [Fact]
        public async Task EndsTheStreamWhenACallerWithATokenTakesTheSession()
        {
            var (gate, read) = await ListeningAsync();
            await gate.RequestAsync("ping", claims: User, headers: InSession);
            Assert.Equal(0, await read.WaitAsync(TimeSpan.FromSeconds(10), TestContext.Current.CancellationToken));
        }

        [Fact]
        public async Task EndsTheStreamWhenTheSessionIsDeleted()
        {
            var (gate, read) = await ListeningAsync();
            await gate.Endpoint.HandleAsync(await gate.BuildAsync(HttpMethod.Delete, null, null, InSession),
                TestContext.Current.CancellationToken);
            Assert.Equal(0, await read.WaitAsync(TimeSpan.FromSeconds(10), TestContext.Current.CancellationToken));
        }

        [Fact]
        public async Task EndsTheStreamWhenTheIdleSessionIsDropped()
        {
            var (gate, read) = await ListeningAsync();
            gate.Issuer.Clock.Advance(TimeSpan.FromMinutes(31));
            await gate.RequestAsync("initialize");
            Assert.Equal(0, await read.WaitAsync(TimeSpan.FromSeconds(10), TestContext.Current.CancellationToken));
        }

        [Fact]
        public async Task LeavesThePlaceOfTheStreamFreeForTheOwner()
        {
            var (gate, _) = await ListeningAsync();
            await gate.RequestAsync("ping", claims: User, headers: InSession);
            var owned = await gate.Endpoint.HandleAsync(await gate.BuildAsync(HttpMethod.Get, null, User, InSession),
                TestContext.Current.CancellationToken);
            Assert.Equal(200, (int)owned.StatusCode);
        }

        [Fact]
        public async Task KeepsTheStreamOpenForARequestWithoutAToken()
        {
            var (gate, read) = await ListeningAsync();
            await gate.RequestAsync("ping", headers: InSession);
            Assert.False(read.IsCompleted);
        }
    }

    // A gate with one entry that needs DPoP, a plain one and a public one.
    private sealed class Billing
    {
        public McpGate Gate { get; }
        public ZitadelDPoPSender Sender { get; }
        public ZitadelSealer Sealer { get; } = new([ZitadelSecret.From(ZitadelFakeUser.TestSecret)]);

        public Billing(bool checker = true, bool allowBearer = true, bool nonce = false,
            Func<ZitadelMcpEndpointOptions, ZitadelMcpEndpointOptions>? change = null, int maxProofsPerUser = 5000)
        {
            var server = new FakeMcpServer();
            server.Tools.AddRange(
            [
                ("pay", Rule(new() { Proof = ZitadelProof.DPoP, Scopes = ["pay"] })), ("proof", Rule(new() { Proof = ZitadelProof.DPoP })),
                ("plain", null), ("open", Rule(new() { Public = true })),
            ]);
            ZitadelFixedClock? clock = null;
            Gate = new McpGate(server.HandleAsync, o =>
            {
                var options = o with
                {
                    Proofs = checker
                        ? [new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)),
                            nonce: nonce ? Sealer : null, allowBearer: allowBearer, clock: clock, maxProofsPerUser: maxProofsPerUser)]
                        : [],
                };
                return change?.Invoke(options) ?? options;
            }, auth: o =>
            {
                clock = (ZitadelFixedClock)o.Clock!;
                return o;
            });
            Sender = new ZitadelDPoPSender(ZitadelFakes.Signer(), Gate.Issuer.Clock);
        }

        private JsonObject Bound() => new() { ["cnf"] = new JsonObject { ["jkt"] = Sender.Thumbprint } };

        public async Task<McpAnswer> CallAsync(string scheme, string token, string tool, string url = Url, string? nonce = null)
        {
            var access = token switch
            {
                "bound" => await Gate.Issuer.TokenAsync(Bound()),
                "bearer" => await Gate.Issuer.TokenAsync(Sub("bob")),
                _ => null,
            };
            var request = await Gate.BuildAsync(HttpMethod.Post, Message("tools/call", new() { ["name"] = tool }), null, url: url);
            if (scheme == "Bearer") request.Headers.TryAddWithoutValidation("authorization", $"Bearer {access}");
            if (scheme == "DPoP")
            {
                using var signed = new HttpRequestMessage(HttpMethod.Post, Url);
                await Sender.ProveAsync(signed, ZitadelAccessToken.From(access!), nonce);
                request.Headers.TryAddWithoutValidation("authorization", $"DPoP {access}");
                request.Headers.TryAddWithoutValidation("dpop", signed.Headers.GetValues("dpop").Single());
            }
            var answer = await Gate.AnswerAsync(request);
            return answer with { Text = $"{answer.Header("www-authenticate")}\n{answer.Text}" };
        }
    }

    public class AToolThatNeedsDPoP
    {
        [Theory]
        [InlineData("DPoP", "bound", "proof", 200, "by user-1", "")]
        [InlineData("DPoP", "bound", "plain", 200, "by user-1", "")]
        [InlineData("Bearer", "bearer", "plain", 200, "by bob", "")]
        [InlineData("", "", "open", 200, "by nobody", "")]
        [InlineData("Bearer", "bearer", "proof", 401, "DPoP error=\"invalid_token\"", "Bearer ")]
        [InlineData("", "", "proof", 401, "DPoP scope=\"pay\", resource_metadata=", "Bearer ")]
        [InlineData("Bearer", "bound", "open", 401, "Bearer error=\"invalid_token\"", " by ")]
        [InlineData("DPoP", "bound", "pay", 403, "DPoP error=\"insufficient_scope\", scope=\"pay\"", "Bearer ")]
        [InlineData("", "", "plain", 401, "Bearer scope=\"pay\", resource_metadata=", "")]
        public async Task Answers(string scheme, string token, string tool, int status, string says, string not)
        {
            var answer = await new Billing().CallAsync(scheme, token, tool);
            Assert.Equal(status, answer.Status);
            Assert.Contains(says, answer.Text);
            if (not.Length > 0) Assert.DoesNotContain(not, answer.Text);
        }

        [Fact]
        public async Task Answers429ToAUserWithTooManyUnexpiredProofs()
        {
            var app = new Billing(maxProofsPerUser: 1);
            await app.CallAsync("DPoP", "bound", "plain");
            var answer = await app.CallAsync("DPoP", "bound", "plain");
            Assert.Equal(429, answer.Status);
            Assert.Equal("5", answer.Header("retry-after"));
            Assert.Equal("", answer.Header("www-authenticate"));
        }

        [Fact]
        public async Task ChecksTheProofAgainstTheAddressOfTheServerWhereverItIsMounted() => Assert.Equal(200,
            (await new Billing().CallAsync("DPoP", "bound", "proof", "https://mcp.example.com/other")).Status);

        [Fact]
        public async Task LetsABrowserReadTheNonce()
        {
            var app = new Billing(nonce: true);
            var answer = await app.CallAsync("DPoP", "bound", "proof");
            Assert.Equal(401, answer.Status);
            Assert.Contains("DPoP error=\"use_dpop_nonce\"", answer.Text);
            Assert.NotNull(answer.Header("dpop-nonce"));
            var deleted = await app.Gate.SendAsync(HttpMethod.Delete, headers: [("origin", "https://mcp.example.com")]);
            Assert.Contains("DPoP-Nonce", deleted.Header("access-control-expose-headers"));
        }

        [Fact]
        public async Task SendsANewNonceWithAServedCallAndWithARefusal()
        {
            var app = new Billing(nonce: true);
            var sealed_ = (await app.CallAsync("DPoP", "bound", "proof")).Header("dpop-nonce");
            app.Gate.Issuer.Clock.Advance(TimeSpan.FromSeconds(200));
            var served = await app.CallAsync("DPoP", "bound", "proof", nonce: sealed_);
            Assert.Equal(200, served.Status);
            Assert.NotNull(served.Header("dpop-nonce"));
            var refused = await app.CallAsync("DPoP", "bound", "pay", nonce: sealed_);
            Assert.Equal(403, refused.Status);
            Assert.NotNull(refused.Header("dpop-nonce"));
        }

        [Fact]
        public async Task TakesAnEmptyAuthorizationHeaderAsNone()
        {
            var answer = await new Billing().Gate.PostAsync(Message("tools/call", new() { ["name"] = "open" }), headers: [("authorization", "")]);
            Assert.Equal(200, answer.Status);
        }

        [Fact]
        public async Task LeavesASignedBodyToACheckerOfSignatures()
        {
            var signer = ZitadelFakes.Signer();
            ZitadelFixedClock? clock = null;
            var gate = new McpGate(Todos().HandleAsync,
                o => o with { Proofs = [new ZitadelHttpSignatureChecker([signer.PublicKey()], clock: clock)] },
                o =>
                {
                    clock = (ZitadelFixedClock)o.Clock!;
                    return o;
                });
            var request = await gate.BuildAsync(HttpMethod.Post, Message("tools/list"), User);
            var token = ZitadelAccessToken.From(request.Headers.Authorization!.Parameter!);
            await new ZitadelHttpSignatureSender(signer, clock: clock).ProveAsync(request, token, null);
            Assert.Equal(200, (await gate.AnswerAsync(request)).Status);
        }
    }

    public class AGateWithoutBearerTokens
    {
        [Fact]
        public void RefusesToBuildWithAnonymousListing() =>
            Support.Field("anonymousListing", () => new Billing(allowBearer: false));

        private static Billing Bound() => new(allowBearer: false, change: o => o with { AnonymousListing = false });

        [Theory]
        [InlineData("DPoP", "bound", "plain", 200, "by user-1")]
        [InlineData("DPoP", "bound", "open", 500, "")]
        [InlineData("Bearer", "bearer", "plain", 401, "DPoP error=\"invalid_token\"")]
        [InlineData("", "", "open", 401, "DPoP scope=\"pay\", resource_metadata=")]
        public async Task Answers(string scheme, string token, string tool, int status, string says)
        {
            var answer = await Bound().CallAsync(scheme, token, tool);
            Assert.Equal(status, answer.Status);
            Assert.Contains(says, answer.Text);
            Assert.DoesNotContain("Bearer ", answer.Text);
        }

        [Fact]
        public async Task SaysInItsDocumentThatTokensMustBeBound()
        {
            var answer = await Bound().Gate.SendAsync(HttpMethod.Get, url: Metadata.AbsoluteUri);
            Assert.True(JsonNode.Parse(answer.Text)!["dpop_bound_access_tokens_required"]!.GetValue<bool>());
        }
    }

    public class ADPoPRuleNeedsAChecker
    {
        [Fact]
        public async Task Answers500ForARuleThatNoCheckerCanServe() =>
            Assert.Equal(500, (await new Billing(checker: false).CallAsync("Bearer", "bearer", "proof")).Status);
    }

}
