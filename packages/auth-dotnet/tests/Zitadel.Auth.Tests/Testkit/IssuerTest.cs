namespace Zitadel.Auth.Tests;

public class IssuerTest
{
    private static async Task<HttpResponseMessage> SendAsync(HttpMessageHandler handler, string url, params (string, string)[] form)
    {
        using var client = new HttpClient(handler, false);
        return form.Length == 0
            ? await client.GetAsync(url)
            : await client.PostAsync(url, new FormUrlEncodedContent(form.Select(f => KeyValuePair.Create(f.Item1, f.Item2))));
    }

    [Fact]
    public async Task FakeIssuerSignsTokens()
    {
        var issuer = new ZitadelFakeIssuer();
        var jwt = new ZitadelJwt(clock: issuer.Clock);
        Assert.Equal(issuer.Issuer, (await jwt.VerifyAsync(await issuer.TokenAsync(), _ => new([issuer.PublicKey()]))).String("iss"));
        Assert.Equal(404, (int)(await SendAsync(issuer, $"{issuer.Issuer}/nothing")).StatusCode);
        var service = await SendAsync(issuer, $"{issuer.Issuer}/token", ("grant_type", "client_credentials"), ("resource", "https://api.example.com"));
        Assert.Contains("\"expires_in\":300", await service.Content.ReadAsStringAsync(TestContext.Current.CancellationToken), StringComparison.Ordinal);
        issuer.LogIn(ZitadelFakeUser.Named("grace").WithMfa());
        Assert.Equal("grace", issuer.Claims["sub"]!.GetValue<string>());
        Assert.Equal("grace", ZitadelJwt.Peek(await issuer.LogoutTokenAsync("grace")).String("sub"));
        foreach (var (token, claim, want) in new[]
        {
            (await issuer.TokenAsync(ZitadelFakeUser.Named("ada").Claims()), "sub", "ada"),
            (await issuer.ServiceTokenAsync("job", "https://api.example.com"), "sub", "job"),
            (await issuer.LogoutTokenAsync("ada", "sid"), "sid", "sid"),
        })
        {
            var claims = ZitadelJwt.Peek(token);
            Assert.Equal((want, issuer.Issuer), (claims.String(claim), claims.String("iss")));
        }
    }

    [Fact]
    public async Task TransportAndIssuer()
    {
        var issuer = new ZitadelFakeIssuer();
        await SendAsync(issuer, $"{issuer.Issuer}/revoke", ("token", "one"));
        Assert.Equal(["one"], issuer.Revoked);
        var answer = await SendAsync(issuer, $"{issuer.Issuer}/authorize?redirect_uri=https://app.example.com/cb&state=s");
        var back = Query.Parse(answer.Headers.Location!.Query);
        Assert.Equal("s", back.Get("state"));
        Assert.NotEmpty(back.Get("code")!);
        var inactive = await SendAsync(issuer, $"{issuer.Issuer}/introspect", ("token", "nonsense"));
        Assert.Equal("""{"active":false}""", await inactive.Content.ReadAsStringAsync(TestContext.Current.CancellationToken));
        var transport = new ZitadelScriptedTransport(issuer);
        transport.FailNext(1);
        using var client = new HttpClient(transport);
        var address = $"{issuer.Issuer}/.well-known/openid-configuration";
        await Assert.ThrowsAnyAsync<Exception>(() => client.GetAsync(address));
        Assert.Equal(200, (int)(await client.GetAsync(address)).StatusCode);
    }

    [Fact]
    public async Task TheFakeLoginRedirectsOnlyToSafeAddresses()
    {
        foreach (var (redirect, status) in new[]
        {
            ("https://app.example.com/auth/callback", 302), ("http://localhost:3000/auth/callback", 302), ("http://evil.example.com/", 400),
            ("//evil.example.com", 400), ("javascript:alert(1)", 400), ("https://a@app.example.com/", 400), ("https://app.example.com/#x", 400), ("/relative", 400),
        })
        {
            var issuer = new ZitadelFakeIssuer();
            var response = await SendAsync(issuer, $"{issuer.Issuer}/authorize?client_id={issuer.ClientId}&redirect_uri={Uri.EscapeDataString(redirect)}");
            Assert.True((int)response.StatusCode == status, $"{redirect}: {(int)response.StatusCode}");
        }
    }
}
