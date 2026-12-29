using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;

namespace Zitadel.Auth.Spec;

public class TeamSwitchSpec
{
    private static async Task<HttpStatusCode> Switch(string team, bool needsLogin)
    {
        await using var app = await App.StartAsync(map: (web, auth, _) => web.MapGet("/switch", async (HttpContext context) =>
        {
            try
            {
                await auth.Sessions.SwitchTeamAsync(context.GetZitadelSession()!, ZitadelTeamId.From(team));
                return Results.StatusCode(needsLogin ? 500 : 200);
            }
            catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.LoginRequired)
            {
                return Results.StatusCode(needsLogin ? 200 : 500);
            }
        }).RequireZitadel(auth.Guards.Login()));
        return (await app.GetAsync("/switch")).Response.StatusCode;
    }

    [Fact]
    public async Task NeedsANewLoginForAnotherTeam() => Assert.Equal(HttpStatusCode.OK, await Switch("other", needsLogin: true));

    [Fact]
    public async Task TheTeamOfTheSessionNeedsNoNewLogin() => Assert.Equal(HttpStatusCode.OK, await Switch("acme", needsLogin: false));
}
