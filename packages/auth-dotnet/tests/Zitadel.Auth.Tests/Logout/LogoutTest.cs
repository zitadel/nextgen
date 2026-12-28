namespace Zitadel.Auth.Tests;

public class LogoutTest
{
    public static TheoryData<int, string> Cases => Vectors.Rows("logout", "cases");

    [Theory, MemberData(nameof(Cases))]
    public async Task LogoutVectors(int index, string name)
    {
        var file = Vectors.Load("logout");
        var one = file["cases"]![index]!;
        var clock = Vectors.Clock(file["now"]!.GetValue<long>());
        var issuer = file["issuer"].Text();
        var metadata = $$"""{"issuer":"{{issuer}}","authorization_endpoint":"{{issuer}}/authorize","token_endpoint":"{{issuer}}/token","jwks_uri":"{{issuer}}/keys"}""";
        var secret = ZitadelSecret.From(new string('s', 32));
        var lifetime = new ZitadelLifetime(TimeSpan.FromHours(1), TimeSpan.FromHours(1));
        var auth = new ZitadelAuth(new()
        {
            Issuer = issuer,
            ClientId = file["clientId"].Text(),
            RedirectUrl = "https://app.example.com/auth/callback",
            Secrets = [secret],
            Lifetime = lifetime,
        }, new()
        {
            Clock = clock,
            Http = new Stub(r => Task.FromResult(Stub.Json(r.RequestUri!.AbsolutePath.EndsWith("/keys", StringComparison.Ordinal) ? file["jwks"]!.ToJsonString() : metadata))),
            SessionSource = new ZitadelStoredSession(new ZitadelSealer([secret]), lifetime, new ZitadelMemoryStore(), clock: clock),
        });
        var request = new HttpRequestMessage(HttpMethod.Post, "https://app.example.com/auth/backchannel-logout")
        {
            Content = new FormUrlEncodedContent([new("logout_token", one["token"].Text())]),
        };
        using var response = await auth.Logout.BackChannel().ReceiveAsync(request, TestContext.Current.CancellationToken);
        Assert.True(one["accepted"]!.GetValue<bool>() == ((int)response.StatusCode == 200), $"{name}: {(int)response.StatusCode}");
        Ran.Case("logout", "cases", index);
    }
}
