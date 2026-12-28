using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class DialectTest
{
    public static TheoryData<int, string> Roles => Vectors.Rows("roles", "cases");

    [Theory, MemberData(nameof(Roles))]
    public void RoleVectors(int index, string name)
    {
        var one = Vectors.List("roles", "cases")[index]!;
        IZitadelDialect dialect = one["dialect"].Text() == "v5" ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
        var principal = dialect.Principal(new ZitadelClaims(one["claims"].Element()));
        Assert.True(string.Equals(one["kind"].Text(), principal.Kind.ToString(), StringComparison.OrdinalIgnoreCase), name);
        Assert.Equal(one["team"]?.GetValue<string>() ?? "", principal.Team?.Value ?? "");
        var want = one["roles"] as JsonObject ?? [];
        foreach (var (role, teams) in want)
            foreach (var team in teams.Texts())
                Assert.True(principal.HasRole(ZitadelRole.From(role), ZitadelTeamId.From(team)), $"{name}: {role} in {team}");
        var teamsSeen = want.SelectMany(r => r.Value.Texts()).Append(one["team"]?.GetValue<string>()).Where(t => !string.IsNullOrEmpty(t)).Distinct();
        foreach (var team in teamsSeen)
            Assert.Equal(want.Where(r => r.Value.Texts().Contains(team!)).Select(r => r.Key).Order(StringComparer.Ordinal),
                principal.Roles(ZitadelTeamId.From(team!)).Select(r => r.Value).Order(StringComparer.Ordinal));
        Ran.Case("roles", "cases", index);
    }
}
