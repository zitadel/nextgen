using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class QuestionTest
{
    private const string Url = "https://mcp.example.com/mcp";

    public static TheoryData<ZitadelUrlQuestion> BadQuestions => new()
    {
        new ZitadelUrlQuestion("https://evil.example/x", "Connect first."),
        new ZitadelUrlQuestion("//evil.example/x", "Connect first."),
        new ZitadelUrlQuestion("/connect/google", ""),
        new ZitadelUrlQuestion("/connect/google", "Connect first.", 3601),
    };

    private static ZitadelToolContext ConnectContext(ZitadelFakeIssuer issuer, ZitadelAuth auth, bool opensLinks = true) =>
        new(ZitadelFakes.User(issuer.Clock).Principal(auth.Dialect), "connect", new JsonObject(), opensLinks);

    [Fact]
    public async Task AsksWithALinkAndTakesTheAnswerOfThatUserOnce()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var questions = new UrlQuestions(auth, Url);
        var context = ConnectContext(issuer, auth);
        var question = new ZitadelUrlQuestion("/connect/google", "Connect first.");
        var asked = await questions.AskAsync(context, question, TestContext.Current.CancellationToken);
        var link = asked.Result!["inputRequests"]!["url"]!["params"]!["url"]!.GetValue<string>();
        Assert.StartsWith("https://mcp.example.com/connect/google?question=", link, StringComparison.Ordinal);
        var request = await ZitadelFakeUser.Named("user-1").RequestAsync(HttpMethod.Get, new Uri(link).AbsolutePath, issuer.Clock);
        request.RequestUri = new Uri(link);
        await (await questions.AnswerAsync(request, TestContext.Current.CancellationToken)).CompleteAsync(TestContext.Current.CancellationToken);
        Assert.True((await questions.AskAsync(context, question, TestContext.Current.CancellationToken)).Answered);
        Assert.False((await questions.AskAsync(context, question, TestContext.Current.CancellationToken)).Answered);
    }

    [Fact]
    public async Task RefusesAnotherUserAChangedLinkAndAnOldQuestion()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var questions = new UrlQuestions(auth, Url);
        var context = ConnectContext(issuer, auth);
        var question = new ZitadelUrlQuestion("/connect/google", "Connect first.");
        var link = (await questions.AskAsync(context, question, TestContext.Current.CancellationToken))
            .Result!["inputRequests"]!["url"]!["params"]!["url"]!.GetValue<string>();
        async Task<ZitadelUrlAnswer> Open(string address, string user)
        {
            var request = await ZitadelFakeUser.Named(user).RequestAsync(HttpMethod.Get, new Uri(address).AbsolutePath, issuer.Clock);
            request.RequestUri = new Uri(address);
            return await questions.AnswerAsync(request, TestContext.Current.CancellationToken);
        }
        await Support.CodeAsync("permission_missing", () => Open(link, "eve"));
        await Support.CodeAsync("callback_invalid", () => Open(link + "x", "user-1"));
        issuer.Clock.Advance(TimeSpan.FromSeconds(601));
        await Support.CodeAsync("callback_invalid", () => Open(link, "user-1"));
    }

    [Fact]
    public async Task KeepsTheAnswerOfOneIssuerFromAnsweringTheOther()
    {
        var issuer = new ZitadelFakeIssuer();
        var cache = new ZitadelMemoryCache();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options() with { Cache = cache });
        var other = new ZitadelAuth(issuer.Config() with { Issuer = "https://other.example.com" }, issuer.Options() with { Cache = cache });
        var context = ConnectContext(issuer, auth);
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

    [Fact]
    public async Task GivesTheLinkAsTextToAClientThatCannotOpenOne()
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        var question = new ZitadelUrlQuestion("/connect/google", "Connect first.");
        var text = (await new UrlQuestions(auth, Url).AskAsync(ConnectContext(issuer, auth, opensLinks: false), question, TestContext.Current.CancellationToken)).Result!;
        Assert.True(text["isError"]!.GetValue<bool>());
        Assert.Contains("/connect/google?question=", text["content"]![0]!["text"]!.GetValue<string>(), StringComparison.Ordinal);
    }

    [Theory]
    [MemberData(nameof(BadQuestions))]
    public async Task RefusesTheQuestion(ZitadelUrlQuestion bad)
    {
        var issuer = new ZitadelFakeIssuer();
        var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
        await Support.CodeAsync("config_invalid", () => new UrlQuestions(auth, Url).AskAsync(ConnectContext(issuer, auth), bad, TestContext.Current.CancellationToken));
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

        [Fact]
        public void OffersTheConsentPageOfTheLoginServerAsALink()
        {
            var state = Questions().AskConsent(Context(), Refusal(Login + "/consent?r=1"), Listed);
            var url = state.Result!["inputRequests"]!["url"]!["params"]!;
            Assert.Equal("url", url["mode"]!.GetValue<string>());
            Assert.Equal(Login + "/consent?r=1", url["url"]!.GetValue<string>());
        }

        [Fact]
        public void OffersALinkOnAListedConsentOrigin()
        {
            var state = Questions().AskConsent(Context(), Refusal("https://consent.example.com/page"), ["https://consent.example.com"]);
            Assert.Equal("https://consent.example.com/page", state.Result!["inputRequests"]!["url"]!["params"]!["url"]!.GetValue<string>());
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

        [Theory]
        [InlineData("https://other.example.com/consent")]
        [InlineData("http://consent.example.com/page")]
        [InlineData("https://user:pass@consent.example.com/page")]
        public void RefusesTheLink(string url)
        {
            var state = Questions().AskConsent(Context(), Refusal(url), ["https://consent.example.com"]);
            Assert.True(state.Result!["isError"]!.GetValue<bool>());
            Assert.DoesNotContain("example.com", state.Result!.ToJsonString(), StringComparison.Ordinal);
        }

        [Fact]
        public void GivesTheTextWithoutALinkToAClientThatCannotOpenOne()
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
