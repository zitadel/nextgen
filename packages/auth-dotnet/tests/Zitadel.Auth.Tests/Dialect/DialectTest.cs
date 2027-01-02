using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class DialectTest
{
    private static JsonObject RolesData => JsonNode.Parse("""
    {
      "cases": [
        {
          "name": "v4 user",
          "dialect": "v4",
          "claims": {
            "sub": "1",
            "client_id": "2@shop",
            "amr": [
              "pwd"
            ],
            "urn:zitadel:iam:user:resourceowner:id": "acme",
            "urn:zitadel:iam:org:project:roles": {
              "admin": {
                "acme": "acme.example.com"
              },
              "reader": {
                "other": "other.example.com"
              }
            }
          },
          "kind": "user",
          "team": "acme",
          "roles": {
            "admin": [
              "acme"
            ],
            "reader": [
              "other"
            ]
          }
        },
        {
          "name": "v4 token without login claims",
          "dialect": "v4",
          "claims": {
            "sub": "1",
            "client_id": "2@shop"
          },
          "kind": "service",
          "team": "",
          "roles": {}
        },
        {
          "name": "v4 introspected machine",
          "dialect": "v4",
          "claims": {
            "sub": "3",
            "client_id": "job",
            "username": "job",
            "amr": [
              "pwd"
            ],
            "auth_time": 1700000000
          },
          "kind": "service",
          "team": "",
          "roles": {}
        },
        {
          "name": "client credentials",
          "dialect": "v4",
          "claims": {
            "sub": "job",
            "client_id": "job",
            "amr": [
              "pwd"
            ]
          },
          "kind": "service",
          "team": "",
          "roles": {}
        },
        {
          "name": "v4 signed token of a person",
          "dialect": "v4",
          "claims": {
            "sub": "1",
            "client_id": "2",
            "aud": [
              "9",
              "2",
              "7"
            ]
          },
          "kind": "user",
          "team": "",
          "roles": {}
        },
        {
          "name": "v4 signed token of a machine",
          "dialect": "v4",
          "claims": {
            "sub": "3",
            "client_id": "job",
            "aud": [
              "7"
            ]
          },
          "kind": "service",
          "team": "",
          "roles": {}
        },
        {
          "name": "v4 personal access token",
          "dialect": "v4",
          "claims": {
            "sub": "405716508086960131",
            "aud": [
              "405716530299404291",
              "405716530249072643"
            ]
          },
          "kind": "service",
          "team": "",
          "roles": {}
        },
        {
          "name": "v4 jwt-bearer machine",
          "dialect": "v4",
          "claims": {
            "sub": "405716508086960131",
            "client_id": "api-user",
            "username": "api-user",
            "aud": [
              "405716530249072643"
            ],
            "auth_time": 1798321896
          },
          "kind": "service",
          "team": "",
          "roles": {}
        },
        {
          "name": "v5 user with roles",
          "dialect": "v5",
          "claims": {
            "sub": "u1",
            "client_id": "app",
            "sid": "z1",
            "team_id": "acme",
            "roles": [
              "admin",
              "reader"
            ]
          },
          "kind": "user",
          "team": "acme",
          "roles": {
            "admin": [
              "acme"
            ],
            "reader": [
              "acme"
            ]
          }
        },
        {
          "name": "v5 service",
          "dialect": "v5",
          "claims": {
            "sub": "svc",
            "client_id": "svc",
            "team_id": "acme",
            "roles": [
              "writer"
            ]
          },
          "kind": "service",
          "team": "acme",
          "roles": {
            "writer": [
              "acme"
            ]
          }
        },
        {
          "name": "v5 person with its client in the audience",
          "dialect": "v5",
          "claims": {
            "sub": "svc-id",
            "client_id": "job",
            "aud": [
              "job"
            ]
          },
          "kind": "user",
          "team": "",
          "roles": {}
        }
      ]
    }
    """)!.AsObject();

    public static TheoryData<int, string> Roles => Support.Rows(RolesData["cases"]!.AsArray());

    [Theory]
    [MemberData(nameof(Roles))]
    public void RoleVectors(int index, string name)
    {
        var one = RolesData["cases"]!.AsArray()[index]!;
        IZitadelDialect dialect = one["dialect"].Text() == "v5" ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
        var principal = dialect.Principal(new ZitadelClaims(one["claims"].Element()));
        Assert.True(string.Equals(one["kind"].Text(), principal.Kind.ToString(), StringComparison.OrdinalIgnoreCase), name);
        Assert.Equal(one["team"]?.GetValue<string>() ?? "", principal.Team?.Value ?? "");
        var want = one["roles"] as JsonObject ?? [];
        foreach (var (role, teams) in want)
            foreach (var team in teams.Texts())
                Assert.True(principal.HasRole(ZitadelRole.From(role), ZitadelTeamId.From(team)), $"{name}: {role} in {team}");
    }

    [Theory]
    [MemberData(nameof(Roles))]
    public void NameHasNoOtherRole(int index, string name)
    {
        var one = RolesData["cases"]!.AsArray()[index]!;
        IZitadelDialect dialect = one["dialect"].Text() == "v5" ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
        var principal = dialect.Principal(new ZitadelClaims(one["claims"].Element()));
        var want = one["roles"] as JsonObject ?? [];
        var teamsSeen = want.SelectMany(r => r.Value.Texts()).Append(one["team"]?.GetValue<string>()).Where(t => !string.IsNullOrEmpty(t)).Distinct();
        foreach (var team in teamsSeen)
        {
            var expected = want.Where(r => r.Value.Texts().Contains(team!)).Select(r => r.Key).Order(StringComparer.Ordinal);
            var actual = principal.Roles(ZitadelTeamId.From(team!)).Select(r => r.Value).Order(StringComparer.Ordinal);
            Assert.True(expected.SequenceEqual(actual), name);
        }
    }

    private static readonly ZitadelV4Dialect V4 = new();

    private static ZitadelPrincipal Read(IZitadelDialect dialect, string json, ZitadelAccessToken? token = null) =>
        dialect.Principal(new ZitadelClaims(JsonNode.Parse(json).Element()), token);

    private static string[] Text(IReadOnlyList<ZitadelScope> scopes) => [.. scopes.Select(s => s.Value)];

    [Fact]
    public void ReadsRolesWithTheirOrganizations()
    {
        var principal = Read(V4, """{"sub":"u","auth_time":10,"scope":"a b","act":{"sub":"boss"},"urn:zitadel:iam:user:resourceowner:id":"t1","urn:zitadel:iam:org:project:roles":{"admin":{"t2":"x"}}}""");
        var admin = ZitadelRole.From("admin");
        var (t1, t2) = (ZitadelTeamId.From("t1"), ZitadelTeamId.From("t2"));
        Assert.Equal((ZitadelPrincipalKind.User, "t1", "boss"), (principal.Kind, principal.Team!.Value.Value, principal.Actor!.Value.Value));
        Assert.True(principal.HasRole(admin, t2));
        Assert.False(principal.HasRole(admin, t1));
        Assert.True(principal.HasScope(ZitadelScope.From("b")));
        Assert.False(principal.Holds(admin));
        Assert.True(principal.WithTeam(t2).Holds(admin));
    }

    [Fact]
    public void ReadsNoRoleOfAnotherProjectAndKeepsTheTokenOutOfTheJson()
    {
        var other = Read(V4, """{"sub":"u","urn:zitadel:iam:org:project:999:roles":{"owner":{"t1":"x"}}}""", ZitadelAccessToken.From("secret-token"));
        Assert.False(other.HasRole(ZitadelRole.From("owner")));
        Assert.DoesNotContain("secret-token", System.Text.Json.JsonSerializer.Serialize(other.Token), StringComparison.Ordinal);
    }

    [Fact]
    public void KnowsAServiceTokenAndRefusesATokenWithoutASubject()
    {
        Assert.Equal(ZitadelPrincipalKind.Service, Read(V4, """{"sub":"s","client_id":"s"}""").Kind);
        Support.Code("token_invalid", () => Read(V4, "{}"));
    }

    [Theory]
    [InlineData("""{"sub":"job","client_id":"job","auth_time":1}""")]
    [InlineData("""{"sub":"123","client_id":"job"}""")]
    public void TakesTheClaimsForAService(string claims) => Assert.Equal(ZitadelPrincipalKind.Service, Read(V4, claims).Kind);

    [Fact]
    public void BuildsTheScopesOfATeamAProviderAndAProject()
    {
        var scopes = Text(V4.Scopes(ZitadelTeamId.From("t"), ZitadelIdpId.From("i"), [ZitadelProjectId.From("p")]));
        Assert.Contains("urn:zitadel:iam:org:id:t", scopes);
        Assert.Contains("urn:zitadel:iam:org:idp:id:i", scopes);
        Assert.Contains("urn:zitadel:iam:org:project:id:p:aud", scopes);
    }

    [Fact]
    public void AddsNoScopeOnV5WithoutATeam() => Assert.Empty(new ZitadelV5Dialect().Scopes(null, null, []));

    [Fact]
    public void UsesTeamClaimsAndScopes()
    {
        var v5 = new ZitadelV5Dialect();
        Assert.Equal(["team:t"], Text(v5.Scopes(ZitadelTeamId.From("t"), null, [])));
        Assert.True(Read(v5, """{"sub":"u","sid":"s","team_id":"t","roles":["r"]}""").HasRole(ZitadelRole.From("r"), ZitadelTeamId.From("t")));
    }

    [Fact]
    public void NeedsAnIssuerAndAnAudience()
    {
        var issuer = ZitadelIssuer.From("https://i.example");
        Support.Field("expectation", () => { new ZitadelExpectation(issuer, []).Check(); return null; });
        new ZitadelExpectation(issuer, [ZitadelAudience.From("a")]).Check();
    }

    [Theory]
    [InlineData("""{"iss":"i","aud":"a"}""", true)]
    [InlineData("""{"iss":"i","aud":["x","a"]}""", true)]
    [InlineData("""{"iss":"i","aud":"a/"}""", false)]
    [InlineData("""{"iss":"i/","aud":"a"}""", false)]
    [InlineData("""{"iss":"i"}""", false)]
    public async Task MatchesTheClaimsAndTheAnswer(string claims, bool accepted)
    {
        var signer = ZitadelFakes.Signer();
        var made = JsonNode.Parse(claims)!.AsObject();
        made["exp"] = DateTimeOffset.UtcNow.ToUnixTimeSeconds() + 60;
        var token = await new ZitadelJwt().SignAsync(made, signer, cancellationToken: TestContext.Current.CancellationToken);
        var error = await Record.ExceptionAsync(() => new ZitadelJwt().VerifyAsync(token, _ => new([signer.PublicKey()]), new ZitadelJwtExpectation("i", ["a"])));
        Assert.True(accepted == (error is null), claims);
    }

    [Theory]
    [InlineData("""{"sub":"1","client_id":"2","aud":["9","2","7"]}""", ZitadelPrincipalKind.User)]
    [InlineData("""{"sub":"3","client_id":"job","aud":["7"]}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"1","client_id":"2"}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"job","client_id":"job","aud":["job"]}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"1","aud":["7"]}""", ZitadelPrincipalKind.Service)]
    public void ReadsASignedTokenOfTheRightKind(string claims, ZitadelPrincipalKind kind) =>
        Assert.Equal(kind, Read(V4, claims).Kind);

    [Theory]
    [InlineData("""{"sub":"3","client_id":"job","username":"job","amr":["pwd"],"auth_time":1700000000}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"1","client_id":"2@shop","username":"ada","amr":["pwd"],"auth_time":1700000000}""", ZitadelPrincipalKind.User)]
    [InlineData("""{"sub":"1","client_id":"ada","username":"ada","sid":"s"}""", ZitadelPrincipalKind.User)]
    [InlineData("""{"sub":"job","client_id":"job","sid":"s"}""", ZitadelPrincipalKind.Service)]
    public void ReadsAnIntrospectedToken(string claims, ZitadelPrincipalKind kind) => Assert.Equal(kind, Read(V4, claims).Kind);

    [Theory]
    [InlineData("""{"sub":"1","client_id":"app","aud":["https://api.example.com"],"delegation_id":"d"}""", ZitadelPrincipalKind.User)]
    [InlineData("""{"sub":"1","client_id":"app","aud":["app"]}""", ZitadelPrincipalKind.User)]
    [InlineData("""{"sub":"app","client_id":"app","aud":["app"]}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"app","client_id":"app","aud":["https://api.example.com"],"delegation_id":"d"}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"1","client_id":"app","aud":["https://api.example.com"]}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"1","client_id":"app","aud":["https://api.example.com"],"delegation_id":""}""", ZitadelPrincipalKind.Service)]
    [InlineData("""{"sub":"1","aud":[""]}""", ZitadelPrincipalKind.Service)]
    public void V5TellsAPersonWithoutASession(string claims, ZitadelPrincipalKind kind) =>
        Assert.Equal(kind, Read(new ZitadelV5Dialect(), claims).Kind);

    [Fact]
    public void V4IgnoresADelegation() =>
        Assert.Equal(ZitadelPrincipalKind.Service, Read(V4, """{"sub":"1","client_id":"app","delegation_id":"d"}""").Kind);
}
