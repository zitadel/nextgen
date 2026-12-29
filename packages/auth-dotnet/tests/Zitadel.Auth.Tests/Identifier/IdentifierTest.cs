namespace Zitadel.Auth.Tests;

public class IdentifierTest
{
    public static TheoryData<string> KeptResourceUrls() => new() { "https://acme.zitadel.cloud", "https://acme.zitadel.cloud/", "http://localhost:8080", "http://127.0.0.1", "http://[::1]:1" };

    public static TheoryData<string, string> WrittenResourceUrls() => new()
    {
        { "https://a.example:443", "https://a.example" },
        { "https://a.example:443/mcp", "https://a.example/mcp" },
        { "HTTPS://A.example:443/Mcp", "HTTPS://A.example/Mcp" },
        { "http://localhost:80/", "http://localhost/" },
        { "http://[::1]:80", "http://[::1]" },
        { "https://a.example:80", "https://a.example:80" },
        { "https://a.example:4430", "https://a.example:4430" },
        { "https://a.example/x:443", "https://a.example/x:443" },
    };

    public static TheoryData<string> InvalidResourceUrls() => new() { "", "acme.zitadel.cloud", "http://example.com", " https://a.example", "https://a.example#f" };

    public static TheoryData<string> UserInfo() => new() { "https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example" };

    [Theory]
    [MemberData(nameof(KeptResourceUrls))]
    public void KeepsTheTextOfEachIssuerAndResourceUrl(string value)
    {
        Assert.Equal(value, ZitadelResourceUrl.From(value).Value);
        Assert.Equal(value, ZitadelIssuer.From(value).Value);
    }

    [Theory]
    [MemberData(nameof(WrittenResourceUrls))]
    public void WritesEachResourceUrlAsItsCanonicalForm(string value, string written) =>
        Assert.Equal(written, ZitadelResourceUrl.From(value).Value);

    [Theory]
    [MemberData(nameof(InvalidResourceUrls))]
    public void RefusesEachInvalidResourceUrl(string value) =>
        Support.Field("resourceUrl", () => ZitadelResourceUrl.From(value));

    [Theory]
    [MemberData(nameof(InvalidResourceUrls))]
    public void RefusesEachInvalidIssuer(string value) =>
        Support.Field("issuer", () => ZitadelIssuer.From(value));

    [Theory]
    [MemberData(nameof(UserInfo))]
    public void RefusesUserInfoInTheIssuerAndTheResourceUrl(string value)
    {
        var issuer = Assert.Throws<ZitadelAuthException>(() => ZitadelIssuer.From(value));
        var resource = Assert.Throws<ZitadelAuthException>(() => ZitadelResourceUrl.From(value));
        Assert.DoesNotContain("s3cret", issuer.ToString() + resource);
    }

    [Fact]
    public void KeepsAnAtSignInThePath()
    {
        Assert.Equal("https://a.example/@x", ZitadelIssuer.From("https://a.example/@x").Value);
        Assert.Equal("https://a.example/@x", ZitadelResourceUrl.From("https://a.example/@x").Value);
    }

    [Fact]
    public void KeepsTheSlashAsAnAudience()
    {
        Assert.Equal("https://api.example.com/", ZitadelAudience.From(ZitadelResourceUrl.From("https://api.example.com/").Value).Value);
    }

    [Fact]
    public void KeepsTheText()
    {
        foreach (var (field, from) in new (string, Func<string, object>)[]
        {
            ("audience", v => ZitadelAudience.From(v)), ("clientId", v => ZitadelClientId.From(v)), ("keyId", v => ZitadelKeyId.From(v)),
            ("projectId", v => ZitadelProjectId.From(v)), ("serverSessionId", v => ZitadelServerSessionId.From(v)),
            ("sessionId", v => ZitadelSessionId.From(v)), ("teamId", v => ZitadelTeamId.From(v)), ("userId", v => ZitadelUserId.From(v)),
            ("idpId", v => ZitadelIdpId.From(v)),
        })
            Assert.Equal("abc/", from("abc/").ToString());
        Assert.Equal("abc/", ZitadelRole.From("abc/").ToString());
        Assert.Equal(ZitadelRole.From("abc/"), ZitadelRole.From("abc/"));
        Assert.NotEqual(ZitadelRole.From("abc/"), ZitadelRole.From("abc"));
        Assert.Equal("abc/", ZitadelScope.From("abc/").ToString());
        Assert.Equal(ZitadelScope.From("abc/"), ZitadelScope.From("abc/"));
        Assert.NotEqual(ZitadelScope.From("abc/"), ZitadelScope.From("abc"));
    }

    [Fact]
    public void WritesBackTheScopesThatItRead() =>
        Assert.Equal(["a", "b"], new[] { "a", "b" }.Select(v => ZitadelScope.From(v).ToString()));

    [Fact]
    public void RefusesAnInvalidValue()
    {
        foreach (var (field, from) in new (string, Func<string, object>)[]
        {
            ("audience", v => ZitadelAudience.From(v)), ("clientId", v => ZitadelClientId.From(v)), ("keyId", v => ZitadelKeyId.From(v)),
            ("projectId", v => ZitadelProjectId.From(v)), ("role", v => ZitadelRole.From(v)), ("serverSessionId", v => ZitadelServerSessionId.From(v)),
            ("sessionId", v => ZitadelSessionId.From(v)), ("teamId", v => ZitadelTeamId.From(v)), ("userId", v => ZitadelUserId.From(v)),
            ("idpId", v => ZitadelIdpId.From(v)), ("scope", v => ZitadelScope.From(v)),
        })
            Support.Field(field, () => from(""));
        Support.Code("config_invalid", () => ZitadelScope.From("a b"));
    }
}
