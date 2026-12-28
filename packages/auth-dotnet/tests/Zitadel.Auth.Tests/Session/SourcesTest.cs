using System.Text.Json.Nodes;

namespace Zitadel.Auth.Tests;

public class SourcesTest
{
    private static readonly ZitadelLifetime Lifetime = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));

    private static HttpRequestMessage Cookie(string value)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, "https://app.example.com/");
        request.Headers.TryAddWithoutValidation("cookie", value);
        return request;
    }

    [Fact]
    public async Task CookieVectors()
    {
        var file = Vectors.Load("cookie");
        var payload = file["payloads"]!.AsArray().Single(p => p!["name"].Text() == "session")!;
        var source = new ZitadelCookieSession(new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]), Lifetime,
            Vectors.Clock(payload["now"]!.GetValue<long>()));
        var session = await source.LoadAsync(Cookie($"__Host-zitadel-session={payload["sealed"].Text()}"));
        Assert.Equal("ada", session!.UserId.Value);
        Assert.Equal("acme", session.Team?.Value);
        Assert.Equal("access-1", session.AccessToken().Reveal());
        Assert.Equal("refresh-1", session.ResourceTokens[ZitadelResourceUrl.From("https://api.example.com")].RefreshToken!.Reveal());
    }

    [Fact]
    public async Task CookieVectorPayloadsAndChunks()
    {
        var file = Vectors.Load("cookie");
        var sealer = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]);
        foreach (var one in file["payloads"]!.AsArray())
        {
            var plain = sealer.Open(one!["purpose"].Text(), one["sealed"].Text());
            Assert.True(JsonNode.DeepEquals(one["json"], JsonNode.Parse(plain!)), one["name"].Text());
        }
        var size = file["chunkSize"]!.GetValue<int>();
        var clock = new ZitadelFixedClock();
        var source = new ZitadelCookieSession(sealer, Lifetime, clock);
        ZitadelUserSession Large(int length) => ZitadelFakes.User(clock) with
        {
            Claims = new ZitadelClaims(new JsonObject { ["large"] = new string('x', length) }.Element()),
        };
        var cookies = await source.SaveAsync(Large(2 * size));
        Assert.True(cookies.Count >= 3);
        Assert.StartsWith("__Host-zitadel-session.1=", cookies[0]);
        Assert.Equal(size, cookies[0].Split(';')[0].Split('=')[1].Length);
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(() => source.SaveAsync(Large(size * file["maxChunks"]!.GetValue<int>())));
        Assert.Equal("session_too_large", error.Code);
        Ran.All("cookie", "payloads");
    }

    [Fact]
    public void ResourceVectorSession()
    {
        var file = Vectors.Load("resources");
        var one = file["payloads"]!.AsArray().First(p => p!["purpose"].Text() == "session")!;
        var plain = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]).Open("session", one["sealed"].Text())!;
        var session = ZitadelUserSession.Decode(plain, new ZitadelFixedClock())!;
        Assert.True(JsonNode.DeepEquals(one["json"]!["resources"], JsonNode.Parse(session.Encode())!["resources"]));
        Ran.All("resources", "payloads");
    }

    private static ZitadelHostedSession Hosted(string project, ZitadelServices services) =>
        new(ZitadelProjectId.From(project), ZitadelSecret.From("x"), services);

    [Fact]
    public async Task ProbeVectors()
    {
        foreach (var one in Vectors.List("hosted", "probe"))
        {
            var (status, body) = (one!["status"]!.GetValue<int>(), one["body"]);
            var services = new ZitadelServices(new Stub(_ => Task.FromResult(Stub.Json(body is JsonValue v && v.TryGetValue(out string? s) ? s : body?.ToJsonString() ?? "", status))));
            var hosted = Hosted("abc", services).ForServer("https://zitadel.example.com", false);
            var own = hosted.CookieNames(null).Own;
            string got;
            try
            {
                var opened = await hosted.ProbeAsync(Cookie($"{own}=tok"));
                got = opened.Session?.UserId.Value == "ada" ? "live"
                    : opened.Cookies.FirstOrDefault()?.StartsWith($"{own}=; Path=/; Max-Age=0", StringComparison.Ordinal) == true ? "refused" : "anonymous";
            }
            catch (ZitadelAuthException error) when (error.Code == "server_unavailable") { got = "undecided"; }
            Assert.True(one["verdict"].Text() == got, $"{one["name"]}: {got}");
        }
        Ran.All("hosted", "probe");
    }

    [Fact]
    public void CookieNameVectors()
    {
        foreach (var one in Vectors.List("hosted", "cookieNames"))
        {
            var hosted = Hosted(one!["project"].Text(), new ZitadelServices())
                .ForServer("https://zitadel.example.com", !one["secure"]!.GetValue<bool>());
            Assert.Equal((one["name"].Text(), one["shared"].Text()), hosted.CookieNames(null));
        }
        Ran.All("hosted", "cookieNames");
    }
}
