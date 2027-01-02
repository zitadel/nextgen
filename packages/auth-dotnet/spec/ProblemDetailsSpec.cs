using Microsoft.AspNetCore.Builder;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class ProblemDetailsSpec
{
    private static Task<App> Api(bool problemDetails) => App.StartAsync(map: (web, auth, _) => web.MapGet("/api", Whoami)
        .RequireZitadel(auth.Resource(ZitadelResourceUrl.From(App.Api), problemDetails: problemDetails).Guard()));

    [Fact]
    public async Task IsAProblemDocumentWhenTheApiAsksForIt()
    {
        await using var app = await Api(true);
        var (response, _) = await app.GetAsync("/api");
        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
        Assert.Equal("application/problem+json", response.Content.Headers.ContentType?.ToString());
    }

    [Fact]
    public async Task ARefusalHasNoBodyWithoutTheOption()
    {
        await using var app = await Api(false);
        var (response, body) = await app.GetAsync("/api");
        Assert.Equal((HttpStatusCode.Unauthorized, ""), (response.StatusCode, body));
    }
}
