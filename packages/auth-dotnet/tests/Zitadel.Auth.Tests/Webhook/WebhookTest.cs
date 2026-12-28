namespace Zitadel.Auth.Tests;

public class WebhookTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("webhook", "cases");

    [Theory, MemberData(nameof(Cases))]
    public async Task WebhookVectors(int index, string name)
    {
        var file = Vectors.Load("webhook");
        var one = file["cases"]![index]!;
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.From(file["secret"].Text()), Vectors.Clock(file["now"]!.GetValue<long>()),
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
        Ran.Case("webhook", "cases", index);
    }
}
