using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class QuestionTest
{
    private const string Url = "https://mcp.example.com/mcp";

    [Fact]
    public async Task AskURL()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var questions = new UrlQuestions(auth, Url);
        var principal = ZitadelFakes.User(issuer.Clock).Principal(auth.Dialect);
        var context = new ZitadelToolContext(principal, "connect", new JsonObject(), true);
        var question = new ZitadelUrlQuestion("/connect/google", "Connect first.");
        Task<ZitadelUrlQuestionState> Ask(ZitadelToolContext? with = null, ZitadelUrlQuestion? what = null) =>
            questions.AskAsync(with ?? context, what ?? question, TestContext.Current.CancellationToken);
        async Task<string> Link() => (await Ask()).Result!["inputRequests"]!["url"]!["params"]!["url"]!.GetValue<string>();
        async Task<ZitadelUrlAnswer> Open(string address, string user)
        {
            var request = await ZitadelFakeUser.Named(user).RequestAsync(HttpMethod.Get, new Uri(address).AbsolutePath, issuer.Clock);
            request.RequestUri = new Uri(address);
            return await questions.AnswerAsync(request, TestContext.Current.CancellationToken);
        }

        var link = await Link();
        Assert.StartsWith("https://mcp.example.com/connect/google?question=", link, StringComparison.Ordinal);
        await (await Open(link, "user-1")).CompleteAsync(TestContext.Current.CancellationToken);
        Assert.True((await Ask()).Answered);
        Assert.False((await Ask()).Answered);
        link = await Link();
        await Support.CodeAsync("permission_missing", () => Open(link, "eve"));
        await Support.CodeAsync("callback_invalid", () => Open(link + "x", "user-1"));
        issuer.Clock.Advance(TimeSpan.FromSeconds(601));
        await Support.CodeAsync("callback_invalid", () => Open(link, "user-1"));
        var text = (await Ask(context with { OpensLinks = false })).Result!;
        Assert.True(text["isError"]!.GetValue<bool>());
        Assert.Contains("/connect/google?question=", text["content"]![0]!["text"]!.GetValue<string>(), StringComparison.Ordinal);
        foreach (var bad in new[]
        {
            question with { Path = "https://evil.example/x" }, question with { Path = "//evil.example/x" },
            question with { Message = "" }, question with { TtlSeconds = 3601 },
        })
            await Support.CodeAsync("config_invalid", () => Ask(what: bad));
    }

    [Fact]
    public async Task TheSameQuestionUnderTwoIssuersHasTwoKeys()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var other = new ZitadelAuth(issuer.Config() with { Issuer = "https://other.example.com" }, issuer.Options());
        var principal = ZitadelFakes.User(issuer.Clock).Principal(auth.Dialect);
        var context = new ZitadelToolContext(principal, "connect", new JsonObject(), true);
        var question = new ZitadelUrlQuestion("/connect/google", "Connect first.");
        var first = await new UrlQuestions(auth, Url).AskAsync(context, question, TestContext.Current.CancellationToken);
        var second = await new UrlQuestions(other, Url).AskAsync(context, question, TestContext.Current.CancellationToken);
        Assert.NotEqual(first.Result!["requestState"]!.GetValue<string>(), second.Result!["requestState"]!.GetValue<string>());
    }

    [Fact]
    public async Task AnAnswerUnderOneIssuerDoesNotAnswerTheOther()
    {
        var issuer = new ZitadelFakeIssuer();
        var cache = new ZitadelMemoryCache();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Cache = cache });
        var other = new ZitadelAuth(issuer.Config() with { Issuer = "https://other.example.com" }, issuer.Options() with { Cache = cache });
        var principal = ZitadelFakes.User(issuer.Clock).Principal(auth.Dialect);
        var context = new ZitadelToolContext(principal, "connect", new JsonObject(), true);
        var question = new ZitadelUrlQuestion("/connect/google", "Connect first.");
        var first = new UrlQuestions(auth, Url);
        var second = new UrlQuestions(other, Url);
        var link = (await first.AskAsync(context, question, TestContext.Current.CancellationToken))
            .Result!["inputRequests"]!["url"]!["params"]!["url"]!.GetValue<string>();
        var request = await ZitadelFakeUser.Named("user-1").RequestAsync(HttpMethod.Get, new Uri(link).AbsolutePath, issuer.Clock);
        request.RequestUri = new Uri(link);
        await (await first.AnswerAsync(request, TestContext.Current.CancellationToken)).CompleteAsync(TestContext.Current.CancellationToken);
        Assert.True((await first.AskAsync(context, question, TestContext.Current.CancellationToken)).Answered);
        Assert.False((await second.AskAsync(context, question, TestContext.Current.CancellationToken)).Answered);
    }

    public class AConsentLinkNeedsAnAllowedOrigin
    {
        private const string Login = "https://issuer.example.com";
        private static readonly string[] Listed = ["https://consent.example.net"];

        private static ZitadelAuthException Refusal(string url, string? cause = null) =>
            new(ZitadelErrorCode.LoginRefused, consentUrl: new Uri(url), consentCause: cause);

        private static ZitadelToolContext Context(bool opensLinks = true) => new(null, "connect", null, opensLinks);

        private static UrlQuestions Questions()
        {
            var issuer = new ZitadelFakeIssuer();
            return new(new ZitadelAuth(issuer.Config(), issuer.Options()), Url);
        }

        [Theory]
        [InlineData(Login + "/consent?id=1", true)]
        [InlineData("https://consent.example.net/grant", true)]
        [InlineData("https://evil.example/grant", false)]
        [InlineData("http://issuer.example.com/consent", false)]
        [InlineData("https://user:pw@issuer.example.com/consent", false)]
        public void OffersOnlyAnAllowedLink(string url, bool offered)
        {
            var state = Questions().AskConsent(Context(), Refusal(url), Listed);
            if (offered) Assert.Equal(url, state.Result!["inputRequests"]!["url"]!["params"]!["url"]!.GetValue<string>());
            else
            {
                Assert.True(state.Result!["isError"]!.GetValue<bool>());
                Assert.DoesNotContain(url, state.Result!.ToJsonString(), StringComparison.Ordinal);
            }
        }

        [Fact]
        public void AClientWithoutUrlModeGetsAnErrorWithoutTheLink()
        {
            var state = Questions().AskConsent(Context(opensLinks: false), Refusal(Login + "/consent", "terms"), Listed);
            Assert.True(state.Result!["isError"]!.GetValue<bool>());
            Assert.DoesNotContain("https://", state.Result!.ToJsonString(), StringComparison.Ordinal);
        }

        [Fact]
        public void TheCauseIsTheMessageOfTheElicitation()
        {
            var state = Questions().AskConsent(Context(), Refusal(Login + "/consent", "terms"), Listed);
            Assert.Equal("terms", state.Result!["inputRequests"]!["url"]!["params"]!["message"]!.GetValue<string>());
        }
    }
}
