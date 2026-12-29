namespace Zitadel.Auth.Spec;

public class TeamLoginSpec
{
    private static async Task<string> Scope(ZitadelTeamId? team)
    {
        await using var app = await App.StartAsync();
        var redirect = await app.Auth.Login.StartAsync(new() { Team = team });
        return System.Web.HttpUtility.ParseQueryString(redirect.Location.Query)["scope"]!;
    }

    private static async Task<(HttpResponseMessage Response, string Body)> TeamLogin(App app, string team)
    {
        var callback = await app.CallbackAsync($"/auth/login?team={team}&return_to=/orders");
        return await app.GetAsync(callback.AbsoluteUri);
    }

    [Fact]
    public async Task ALoginForATeamAsksForTheTeam() =>
        Assert.Contains("urn:zitadel:iam:org:id:acme", await Scope(ZitadelTeamId.From("acme")));

    [Fact]
    public async Task ALoginForATeamGivesASessionOfThatTeam()
    {
        await using var app = await App.StartAsync(map: Spec.Protect);
        var (response, body) = await TeamLogin(app, "acme");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
    }

    [Fact]
    public async Task ALoginForAnotherTeamIsRefused()
    {
        await using var app = await App.StartAsync(map: Spec.Protect);
        var (response, _) = await TeamLogin(app, "other");
        Assert.Equal(HttpStatusCode.Forbidden, response.StatusCode);
    }

    [Fact]
    public async Task ALoginWithoutATeamAsksForNone() => Assert.DoesNotContain("urn:zitadel:iam:org:id:", await Scope(null));
}
