using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;

namespace Zitadel.Auth.Spec;

public class PermissionSpec
{
    private static Task<App> Can(Func<ZitadelAuth, ZitadelPrincipal, Task<bool>> right) => App.StartAsync(map: (web, auth, _) =>
        web.MapGet("/can", async (HttpContext context) =>
                await right(auth, context.GetZitadelPrincipal()!) ? Results.Ok() : Results.StatusCode(500))
            .RequireZitadel(auth.Guards.Login()));

    [Fact]
    public async Task TheRolesOfATokenAnswerQuestions()
    {
        await using var app = await Can(async (auth, principal) =>
            await auth.CanAsync(principal, ZitadelRole.From("admin")) && !await auth.CanAsync(principal, ZitadelRole.From("owner")));
        Assert.Equal(HttpStatusCode.OK, (await app.GetAsync("/can")).Response.StatusCode);
    }

    [Fact]
    public async Task AnActionWithoutADecisionPointIsRefused()
    {
        await using var app = await Can(async (auth, principal) =>
        {
            try { await auth.CanAsync(principal, ZitadelAction.From("read")); }
            catch (ZitadelAuthException) { return true; }
            return false;
        });
        Assert.Equal(HttpStatusCode.OK, (await app.GetAsync("/can")).Response.StatusCode);
    }
}
