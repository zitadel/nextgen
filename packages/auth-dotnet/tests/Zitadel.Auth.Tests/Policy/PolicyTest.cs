using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class PolicyTest
{
    private static JsonObject PolicyData => JsonNode.Parse("""
    {
      "description": "What the policy helpers put in _meta. Each helper case must equal create with the same fields.",
      "cases": [
        {
          "name": "roles",
          "helper": {
            "roles": [
              "admin"
            ]
          },
          "meta": {
            "com.zitadel/access": {
              "roles": [
                "admin"
              ]
            }
          }
        },
        {
          "name": "scopes",
          "helper": {
            "scopes": [
              "todos:read",
              "todos:write"
            ]
          },
          "meta": {
            "com.zitadel/access": {
              "scopes": [
                "todos:read",
                "todos:write"
              ]
            }
          }
        },
        {
          "name": "coaz with arg",
          "helper": {
            "coaz": [
              "can_delete",
              "list",
              {
                "arg": "listId"
              }
            ]
          },
          "meta": {
            "net.openid.authzen/coaz-mcp": {
              "evaluation": {
                "subject": {
                  "type": "identity",
                  "id": "$token.sub"
                },
                "action": {
                  "name": "can_delete"
                },
                "resource": {
                  "type": "list",
                  "id": "$params.arguments.listId"
                }
              }
            }
          }
        },
        {
          "name": "coaz with a literal ID",
          "helper": {
            "coaz": [
              "can_read",
              "list",
              "groceries"
            ]
          },
          "meta": {
            "net.openid.authzen/coaz-mcp": {
              "evaluation": {
                "subject": {
                  "type": "identity",
                  "id": "$token.sub"
                },
                "action": {
                  "name": "can_read"
                },
                "resource": {
                  "type": "list",
                  "id": "groceries"
                }
              }
            }
          }
        },
        {
          "name": "create with roles and coaz",
          "create": {
            "roles": [
              "admin"
            ],
            "coaz": [
              {
                "action": "can_delete",
                "resource": {
                  "type": "list",
                  "id": {
                    "arg": "listId"
                  }
                }
              }
            ]
          },
          "meta": {
            "com.zitadel/access": {
              "roles": [
                "admin"
              ]
            },
            "net.openid.authzen/coaz-mcp": {
              "evaluation": {
                "subject": {
                  "type": "identity",
                  "id": "$token.sub"
                },
                "action": {
                  "name": "can_delete"
                },
                "resource": {
                  "type": "list",
                  "id": "$params.arguments.listId"
                }
              }
            }
          }
        },
        {
          "name": "create with context",
          "create": {
            "coaz": [
              {
                "action": "can_delete",
                "resource": {
                  "type": "list",
                  "id": {
                    "arg": "listId"
                  }
                },
                "context": {
                  "reason": "cleanup"
                }
              }
            ]
          },
          "meta": {
            "net.openid.authzen/coaz-mcp": {
              "evaluation": {
                "subject": {
                  "type": "identity",
                  "id": "$token.sub"
                },
                "action": {
                  "name": "can_delete"
                },
                "resource": {
                  "type": "list",
                  "id": "$params.arguments.listId"
                },
                "context": {
                  "reason": "cleanup"
                }
              }
            }
          }
        },
        {
          "name": "create public",
          "create": {
            "public": true
          },
          "meta": {
            "com.zitadel/access": {
              "public": true
            }
          }
        },
        {
          "name": "create with callers and visibility",
          "create": {
            "scopes": [
              "a"
            ],
            "callers": [
              "user"
            ],
            "visibleToEveryone": true
          },
          "meta": {
            "com.zitadel/access": {
              "scopes": [
                "a"
              ],
              "callers": [
                "user"
              ],
              "visibleToEveryone": true
            }
          }
        },
        {
          "name": "create with two questions",
          "create": {
            "coaz": [
              {
                "action": "can_read",
                "resource": {
                  "type": "list",
                  "id": {
                    "arg": "listId"
                  }
                }
              },
              {
                "action": "can_delete",
                "resource": {
                  "type": "list",
                  "id": {
                    "arg": "listId"
                  }
                }
              }
            ]
          },
          "meta": {
            "net.openid.authzen/coaz-mcp": {
              "subject": {
                "type": "identity",
                "id": "$token.sub"
              },
              "evaluations": [
                {
                  "action": {
                    "name": "can_read"
                  },
                  "resource": {
                    "type": "list",
                    "id": "$params.arguments.listId"
                  }
                },
                {
                  "action": {
                    "name": "can_delete"
                  },
                  "resource": {
                    "type": "list",
                    "id": "$params.arguments.listId"
                  }
                }
              ]
            }
          }
        },
        {
          "name": "create with nothing",
          "create": {},
          "meta": {}
        }
      ]
    }
    """)!.AsObject();

    public static TheoryData<int, string> Cases => Support.Rows(PolicyData["cases"]!.AsArray());

    private static string Id(JsonNode node) => node is JsonObject o ? ZitadelPolicy.Arg(o["arg"].Text()) : node.Text();

    [Theory, MemberData(nameof(Cases))]
    public void PolicyVectors(int index, string name)
    {
        var one = PolicyData["cases"]!.AsArray()[index]!;
        JsonObject made;
        if (one["helper"] is JsonObject helper)
        {
            var (kind, values) = helper.Single();
            var list = values!.AsArray();
            made = kind switch
            {
                "roles" => ZitadelPolicy.RequireRoles(values.Texts()),
                "scopes" => ZitadelPolicy.RequireScopes(values.Texts()),
                "coaz" => ZitadelPolicy.Authorize(list[0].Text(), list[1].Text(), Id(list[2]!)),
                _ => throw new InvalidOperationException(kind),
            };
        }
        else
        {
            var create = one["create"]!.AsObject();
            var coaz = create["coaz"]?.AsArray().Select(q => new ZitadelCoazEvaluation(q!["action"].Text(),
                new(q["resource"]!["type"].Text(), Id(q["resource"]!["id"]!)), q["context"]?.DeepClone().AsObject())).ToList();
            var rule = create.DeepClone().AsObject();
            rule.Remove("coaz");
            made = ZitadelPolicy.Create(ZitadelPolicy.Parse(rule) with { Coaz = coaz });
        }
        Assert.True(JsonNode.DeepEquals(one["meta"], made), $"{name}: {made.ToJsonString()}");
    }

    [Fact]
    public void WritesTheWireForm() => Assert.True(JsonNode.DeepEquals(
        JsonNode.Parse("""{"com.zitadel/access":{"roles":["admin"],"team":{"argument":"team_id"}}}"""),
        ZitadelPolicy.Create(new() { Roles = ["admin"], Team = new(Argument: "team_id") })));

    public static TheoryData<string> MalformedRules => new()
    {
        """{"public":true,"scopes":["a"]}""",
        """{"visibleToEveryone":"yes"}""",
        """{"public":true,"visibleToEveryone":true}""",
        """{"public":"false"}""",
        """{"other":1}""",
        """{"scopes":[""]}""",
        """{"callers":[]}""",
        """{"callers":["robot"]}""",
        """{"login":{"maxAgeSeconds":0}}""",
        """{"team":{"name":"x"}}""",
        "\"text\"",
    };

    [Theory]
    [MemberData(nameof(MalformedRules))]
        public void RefusesTheMalformedRule(string rule) => Support.Field("access", () => ZitadelPolicy.Parse(JsonNode.Parse(rule)));

    [Fact]
    public void WritesAndReadsIt()
    {
        var written = ZitadelPolicy.Create(new() { Proof = ZitadelProof.DPoP });
        Assert.True(JsonNode.DeepEquals(JsonNode.Parse("""{"com.zitadel/access":{"proof":"dpop"}}"""), written));
        Assert.Equal(ZitadelProof.DPoP, ZitadelPolicy.Parse(written["com.zitadel/access"]).Proof);
    }

    [Theory]
    [InlineData("""{"proof":"mtls"}""")]
    [InlineData("""{"proof":""}""")]
    [InlineData("""{"proof":"DPoP"}""")]
    [InlineData("""{"proof":true}""")]
    [InlineData("""{"proof":null}""")]
    public void RefusesTheProof(string bad) => Support.Field("access", () => ZitadelPolicy.Parse(JsonNode.Parse(bad)));

    [Fact]
    public void RefusesAPublicRuleWithAProof() =>
        Support.Field("access", () => ZitadelPolicy.Parse(JsonNode.Parse("""{"public":true,"proof":"dpop"}""")));
}
