using System.Text.Json.Nodes;
using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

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

    [Theory]
    [InlineData("admin", HttpStatusCode.OK)]
    [InlineData("owner", HttpStatusCode.Forbidden)]
    public async Task AnswersAUserWithTheRoleWithTheStatus(string role, HttpStatusCode status)
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/orders", Whoami).RequireZitadel(auth.Guards.Role(ZitadelRole.From(role))));
        Assert.Equal(status, (await app.GetAsync("/orders")).Response.StatusCode);
    }

    [Fact]
    public async Task RefusesAnActionWithoutADecisionPoint()
    {
        await using var app = await Can(async (auth, principal) =>
        {
            try { await auth.CanAsync(principal, ZitadelAction.From("read")); }
            catch (ZitadelAuthException) { return true; }
            return false;
        });
        Assert.Equal(HttpStatusCode.OK, (await app.GetAsync("/can")).Response.StatusCode);
    }

    [Fact]
    public async Task AllowsNothing()
    {
        await using var app = await App.StartAsync();
        var decider = new ZitadelAuthZenDecider(app.Auth, "https://127.0.0.1:1");
        await Throws(ZitadelErrorCode.ServerUnavailable, () => decider.EvaluateAllAsync(
            [new ZitadelEvaluation(new("identity", "ada"), "read", new("doc", "1"), new JsonObject())]));
    }
}
