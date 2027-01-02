using System.Security.Cryptography;
using System.Text;

namespace Zitadel.Auth.Spec;

public class WebhookSpec
{
    private const string Body = """{"event":"user.added"}""";

    private static HttpRequestMessage Call(DateTimeOffset? at, string sent = Body)
    {
        var request = new HttpRequestMessage(HttpMethod.Post, "https://app.example.com/hook") { Content = new StringContent(sent) };
        if (at is not { } time) return request;
        var stamp = time.ToUnixTimeSeconds();
        var mac = HMACSHA256.HashData(Encoding.UTF8.GetBytes(App.Seal), Encoding.UTF8.GetBytes($"{stamp}.{Body}"));
        request.Headers.TryAddWithoutValidation("ZITADEL-Signature", $"t={stamp},v1={Convert.ToHexStringLower(mac)}");
        return request;
    }

    [Fact]
    public async Task AcceptsASignedCallOnce()
    {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(App.Seal), replay: new ZitadelReplayGuard(new ZitadelMemoryCache()));
        var now = DateTimeOffset.UtcNow;
        Assert.Equal(Body, Encoding.UTF8.GetString(await verifier.VerifyAsync(Call(now))));
        await Assert.ThrowsAsync<ZitadelAuthException>(() => verifier.VerifyAsync(Call(now)));
    }

    [Fact]
    public async Task RefusesABodyThatWasChanged()
    {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(App.Seal));
        await Assert.ThrowsAsync<ZitadelAuthException>(() => verifier.VerifyAsync(Call(DateTimeOffset.UtcNow, Body + " ")));
    }

    [Fact]
    public async Task RefusesAnOldCall()
    {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(App.Seal));
        await Assert.ThrowsAsync<ZitadelAuthException>(() => verifier.VerifyAsync(Call(DateTimeOffset.UtcNow.AddHours(-1))));
    }

    [Fact]
    public async Task RefusesACallWithoutASignature()
    {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(App.Seal));
        await Assert.ThrowsAsync<ZitadelAuthException>(() => verifier.VerifyAsync(Call(null)));
    }
}
