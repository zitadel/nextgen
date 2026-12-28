using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.Http;
using Microsoft.Extensions.Logging;

namespace Zitadel.Auth.Spec;

// The session server of the next generation is not in the mock server, so a small server stands for it.
public class HostedSessionSpec
{
    private static async Task<ZitadelUserSession?> LoadAsync(string answer)
    {
        var builder = WebApplication.CreateBuilder();
        builder.Logging.ClearProviders();
        builder.WebHost.UseUrls("http://127.0.0.1:0");
        await using var server = builder.Build();
        server.Run(context =>
        {
            context.Response.ContentType = "application/json";
            return context.Response.WriteAsync(answer);
        });
        await server.StartAsync();
        var hosted = new ZitadelHostedSession(ZitadelProjectId.From("p1"), ZitadelSecret.From(App.Seal), new ZitadelServices())
            .ForServer(server.Urls.First(), insecure: true);
        using var request = new HttpRequestMessage(HttpMethod.Get, "http://app.example.com/");
        request.Headers.TryAddWithoutValidation("cookie", "zitadel_session_p1=token");
        try { return await hosted.LoadAsync(request); }
        catch (ZitadelAuthException) { return null; }
    }

    [Fact]
    public async Task ASessionThatTheServerHoldsIsRead() =>
        Assert.Equal("ada", (await LoadAsync("""{"session_id":"s1","project_id":"p1","user_id":"ada"}"""))?.UserId.Value);

    [Fact]
    public async Task ASessionOfAnotherProjectIsRefused() =>
        Assert.Null(await LoadAsync("""{"session_id":"s1","project_id":"p2","user_id":"ada"}"""));
}
