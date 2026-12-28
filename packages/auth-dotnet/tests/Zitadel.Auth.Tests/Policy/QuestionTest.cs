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
}
