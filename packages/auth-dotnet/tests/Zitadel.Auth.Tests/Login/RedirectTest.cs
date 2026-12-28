using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class RedirectTest
{
    [Fact]
    public void ReturnToVectors()
    {
        var file = Vectors.Load("return_to");
        var origin = file["origin"].Text();
        foreach (var (at, one) in file["safe"]!.AsArray().Index())
        {
            var result = ZitadelReturnTo.Resolve(one!["value"].Text(), origin, "/fallback");
            Assert.Equal(one["path"].Text(), new Uri(new Uri(origin), result).AbsolutePath);
            Ran.Case("return_to", "safe", at);
        }
        foreach (var (at, value) in file["refused"].Texts().Index())
        {
            Assert.Equal("/fallback", ZitadelReturnTo.Resolve(value, origin, "/fallback"));
            Ran.Case("return_to", "refused", at);
        }
    }

    private static IReadOnlyList<LoginAttempt> Read(string secret, JsonNode payload)
    {
        var cookie = new AttemptCookie(new ZitadelSealer([ZitadelSecret.From(secret)]), Vectors.Clock(payload["now"]!.GetValue<long>()), secure: false);
        var request = new HttpRequestMessage(HttpMethod.Get, "http://localhost/auth/callback");
        request.Headers.TryAddWithoutValidation("cookie", $"zitadel-attempt={payload["sealed"].Text()}");
        return cookie.Read(request);
    }

    [Fact]
    public void AttemptVectors()
    {
        var file = Vectors.Load("cookie");
        var list = Read(file["secret"].Text(), file["payloads"]!.AsArray().Single(p => p!["name"].Text() == "login attempts")!);
        var attempt = Assert.Single(list);
        Assert.Equal("state-1", attempt.State);
        Assert.Equal("verifier-1", attempt.Verifier);
        Assert.True(attempt.Assurance!.Mfa);
        Assert.Equal(300, attempt.Assurance.MaxAgeSeconds);
        Assert.Equal(["mfa"], attempt.Assurance.Acr!);
    }

    [Fact]
    public void ResourceVectorAttempt()
    {
        var file = Vectors.Load("resources");
        var attempt = Assert.Single(Read(file["secret"].Text(), file["payloads"]!.AsArray()[1]!));
        Assert.Equal(2, attempt.Resources!.Count);
        Assert.Equal("287456", attempt.Projects!["https://payroll.example.com"]);
        Ran.Case("resources", "payloads", 1);
    }

    [Fact]
    public void LoginPageVectors()
    {
        const string app = "https://app.example.com";
        foreach (var (at, one) in Vectors.List("hosted", "loginRedirects").Index())
        {
            var page = LoginPages.Url(one!["loginPath"].Text(), new Uri(new Uri(app), one["request"].Text()), ConfigTest.Options(one["options"]!));
            Assert.StartsWith("/", page);
            var parsed = new Uri(new Uri(app), page);
            Assert.Equal(one["path"].Text(), parsed.AbsolutePath);
            Assert.Equal(one["query"]!.AsObject().Select(p => (p.Key, p.Value.Text())).Order(),
                Query.Parse(parsed.Query).Select(p => (p.Key, p.Value)).Order());
            Ran.Case("hosted", "loginRedirects", at);
        }
    }

    [Fact]
    public void PendingSignInVectors()
    {
        var file = Vectors.Load("hosted")["pendingSignIn"]!;
        foreach (var (at, query) in file["pending"].Texts().Index())
        {
            Assert.True(LoginPages.Pending(new Uri($"https://app.example.com/?{query}")), query);
            Ran.Case("hosted", "pendingSignIn.pending", at);
        }
        foreach (var (at, query) in file["none"].Texts().Index())
        {
            Assert.False(LoginPages.Pending(new Uri($"https://app.example.com/?{query}")), query);
            Ran.Case("hosted", "pendingSignIn.none", at);
        }
    }

    [Fact]
    public void ParseReturnTo()
    {
        string To(string? value) => ZitadelReturnTo.Resolve(value, "https://app.example.com/auth/callback", "/d");
        foreach (var value in new[] { "/orders?a=1#b", "/" }) Assert.Equal(value, To(value));
        foreach (var value in new[]
        {
            null, "https://evil.example", "//evil.example", "/\\evil.com", "\\\\evil.com", "/%5Cevil.com", "/a\tb", "/a\nb", "orders",
            "http://app.example.com/a", "/%2F%2Fevil", "javascript:alert(1)", "/a\n", " /a", "", "https://u@app.example.com/a", "https://app.example.com//evil",
        })
            Assert.True(To(value) == "/d", value);
        Assert.Equal("/a", To("https://app.example.com/a"));
    }

    [Fact]
    public void AttemptCookie()
    {
        var sealer = new ZitadelSealer([ZitadelSecret.From(new string('a', 32))]);
        var clock = new ZitadelFixedClock();
        var attempts = new AttemptCookie(sealer, clock);
        var attempt = new LoginAttempt { State = "s", Nonce = "n", Verifier = "v", ReturnTo = "/", CreatedAt = clock.Now().ToUnixTimeSeconds() };
        HttpRequestMessage Of(string header) => Support.Get("/auth/callback", ("cookie", header.Split(';')[0]));
        var header = attempts.Write([attempt with { Assurance = new(true, 2, ["x"]) }]);
        var pair = header.Split(';')[0];
        Assert.Contains("\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":2,\"acrValues\":[\"x\"]}",
            sealer.Open("attempt", pair[(pair.IndexOf('=') + 1)..]), StringComparison.Ordinal);
        foreach (var (wire, mfa) in new[] { ("{}", false), ("""{"mfa":true,"maxAgeSeconds":3,"acrValues":["x"]}""", true) })
        {
            var value = sealer.Seal("attempt", $$"""[{"state":"s","nonce":"n","verifier":"v","return_to":"/","created_at":{{attempt.CreatedAt}},"assurance":{{wire}}}]""");
            var found = attempts.Read(Of($"__Host-zitadel-attempt={value}")).Single().Assurance;
            if (mfa) Assert.Equal((true, 3, "x"), (found!.Mfa, found.MaxAgeSeconds, found.Acr!.Single()));
            else Assert.Null(found);
        }
        Assert.StartsWith("__Host-zitadel-attempt=", header, StringComparison.Ordinal);
        Assert.Contains("Secure", header, StringComparison.Ordinal);
        Assert.Contains("HttpOnly", header, StringComparison.Ordinal);
        var many = "abcdefg".Select(state => attempt with { State = state.ToString() }).ToList();
        Assert.Equal(["c", "d", "e", "f", "g"], attempts.Read(Of(attempts.Write(many))).Select(a => a.State));
        var request = Of(attempts.Write([attempt]));
        clock.Advance(TimeSpan.FromMinutes(11));
        Assert.Empty(attempts.Read(request));
        Assert.Contains("Max-Age=0", attempts.Write([]), StringComparison.Ordinal);
    }
}
