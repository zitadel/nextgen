namespace Zitadel.Auth.Tests;

public class GuardTest
{
    [Fact]
    public void Results()
    {
        foreach (var one in Vectors.List("errors", "codes"))
        {
            var error = new ZitadelAuthException(one!["code"]!.Text());
            var refuse = ZitadelRefuse.Refusal(error);
            Assert.Equal(one["httpStatus"]!.GetValue<int>(), refuse.Status);
            Assert.Equal(error.Temporary ? "5" : null, refuse.Headers.FirstOrDefault(h => h.Key == "retry-after").Value);
        }
    }

    [Fact]
    public void BearerToken()
    {
        static HttpRequestMessage With(string value, string url = "https://app.example.com/")
        {
            var request = new HttpRequestMessage(HttpMethod.Get, url);
            request.Headers.TryAddWithoutValidation("authorization", value);
            return request;
        }
        Assert.Equal("abc", Guarding.BearerToken(With("Bearer abc"))!.Reveal());
        Assert.Null(Guarding.BearerToken(With("Basic abc")));
        foreach (var refused in new[] { With("Bearer"), With("Bearer a b"), With("Bearer a", "https://app.example.com/?access_token=a") })
            Assert.Equal("token_invalid", Assert.Throws<ZitadelAuthException>(() => Guarding.BearerToken(refused)).Code);
    }

    [Fact]
    public void CookiesAreSecureExceptOnTheOwnMachine()
    {
        var away = new HttpRequestMessage(HttpMethod.Get, "http://app.example.com/");
        var own = new HttpRequestMessage(HttpMethod.Get, "http://localhost/");
        Assert.Equal(["a=1; Secure"], Guarding.Secured(new HttpRequestMessage(HttpMethod.Get, "http://app.localhost/"), ["a=1"]));
        Assert.Equal(["a=1; Secure"], Guarding.Secured(away, ["a=1"]));
        Assert.Equal(["a=1"], Guarding.Secured(own, ["a=1"]));
        Assert.Equal(["a=1; secure"], Guarding.Secured(away, ["a=1; secure"]));
        using var handled = new HttpResponseMessage();
        handled.Headers.TryAddWithoutValidation("set-cookie", "a=; Max-Age=0");
        Assert.Equal(["a=; Max-Age=0", "b=2"], Guarding.WithSessionCookies(handled, ["a=1", "b=2"]).SetCookies());
    }

    [Fact]
    public void ARefusalHasNoBodyWithoutProblemDetails()
    {
        var error = new ZitadelAuthException(ZitadelErrorCode.PermissionMissing);
        Assert.Null(ZitadelRefuse.Refusal(error).Problem);
        Assert.Equal(403, ZitadelRefuse.Refusal(error, problemDetails: true).Problem!.Status);
    }

    [Fact]
    public void AResultThatPassesCanAddHeaders()
    {
        var proceed = new ZitadelProceed(Headers: new Dictionary<string, string> { ["dpop-nonce"] = "n" });
        Assert.Equal("n", proceed.Headers!["dpop-nonce"]);
    }

    [Fact]
    public void ABearerTokenIsNotADPoPToken() => Assert.Null(Guarding.BearerToken(Support.Get("/", ("authorization", "DPoP at"))));

    [Fact]
    public async Task RejectConfiguration()
    {
        var issuer = new ZitadelFakeIssuer();
        var guards = new ZitadelAuth(issuer.Config(), issuer.Options()).Guards;
        Support.Field("expectation", () => guards.Reject(new() { Callers = [ZitadelPrincipalKind.Service] }));
        Support.Code("config_invalid", () => guards.Reject(new() { Callers = [] }));
        Support.Code("config_invalid", () => guards.Reject(new() { Expectation = new(ZitadelIssuer.From("https://i.example"), []) }));
        var result = await guards.Reject().DecideAsync(Support.Get("/orders"), cancellationToken: TestContext.Current.CancellationToken);
        var refused = Assert.IsType<ZitadelRefuse>(result);
        Assert.Equal(401, refused.Status);
        Assert.StartsWith("Bearer", refused.Headers.First(h => h.Key == "www-authenticate").Value, StringComparison.Ordinal);
    }
}
