using System.Text.Json;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class HttpSignatureSpec
{
    private static readonly ZitadelClaims NoClaims = new(JsonDocument.Parse("{}").RootElement);

    private static HttpRequestMessage Request() => new(HttpMethod.Get, "https://orders.example.com/x");

    private static HttpRequestMessage Posted() => new(HttpMethod.Post, "https://orders.example.com/x") { Content = new StringContent("{}") };

    [Fact]
    public async Task RefusesARequestThatWasSentBefore()
    {
        var key = ZitadelFakes.Signer();
        var checker = new ZitadelHttpSignatureChecker([key.PublicKey()], replay: new ZitadelReplayGuard(new ZitadelMemoryCache()));
        var request = Request();
        await new ZitadelHttpSignatureSender(key).ProveAsync(request, null, null);
        await checker.CheckAsync(request, NoClaims);
        await Throws(ZitadelErrorCode.ProofRepeated, () => checker.CheckAsync(request, NoClaims));
    }

    [Fact]
    public async Task NeedsTheSignatureWhenTheApiChecksIt()
    {
        var key = ZitadelFakes.Signer();
        var checker = new ZitadelHttpSignatureChecker([key.PublicKey()]);
        await Assert.ThrowsAsync<ZitadelAuthException>(() => checker.CheckAsync(Request(), NoClaims));
        var request = Request();
        await new ZitadelHttpSignatureSender(key).ProveAsync(request, null, null);
        request.Method = HttpMethod.Delete;
        await Assert.ThrowsAsync<ZitadelAuthException>(() => checker.CheckAsync(request, NoClaims));
    }

    [Fact]
    public async Task RefusesARequestWhoseBodyWasChanged()
    {
        var key = ZitadelFakes.Signer();
        var checker = new ZitadelHttpSignatureChecker([key.PublicKey()]);
        var request = Posted();
        await new ZitadelHttpSignatureSender(key).ProveAsync(request, null, null);
        request.Content = new StringContent("[]");
        await Throws(ZitadelErrorCode.ProofInvalid, () => checker.CheckAsync(request, NoClaims));
    }
}
