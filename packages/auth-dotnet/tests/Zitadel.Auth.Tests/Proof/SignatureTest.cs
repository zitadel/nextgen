namespace Zitadel.Auth.Tests;

public class SignatureTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("http_signature", "cases");

    [Theory, MemberData(nameof(Cases))]
    public async Task SignatureVectors(int index, string name)
    {
        var file = Vectors.Load("http_signature");
        var one = file["cases"]![index]!;
        var keys = file["jwks"]!["keys"]!.AsArray().Select(k => new ZitadelPublicKey(k!.DeepClone().AsObject(), k["alg"].Text(),
            ZitadelKeyId.From(k["kid"].Text()))).ToList();
        var clock = Vectors.Clock(file["now"]!.GetValue<long>());
        var checker = new ZitadelHttpSignatureChecker(keys, clock, TimeSpan.FromSeconds(file["maxAgeSeconds"]!.GetValue<int>()));
        var request = new HttpRequestMessage(new HttpMethod(one["method"].Text()), one["url"].Text());
        if (one["body"]?.GetValue<string>() is { Length: > 0 } body) request.Content = new ByteArrayContent(System.Text.Encoding.UTF8.GetBytes(body));
        foreach (var (header, value) in one["headers"]!.AsObject())
            if (!request.Headers.TryAddWithoutValidation(header, value.Text()))
                (request.Content ??= new ByteArrayContent([])).Headers.TryAddWithoutValidation(header, value.Text());
        var passed = true;
        try { await checker.CheckAsync(request, new ZitadelClaims(new System.Text.Json.Nodes.JsonObject().Element()), TestContext.Current.CancellationToken); }
        catch (ZitadelAuthException) { passed = false; }
        Assert.True(one["valid"]!.GetValue<bool>() == passed, name);
        if (passed && request.Headers.TryGetValues("signature", out var signed))
        {
            // The padding of the signature is optional.
            var unpadded = System.Text.RegularExpressions.Regex.Replace(signed.Single(), "=+:$", ":");
            request.Headers.Remove("signature");
            request.Headers.TryAddWithoutValidation("signature", unpadded);
            var again = new ZitadelHttpSignatureChecker(keys, clock, TimeSpan.FromSeconds(file["maxAgeSeconds"]!.GetValue<int>()));
            await again.CheckAsync(request, new ZitadelClaims(new System.Text.Json.Nodes.JsonObject().Element()), TestContext.Current.CancellationToken);
        }
        Ran.Case("http_signature", "cases", index);
    }
}
