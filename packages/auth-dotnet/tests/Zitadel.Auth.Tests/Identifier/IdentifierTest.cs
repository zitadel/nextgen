namespace Zitadel.Auth.Tests;

public class IdentifierTest
{
    [Fact]
    public void ResourceURLAudienceKeepsText()
    {
        foreach (var value in new[] { "https://acme.zitadel.cloud", "https://acme.zitadel.cloud/", "http://localhost:8080", "http://127.0.0.1", "http://[::1]:1" })
            Assert.Equal(value, ZitadelResourceUrl.From(value).Value);
        foreach (var (value, written) in new[]
        {
            ("https://a.example:443", "https://a.example"), ("https://a.example:443/mcp", "https://a.example/mcp"),
            ("HTTPS://A.example:443/Mcp", "HTTPS://A.example/Mcp"), ("http://localhost:80/", "http://localhost/"),
            ("http://[::1]:80", "http://[::1]"), ("https://a.example:80", "https://a.example:80"),
            ("https://a.example:4430", "https://a.example:4430"), ("https://a.example/x:443", "https://a.example/x:443"),
        })
            Assert.Equal(written, ZitadelResourceUrl.From(value).Value);
        foreach (var value in new[] { "", "acme.zitadel.cloud", "http://example.com", " https://a.example", "https://a.example#f" })
            Support.Field("resourceUrl", () => ZitadelResourceUrl.From(value));
        Assert.Equal("https://api.example.com/", ZitadelAudience.From(ZitadelResourceUrl.From("https://api.example.com/").Value).Value);
    }

    [Fact]
    public void RefusesUserInfo()
    {
        foreach (var value in new[] { "https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example" })
        {
            var issuer = Assert.Throws<ZitadelAuthException>(() => ZitadelIssuer.From(value));
            var resource = Assert.Throws<ZitadelAuthException>(() => ZitadelResourceUrl.From(value));
            Assert.DoesNotContain("s3cret", issuer.ToString() + resource);
        }
        Assert.Equal("https://a.example/@x", ZitadelIssuer.From("https://a.example/@x").Value);
        Assert.Equal("https://a.example/@x", ZitadelResourceUrl.From("https://a.example/@x").Value);
    }

    [Fact]
    public void StringsAndFromRoundTrip()
    {
        foreach (var (field, from) in new (string, Func<string, object>)[]
        {
            ("audience", v => ZitadelAudience.From(v)), ("clientId", v => ZitadelClientId.From(v)), ("keyId", v => ZitadelKeyId.From(v)),
            ("projectId", v => ZitadelProjectId.From(v)), ("role", ZitadelRole.From), ("serverSessionId", v => ZitadelServerSessionId.From(v)),
            ("sessionId", v => ZitadelSessionId.From(v)), ("teamId", v => ZitadelTeamId.From(v)), ("userId", v => ZitadelUserId.From(v)),
            ("idpId", v => ZitadelIdpId.From(v)),
        })
        {
            Assert.Equal("abc/", from("abc/").ToString());
            Support.Field(field, () => from(""));
        }
        foreach (var value in new[] { "https://acme.zitadel.cloud", "https://acme.zitadel.cloud/", "http://localhost:8080", "http://127.0.0.1", "http://[::1]:1" })
            Assert.Equal(value, ZitadelIssuer.From(value).Value);
        foreach (var value in new[] { "", "acme.zitadel.cloud", "http://example.com", " https://a.example", "https://a.example#f" })
            Support.Field("issuer", () => ZitadelIssuer.From(value));
        Assert.Equal(ZitadelRole.From("abc/"), ZitadelRole.From("abc/"));
        Assert.NotEqual(ZitadelRole.From("abc/"), ZitadelRole.From("abc"));
        Assert.Equal(ZitadelScope.From("abc/"), ZitadelScope.From("abc/"));
        Support.Field("scope", () => ZitadelScope.From(""));
        Support.Code("config_invalid", () => ZitadelScope.From("a b"));
        Assert.Equal(["a", "b"], new[] { "a", "b" }.Select(v => ZitadelScope.From(v).ToString()));
    }
}
