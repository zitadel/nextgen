namespace Zitadel.Auth.Tests;

public class VerifierTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("jwt", "cases");

    [Theory, MemberData(nameof(Cases))]
    public async Task JWTVectors(int index, string name)
    {
        var file = Vectors.Load("jwt");
        var one = file["cases"]![index]!;
        var clock = Vectors.Clock(file["now"]!.GetValue<long>());
        var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(file["jwks"]!.ToJsonString()))), clock);
        var set = new ZitadelKeySet($"{file["issuer"].Text()}/keys", services);
        var verifier = new ZitadelLocalVerifier(_ => Task.FromResult(set), new ZitadelV4Dialect(), clock: clock);
        string? code = null;
        try
        {
            await verifier.VerifyAsync(ZitadelAccessToken.From(one["token"].Text()),
                new(ZitadelIssuer.From(file["issuer"].Text()), [ZitadelAudience.From(file["audience"].Text())]),
                TestContext.Current.CancellationToken);
        }
        catch (ZitadelAuthException error) { code = error.Code; }
        Assert.True(one["error"]?.GetValue<string>() == code, $"{name}: {code}");
        Ran.Case("jwt", "cases", index);
    }
}
