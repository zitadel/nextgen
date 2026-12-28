using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;

namespace Zitadel.Auth.Spec;

public class ResourceTokenSpec
{
    private const string Billing = "https://billing.example.com";

    /// <summary>
    /// Logs in with a request for the billing API and then asks /token for a token of the resource, and again with
    /// the session that the first call gave.
    /// </summary>
    private static async Task<(string Body, int Renewals)> Billed(string issuer, string resource)
    {
        var faults = new Faults();
        var wanted = ZitadelResourceUrl.From(resource);
        await using var app = await App.StartAsync(issuer, new() { Http = faults }, (web, auth, _) =>
        {
            web.MapGet("/start", async (HttpContext context) =>
            {
                var redirect = await auth.Login.StartAsync(new() { ReturnTo = "/token", Resources = [ZitadelResourceUrl.From(Billing)] });
                foreach (var cookie in redirect.Cookies) context.Response.Headers.Append("set-cookie", cookie);
                return Results.Redirect(redirect.Location.OriginalString);
            });
            web.MapGet("/token", async (HttpContext context) =>
                {
                    try
                    {
                        var next = await auth.Tokens.AccessTokenForAsync(context.GetZitadelSession()!, wanted);
                        next = await auth.Tokens.AccessTokenForAsync(next, wanted);
                        return next.AccessTokenFor(wanted).Reveal().Length > 0 ? "token" : "";
                    }
                    catch (ZitadelAuthException error) { return error.Code; }
                    catch (ZitadelResourceTokenException error) { return error.Code; }
                }).RequireZitadel(auth.Guards.Login());
        });
        return ((await app.GetAsync("/start")).Body, faults.Renewals);
    }

    [Fact]
    public async Task ALoginGetsATokenForAnotherApiOnce() => Assert.Equal(("token", 1), await Billed("plain", Billing));

    [Fact]
    public async Task ATokenForAnApiThatTheLoginDidNotAskForIsRefused() =>
        Assert.Equal((ZitadelErrorCode.ConfigInvalid, 0), await Billed("plain", "https://payroll.example.com"));

    // This issuer of the mock server names only the orders API in "aud".
    [Fact]
    public async Task ATokenWithAnotherAudienceIsRefused() =>
        Assert.Equal(ZitadelErrorCode.TokenInvalid, (await Billed("zitadel", Billing)).Body);

    // A nextgen server grants the API of a login only, and refuses another one with invalid_target.
    [Fact]
    public async Task AResourceWithoutAGrantStartsALoginForIt()
    {
        var faults = new Faults { Code = "invalid_target" };
        var billing = ZitadelResourceUrl.From(Billing);
        Uri? login = null;
        await using var app = await App.StartAsync("plain", new() { Http = faults, Dialect = new ZitadelV5Dialect() }, (web, auth, _) =>
            web.MapGet("/token", async (HttpContext context) =>
            {
                faults.Refuse = true;
                var session = context.GetZitadelSession()! with
                {
                    ResourceTokens = new Dictionary<ZitadelResourceUrl, ZitadelTokenSet>(),
                    RequestedResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?> { [billing] = null },
                };
                try { await auth.Tokens.AccessTokenForAsync(session, billing); }
                catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.LoginRequired) { login = error.LoginUrl; }
                return "";
            }).RequireZitadel(auth.Guards.Login()));
        await app.GetAsync("/token");
        Assert.NotNull(login);
        using var client = new HttpClient(new SocketsHttpHandler { AllowAutoRedirect = false });
        var to = (await client.GetAsync(login)).Headers.Location!;
        Assert.Equal(Billing, System.Web.HttpUtility.ParseQueryString(to.Query)["resource"]);
    }
}
