using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class TokenTest
{
    public static TheoryData<int, string> Audiences => Vectors.Rows("resources", "audience");

    [Theory, MemberData(nameof(Audiences))]
    public async Task ResourceVectorAudiences(int index, string name)
    {
        var one = Vectors.List("resources", "audience")[index]!;
        var v4 = one["dialect"].Text() == "v4";
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), v4 ? issuer.Options() : issuer.Options() with { Dialect = new ZitadelV5Dialect() });
        var access = await issuer.TokenAsync(new() { ["aud"] = one["aud"]!.DeepClone() });
        issuer.Answers["/token"] = () => Stub.Json(new JsonObject
        {
            ["access_token"] = access,
            ["token_type"] = "Bearer",
            ["refresh_token"] = "rotated",
            ["expires_in"] = 60,
        }.ToJsonString());
        var resource = ZitadelResourceUrl.From(one["resource"].Text());
        var fake = ZitadelFakes.User(issuer.Clock);
        var session = fake with
        {
            Tokens = fake.Tokens with { RefreshToken = ZitadelRefreshToken.From("old") },
            RequestedResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?>
            {
                [resource] = one["project"] is { } project ? ZitadelProjectId.From(project.Text()) : null,
            },
        };
        var accepted = true;
        ZitadelUserSession next;
        try { next = await auth.Tokens.AccessTokenForAsync(session, resource); }
        catch (ZitadelResourceTokenException error) { (accepted, next) = (false, error.Session); }
        Assert.True(one["accepted"]!.GetValue<bool>() == accepted, name);
        // The refused token is not kept, the rotated refresh token is.
        Assert.Equal(accepted, next.ResourceTokens.ContainsKey(resource));
        Assert.Equal("rotated", next.Tokens.RefreshToken!.Reveal());
        Assert.Equal(v4 ? access : "fake-access-token", next.AccessToken().Reveal());
        Ran.Case("resources", "audience", index);
    }
}
