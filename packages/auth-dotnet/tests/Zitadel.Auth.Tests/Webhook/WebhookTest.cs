using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class WebhookTest
{
    private static JsonObject WebhookData => JsonNode.Parse("""
    {
      "cases": [
        {
          "name": "valid",
          "header": "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
          "body": "{\"event\":\"user.created\"}",
          "valid": true
        },
        {
          "name": "second signature matches",
          "header": "t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
          "body": "{\"event\":\"user.created\"}",
          "valid": true
        },
        {
          "name": "changed body",
          "header": "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
          "body": "{\"event\":\"user.created\"} ",
          "valid": false
        },
        {
          "name": "old",
          "header": "t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea",
          "body": "{\"event\":\"user.created\"}",
          "valid": false
        },
        {
          "name": "future",
          "header": "t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67",
          "body": "{\"event\":\"user.created\"}",
          "valid": false
        },
        {
          "name": "no time",
          "header": "v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
          "body": "{\"event\":\"user.created\"}",
          "valid": false
        },
        {
          "name": "no signature",
          "header": "t=1800000000",
          "body": "{\"event\":\"user.created\"}",
          "valid": false
        },
        {
          "name": "not JSON",
          "header": "t=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5",
          "body": "x",
          "valid": false
        }
      ],
      "headerName": "ZITADEL-Signature",
      "now": 1800000000,
      "secret": "0123456789abcdef0123456789abcdef",
      "toleranceSeconds": 300
    }
    """)!.AsObject();

    public static TheoryData<int, string> Cases => Support.Rows(WebhookData["cases"]!.AsArray());

    [Theory, MemberData(nameof(Cases))]
    public async Task WebhookVectors(int index, string name)
    {
        var file = WebhookData;
        var one = file["cases"]![index]!;
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(file["secret"].Text()), Support.Clock(file["now"]!.GetValue<long>()),
            TimeSpan.FromSeconds(file["toleranceSeconds"]!.GetValue<int>()));
        var request = new HttpRequestMessage(HttpMethod.Post, "https://app.example.com/hook")
        {
            Content = new ByteArrayContent(System.Text.Encoding.UTF8.GetBytes(one["body"].Text())),
        };
        request.Headers.TryAddWithoutValidation(file["headerName"].Text(), one["header"].Text());
        var passed = true;
        try { await verifier.VerifyAsync(request, TestContext.Current.CancellationToken); }
        catch (ZitadelAuthException) { passed = false; }
        Assert.True(one["valid"]!.GetValue<bool>() == passed, name);
    }

    private const string Key = "signing-key";

    private static HttpRequestMessage Call(string body, long time, string? signed = null, string key = Key)
    {
        var mac = Convert.ToHexString(System.Security.Cryptography.HMACSHA256.HashData(
            System.Text.Encoding.UTF8.GetBytes(key), System.Text.Encoding.UTF8.GetBytes($"{time}.{signed ?? body}"))).ToLowerInvariant();
        var request = Support.Request("/hook", HttpMethod.Post, ("zitadel-signature", $"t={time},v1={new string('0', 64)},v1={mac}"));
        request.Content = new StringContent(body);
        return request;
    }

    private static (ZitadelWebhookVerifier Verifier, long Now) Make(bool replay = false, ZitadelFixedClock? clock = null)
    {
        clock ??= new ZitadelFixedClock();
        return (new(ZitadelSecret.From(Key), clock, bodyLimit: 100, replay: replay ? new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)) : null),
            clock.Now().ToUnixTimeSeconds());
    }

    [Fact]
    public async Task Verify()
    {
        var (verifier, now) = Make();
        Assert.Equal("""{"a":1}""", System.Text.Encoding.UTF8.GetString(await verifier.VerifyAsync(Call("""{"a":1}""", now), TestContext.Current.CancellationToken)));
        var long101 = new string('a', 101);
        foreach (var (body, signed, age) in new[] { ("b", "a", 0), ("a", "a", 301), ("a", "a", -301), (long101, long101, 0), ("a.b.c.d.e", "a.b.c.d.e", 0) })
            await Support.CodeAsync("webhook_invalid", () => verifier.VerifyAsync(Call(body, now - age, signed)));
        var (guarded, at) = Make(true);
        await guarded.VerifyAsync(Call("1", at), TestContext.Current.CancellationToken);
        await Support.CodeAsync("webhook_invalid", () => guarded.VerifyAsync(Call("1", at)));
        var unsigned = Support.Request("/hook", HttpMethod.Post);
        unsigned.Content = new StringContent("a");
        await Support.CodeAsync("webhook_invalid", () => guarded.VerifyAsync(unsigned));
        var secret = ZitadelSecret.From(new string('k', 32));
        Support.Field("tolerance", () => new ZitadelWebhookVerifier(secret, tolerance: TimeSpan.Zero));
        Support.Field("bodyLimit", () => new ZitadelWebhookVerifier(secret, bodyLimit: 0));
        Support.Field("decrypter", () => new ZitadelWebhookVerifier(secret, decrypter: new Opens(() => "")));
        Support.Field("decrypter", () => new ZitadelWebhookVerifier(secret, keys: _ => new([])));
    }

    [Fact]
    public async Task ARepeatedCallIsRefusedWithoutAConfiguredGuard()
    {
        var (verifier, now) = Make();
        await verifier.VerifyAsync(Call("1", now), TestContext.Current.CancellationToken);
        await Support.CodeAsync("webhook_invalid", () => verifier.VerifyAsync(Call("1", now)));
    }

    [Fact]
    public async Task ARepeatedCallIsAcceptedWhenTheGuardIsOff()
    {
        var clock = new ZitadelFixedClock();
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(Key), clock, replayProtection: false);
        var now = clock.Now().ToUnixTimeSeconds();
        await verifier.VerifyAsync(Call("1", now), TestContext.Current.CancellationToken);
        Assert.Equal("1", System.Text.Encoding.UTF8.GetString(await verifier.VerifyAsync(Call("1", now), TestContext.Current.CancellationToken)));
    }

    [Fact]
    public async Task AChangedHeaderIsStillAReplay()
    {
        var (verifier, now) = Make(true);
        await verifier.VerifyAsync(Call("1", now), TestContext.Current.CancellationToken);
        var again = Call("1", now);
        var header = again.Headers.GetValues("zitadel-signature").Single();
        again.Headers.Remove("zitadel-signature");
        again.Headers.TryAddWithoutValidation("zitadel-signature", $"{header},v1=00");
        await Support.CodeAsync("webhook_invalid", () => verifier.VerifyAsync(again));
    }

    [Fact]
    public async Task AReplayAtTheLastMomentIsRefused()
    {
        var clock = new ZitadelFixedClock();
        var (verifier, now) = Make(true, clock);
        var time = now + 300;
        await verifier.VerifyAsync(Call("1", time), TestContext.Current.CancellationToken);
        clock.Advance(TimeSpan.FromSeconds(600));
        await Support.CodeAsync("webhook_invalid", () => verifier.VerifyAsync(Call("1", time)));
    }

    private sealed class Opens(Func<string> token) : IZitadelDecrypter
    {
        public ValueTask<string> DecryptAsync(string value, CancellationToken cancellationToken = default) => new(token());
    }

    [Fact]
    public async Task EncryptedBody()
    {
        var clock = new ZitadelFixedClock();
        var signer = ZitadelFakes.Signer();
        var jwt = new ZitadelJwt(clock: clock);
        var inner = await jwt.SignAsync(new() { ["a"] = 1 }, signer, cancellationToken: TestContext.Current.CancellationToken);
        var other = await jwt.SignAsync(new() { ["a"] = 1 }, ZitadelFakes.Signer(), cancellationToken: TestContext.Current.CancellationToken);
        var now = clock.Now().ToUnixTimeSeconds();
        ZitadelWebhookVerifier With(string token, Func<string?, ValueTask<IReadOnlyList<ZitadelPublicKey>>>? keys = null) =>
            new(ZitadelSecret.From(Key), clock, decrypter: new Opens(() => token), keys: keys ?? (_ => new([signer.PublicKey()])));
        Assert.Equal("""{"a":1}""", System.Text.Encoding.UTF8.GetString(await With(inner).VerifyAsync(Call("a.b.c.d.e", now), TestContext.Current.CancellationToken)));
        await Support.CodeAsync("webhook_invalid", () => With(other).VerifyAsync(Call("a.b.c.d.e", now)));
        await Support.CodeAsync("server_unavailable", () => With(inner, _ => throw new ZitadelAuthException(ZitadelErrorCode.ServerUnavailable)).VerifyAsync(Call("a.b.c.d.e", now)));
        await Support.CodeAsync("webhook_invalid", () => With("").VerifyAsync(Call("""{"a":1}""", now)));
    }
}
