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

    private sealed class Reads
    {
        public List<string> Calls = [];
        public int Status = 200;
        public ZitadelMe Me = null!;

        public static async Task<Reads> StartAsync()
        {
            var reads = new Reads();
            var services = new ZitadelServices(new Stub(r =>
            {
                reads.Calls.Add(r.RequestUri!.PathAndQuery);
                return Task.FromResult(Stub.Json("""{"session_id":"s","project_id":"abc","user_id":"ada","user":{}}""", reads.Status));
            }));
            var hosted = new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("x"), services).ForServer("https://zitadel.example.com", false);
            reads.Me = hosted.Me((await hosted.ProbeAsync(Support.Get("/", ("cookie", "__Host-zitadel_session_abc=tok")))).Session)!;
            reads.Calls.Clear();
            return reads;
        }
    }

    [Fact]
    public async Task MeSendsTheQueryAndTheNamedProject()
    {
        var reads = await Reads.StartAsync();
        await reads.Me.SessionsAsync(new Dictionary<string, string> { ["limit"] = "2", ["project_id"] = "other" }, TestContext.Current.CancellationToken);
        Assert.Equal("/api/v1/projects/other/users/me/sessions?limit=2", reads.Calls[0]);
    }

    [Fact]
    public async Task MeFailsWhenTheServerRefuses()
    {
        foreach (var (status, code) in new[] { (401, "server_refused"), (502, "server_unavailable") })
        {
            var reads = await Reads.StartAsync();
            reads.Status = status;
            await Support.CodeAsync(code, () => reads.Me.ProfileAsync());
        }
    }

    [Fact]
    public void MeNeedsASession() => Assert.Null(new ZitadelHostedSession(ZitadelProjectId.From("abc"), ZitadelSecret.From("x"), new ZitadelServices()).Me(null));
}
