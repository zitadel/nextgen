namespace Zitadel.Auth.Tests;

public class GrantTest
{
    [Fact]
    public async Task RefreshVectors()
    {
        foreach (var one in Vectors.List("refresh", "cases"))
        {
            var issuer = new ZitadelFakeIssuer();
            var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
            issuer.Answers["/token"] = () => Stub.Json(one!["body"]!.ToJsonString(), one["status"]!.GetValue<int>());
            var renewer = new ZitadelTokenRenewer(auth.TokenClient, new ZitadelSealer(auth.Config.Secrets!), auth.Services);
            var set = new ZitadelTokenSet(ZitadelAccessToken.From("old")) { RefreshToken = ZitadelRefreshToken.From("r1") };
            string? code = null;
            try { await renewer.RenewAsync(set); }
            catch (ZitadelAuthException error) { code = error.Code; }
            Assert.True(one!["error"]?.GetValue<string>() == code, $"{one["name"]}: {code}");
        }
        Ran.All("refresh", "cases");
    }
}
