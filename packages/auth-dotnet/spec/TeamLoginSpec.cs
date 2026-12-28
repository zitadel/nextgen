namespace Zitadel.Auth.Spec;

public class TeamLoginSpec
{
    private static async Task<string> Scope(ZitadelTeamId? team)
    {
        await using var app = await App.StartAsync();
        var redirect = await app.Auth.Login.StartAsync(new() { Team = team });
        return System.Web.HttpUtility.ParseQueryString(redirect.Location.Query)["scope"]!;
    }

    [Fact]
    public async Task ALoginForATeamAsksForTheTeam() =>
        Assert.Contains("urn:zitadel:iam:org:id:acme", await Scope(ZitadelTeamId.From("acme")));

    [Fact]
    public async Task ALoginWithoutATeamAsksForNone() => Assert.DoesNotContain("urn:zitadel:iam:org:id:", await Scope(null));
}
