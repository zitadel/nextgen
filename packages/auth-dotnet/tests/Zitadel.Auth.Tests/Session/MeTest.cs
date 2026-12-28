using System.Text.Json;

namespace Zitadel.Auth.Tests;

public class MeTest
{
    [Fact]
    public async Task MeReadVectors()
    {
        var asked = new List<string>();
        var services = new ZitadelServices(new Stub(r =>
        {
            asked.Add(r.RequestUri!.AbsolutePath);
            return Task.FromResult(Stub.Json("""{"session_id":"s","project_id":"abc","user_id":"ada","user":{}}"""));
        }));
        var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("x"), services)
            .ForServer("https://zitadel.example.com", false);
        var request = new HttpRequestMessage(HttpMethod.Get, "https://app.example.com/");
        request.Headers.TryAddWithoutValidation("cookie", $"{hosted.CookieNames(null).Own}=tok");
        var me = hosted.Me((await hosted.ProbeAsync(request)).Session)!;
        var reads = new Dictionary<string, Func<Task<JsonElement>>>
        {
            ["profile"] = () => me.ProfileAsync(),
            ["userSchema"] = () => me.UserSchemaAsync(),
            ["sessionDetails"] = () => me.SessionDetailsAsync(),
            ["sessions"] = () => me.SessionsAsync(),
            ["passkeys"] = () => me.PasskeysAsync(),
            ["identityLinks"] = () => me.IdentityLinksAsync(),
            ["consents"] = () => me.ConsentsAsync(),
            ["passwordState"] = () => me.PasswordStateAsync(),
            ["accessTokens"] = () => me.AccessTokensAsync(),
            ["teams"] = () => me.TeamsAsync(),
        };
        var want = Vectors.Load("hosted")["meReads"]!.AsObject();
        Assert.Equal(want.Count, reads.Count);
        foreach (var (name, path) in want)
        {
            asked.Clear();
            await reads[name]();
            Assert.Equal(path.Text(), asked.Single());
        }
    }
}
