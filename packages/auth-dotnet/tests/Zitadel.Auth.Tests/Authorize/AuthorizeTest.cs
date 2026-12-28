namespace Zitadel.Auth.Tests;

public class AuthorizeTest
{
    [Fact]
    public async Task PKCEVectors()
    {
        foreach (var one in Vectors.List("pkce", "cases"))
        {
            var verifier = one!["verifier"].Text();
            var challenge = one["challenge"].Text();
            Assert.Equal(challenge, ZitadelPkceStep.Challenge(verifier));
            if (!Base64Url.TryDecode(verifier, out var bytes) || Base64Url.Encode(bytes) != verifier) continue;
            var request = await new ZitadelPkceStep(new ZitadelFixedRandom(bytes)).PrepareAsync(new([]), TestContext.Current.CancellationToken);
            Assert.Equal(challenge, request.Params.Single(p => p.Key == "code_challenge").Value);
        }
        Ran.All("pkce", "cases");
    }
}
