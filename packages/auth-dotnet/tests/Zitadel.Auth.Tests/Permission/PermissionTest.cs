namespace Zitadel.Auth.Tests;

public class PermissionTest
{
    private static readonly ZitadelTeamId Team = ZitadelTeamId.From("t");

    private static ZitadelPrincipal Principal(ZitadelTeamId? team, params ZitadelTeamId[] roleTeams) =>
        new(ZitadelPrincipalKind.User, ZitadelUserId.From("u"), team,
            roles: new Dictionary<string, IReadOnlyList<ZitadelTeamId>> { ["admin"] = roleTeams },
            scopes: [ZitadelScope.From("root")]);

    private sealed class Own(params ZitadelAnswer[] answers) : IZitadelDecider
    {
        public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
            Task.FromResult<IReadOnlyList<ZitadelAnswer>>(answers);
    }

    [Fact]
    public async Task Decide()
    {
        var principal = Principal(Team, Team);
        var permissions = new ZitadelPermissions();
        async Task<bool> Ask(ZitadelSubject subject, ZitadelTeamId? team = null) =>
            (await permissions.DecideAsync([new(principal, subject, null, team)]))[0].Allowed;
        Assert.True(await Ask(ZitadelRole.From("admin")));
        Assert.False(await Ask(ZitadelScope.From("admin")));
        Assert.False(await Ask(ZitadelRole.From("root")));
        Assert.False(await Ask(ZitadelRole.From("admin"), ZitadelTeamId.From("other")));
        var document = new ZitadelObjectRef("document", "42");
        Assert.True((await new ZitadelPermissions([new Own(new ZitadelAnswer(true))])
            .DecideAsync([new(principal, ZitadelAction.From("edit"), document)], TestContext.Current.CancellationToken))[0].Allowed);
        await Support.CodeAsync("config_invalid", () => permissions.DecideAsync([new(principal, ZitadelAction.From("read"))]));
        await Support.CodeAsync("config_invalid", () => permissions.DecideAsync([new(principal, ZitadelRole.From("a"), document)]));
        await Support.CodeAsync("server_refused", () => new ZitadelPermissions([new Own()]).DecideAsync([new(principal, ZitadelAction.From("read"))]));
        await Support.CodeAsync("config_invalid", () => new ZitadelScopeDecider().DecideAsync([new(principal, ZitadelRole.From("admin"))]));
        Support.Field("action", () => ZitadelAction.From(""));
        Support.Field("object", () => new ZitadelObjectRef("", "1"));
    }

    [Fact]
    public async Task ARoleNeedsATeam()
    {
        Assert.False((await new ZitadelPermissions().DecideAsync([new(Principal(null, Team), ZitadelRole.From("admin"))], TestContext.Current.CancellationToken))[0].Allowed);
        Assert.False((await new ZitadelRoleDecider().DecideAsync([new(Principal(null), ZitadelRole.From("admin"))], TestContext.Current.CancellationToken))[0].Allowed);
    }
}
