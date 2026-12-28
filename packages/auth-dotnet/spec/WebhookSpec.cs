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
    public async Task ASignedCallOfTheServerIsAccepted()
    {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(App.Seal));
        Assert.Equal(Body, Encoding.UTF8.GetString(await verifier.VerifyAsync(Call(DateTimeOffset.UtcNow))));
    }

    [Fact]
    public async Task ACallThatIsUnsignedOldChangedOrRepeatedIsRefused()
    {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(App.Seal), replay: new ZitadelReplayGuard(new ZitadelMemoryCache()));
        var now = DateTimeOffset.UtcNow;
        foreach (var bad in new[] { Call(null), Call(now.AddHours(-1)), Call(now, Body + " ") })
            await Assert.ThrowsAsync<ZitadelAuthException>(() => verifier.VerifyAsync(bad));
        await verifier.VerifyAsync(Call(now));
        await Assert.ThrowsAsync<ZitadelAuthException>(() => verifier.VerifyAsync(Call(now)));
    }
}
