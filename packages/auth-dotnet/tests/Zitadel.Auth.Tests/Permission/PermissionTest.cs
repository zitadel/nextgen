namespace Zitadel.Auth.Tests;

public class PermissionTest
{
    private static readonly ZitadelTeamId Team = ZitadelTeamId.From("t");

    private static ZitadelPrincipal Principal(ZitadelTeamId? team, params ZitadelTeamId[] roleTeams) =>
        new(ZitadelPrincipalKind.User, ZitadelUserId.From("u"), team,
            roles: new Dictionary<string, IReadOnlyList<ZitadelTeamId>> { ["admin"] = roleTeams },
            scopes: [ZitadelScope.From("root")]);

    private static async Task<bool> Ask(ZitadelPermissions permissions, ZitadelPrincipal principal, ZitadelSubject subject, ZitadelTeamId? team = null) =>
        (await permissions.DecideAsync([new(principal, subject, null, team)]))[0].Allowed;

    private sealed class Own(params ZitadelAnswer[] answers) : IZitadelDecider
    {
        public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
            Task.FromResult<IReadOnlyList<ZitadelAnswer>>(answers);
    }

    [Fact]
    public async Task KeepsRolesAndScopesApart()
    {
        var principal = Principal(Team, Team);
        var permissions = new ZitadelPermissions();
        Assert.True(await Ask(permissions, principal, ZitadelRole.From("admin")));
        Assert.False(await Ask(permissions, principal, ZitadelScope.From("admin")));
        Assert.False(await Ask(permissions, principal, ZitadelRole.From("root")));
    }

    [Fact]
    public async Task LooksAtTheNamedTeam()
    {
        var principal = Principal(Team, Team);
        Assert.False(await Ask(new ZitadelPermissions(), principal, ZitadelRole.From("admin"), ZitadelTeamId.From("other")));
    }

    [Fact]
    public async Task GivesAnActionToTheOwnDecider()
    {
        var principal = Principal(Team, Team);
        var document = new ZitadelObjectRef("document", "42");
        Assert.True((await new ZitadelPermissions([new Own(new ZitadelAnswer(true))])
            .DecideAsync([new(principal, ZitadelAction.From("edit"), document)], TestContext.Current.CancellationToken))[0].Allowed);
    }

    [Fact]
    public async Task GivesConfigInvalidForAQuestionThatNothingCanAnswer()
    {
        var principal = Principal(Team, Team);
        var document = new ZitadelObjectRef("document", "1");
        await Support.CodeAsync("config_invalid", () => new ZitadelPermissions().DecideAsync([new(principal, ZitadelAction.From("read"))]));
        await Support.CodeAsync("config_invalid", () => new ZitadelPermissions().DecideAsync([new(principal, ZitadelRole.From("a"), document)]));
    }

    [Fact]
    public async Task DeniesWhenADeciderAnswersNothing()
    {
        var principal = Principal(Team, Team);
        await Support.CodeAsync("server_refused", () => new ZitadelPermissions([new Own()]).DecideAsync([new(principal, ZitadelAction.From("read"))]));
    }

    [Fact]
    public async Task RefusesARoleQuestionToTheScopeDecider()
    {
        var principal = Principal(Team, Team);
        await Support.CodeAsync("config_invalid", () => new ZitadelScopeDecider().DecideAsync([new(principal, ZitadelRole.From("admin"))]));
    }

    [Fact]
    public void RefusesEmptyNames()
    {
        Support.Field("action", () => ZitadelAction.From(""));
        Support.Field("object", () => new ZitadelObjectRef("", "1"));
    }

    [Fact]
    public async Task NeverCountsARoleOfSomeTeamWhenTheCallerHasNoTeam()
    {
        Assert.False(await Ask(new ZitadelPermissions(), Principal(null, Team), ZitadelRole.From("admin")));
    }

    [Fact]
    public async Task RefusesARoleThatBelongsToNoTeam()
    {
        var nextgen = Principal(null);
        Assert.False((await new ZitadelRoleDecider().DecideAsync([new(nextgen, ZitadelRole.From("admin"))], TestContext.Current.CancellationToken))[0].Allowed);
    }
}
