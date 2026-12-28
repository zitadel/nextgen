using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class DpopTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("dpop", "cases");

    private static HttpRequestMessage Incoming(string method, string url, string? token, string? proof)
    {
        var request = new HttpRequestMessage(new HttpMethod(method), url);
        if (!string.IsNullOrEmpty(token)) request.Headers.TryAddWithoutValidation("authorization", $"DPoP {token}");
        if (!string.IsNullOrEmpty(proof)) request.Headers.TryAddWithoutValidation("dpop", proof);
        return request;
    }

    [Theory, MemberData(nameof(Cases))]
    public async Task DPoPVectors(int index, string name)
    {
        var file = Vectors.Load("dpop");
        var one = file["cases"]![index]!;
        var clock = Vectors.Clock(one["now"]!.GetValue<long>());
        var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)),
            algorithms: [.. ZitadelStandardAlgorithms.All, new Ed25519Algorithm()],
            window: TimeSpan.FromSeconds(file["window"]!.GetValue<int>()), clock: clock);
        var claims = new ZitadelClaims(new JsonObject { ["cnf"] = new JsonObject { ["jkt"] = one["jkt"]?.DeepClone() } }.Element());
        var result = "ok";
        try
        {
            await checker.CheckAsync(Incoming(one["method"].Text(), one["url"].Text(), one["token"]?.GetValue<string>(), one["proof"]?.GetValue<string>()),
                claims, TestContext.Current.CancellationToken);
        }
        catch (ZitadelAuthException error) { result = error.ServerError ?? error.Code; }
        Assert.True(one["result"].Text() == result, $"{name}: {result}");
        Ran.Case("dpop", "cases", index);
    }

    private static ZitadelDPoPSender Sender(IZitadelClock? clock = null) => new(ZitadelFakes.Signer(), clock);

    [Fact]
    public async Task DPoPTargets()
    {
        var sender = Sender();
        var targets = Vectors.List("dpop", "targets");
        for (var index = 0; index < targets.Count; index++)
        {
            var request = new HttpRequestMessage(HttpMethod.Get, targets[index]!["address"].Text());
            await sender.ProveAsync(request, null, null, TestContext.Current.CancellationToken);
            var proof = request.Headers.NonValidated["dpop"].ToString().Split('.')[1];
            var htu = JsonNode.Parse(System.Buffers.Text.Base64Url.DecodeFromChars(proof))!["htu"].Text();
            Assert.Equal(targets[index]!["htu"].Text(), htu);
            Ran.Case("dpop", "targets", index);
        }
    }
}
