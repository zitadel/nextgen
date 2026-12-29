using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Zitadel.Auth.AspNetCore;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class GuardSpec
{
    private static async Task<HttpStatusCode> Bearer(App app, string path, string token)
    {
        using var client = new HttpClient();
        using var request = new HttpRequestMessage(HttpMethod.Get, app.Url + path);
        request.Headers.TryAddWithoutValidation("authorization", $"Bearer {token}");
        return (await client.SendAsync(request)).StatusCode;
    }

    [Fact]
    public async Task RefusesAServiceWhereOnlyUsersMayCall()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/users", () => Results.NoContent()).RequireZitadel(auth.Resource(ZitadelResourceUrl.From(App.Api),
                verifier: new ZitadelRemoteVerifier(auth.TokenClient, auth.Dialect)).Guard()));
        Assert.Equal(HttpStatusCode.Forbidden, await Bearer(app, "/users", (await ServiceToken(app)).Reveal()));
    }

    [Fact]
    public async Task NamesTheScopeThatIsMissing()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/api", () => Results.NoContent()).RequireZitadel(auth.Resource(ZitadelResourceUrl.From(App.Api),
                callers: [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service], scopes: [ZitadelScope.From("orders:write")]).Guard()));
        using var request = new HttpRequestMessage(HttpMethod.Get, app.Url + "/api");
        request.Headers.TryAddWithoutValidation("authorization", $"Bearer {(await ServiceToken(app)).Reveal()}");
        using var response = await new HttpClient().SendAsync(request);
        Assert.Equal(HttpStatusCode.Forbidden, response.StatusCode);
        Assert.Contains("scope=\"orders:write\"", string.Join(",", response.Headers.GetValues("www-authenticate")));
    }

    [Fact]
    public async Task StartsNoLoginAtAnApiGuard()
    {
        await using var app = await App.StartAsync(map: (web, auth, _) =>
            web.MapGet("/api", () => Results.NoContent()).RequireZitadel(auth.Resource(ZitadelResourceUrl.From(App.Api)).Guard()));
        var response = await app.SendAsync(HttpMethod.Get, "/api");
        Assert.Null(response.Headers.Location);
        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
    }

    [Fact]
    public async Task AcceptsTheTokenOfTheLoginAndRefusesOthers()
    {
        var cases = new (string Name, bool Introspect, ZitadelPrincipalKind[]? Callers, string? Role)[]
        {
            ("local", false, null, null),
            // The mock answers introspection without the claims of the login, so its user counts as a service there.
            ("introspection", true, [ZitadelPrincipalKind.Service], null),
            ("role", false, null, "admin"),
            ("missing-role", false, null, "owner"),
        };
        await using var app = await App.StartAsync(map: (web, auth, url) =>
        {
            Protect(web, auth, url);
            foreach (var one in cases)
            {
                var resource = auth.Resource(ZitadelResourceUrl.From(App.Api),
                    verifier: one.Introspect ? new ZitadelRemoteVerifier(auth.TokenClient, auth.Dialect) : null,
                    callers: one.Callers, roles: one.Role is null ? null : [ZitadelRole.From(one.Role)]);
                web.MapGet($"/api/{one.Name}", () => Results.NoContent()).RequireZitadel(resource.Guard());
            }
        });
        var token = Token((await app.GetAsync("/orders")).Response);
        using var client = new HttpClient();
        async Task<HttpStatusCode> Call(string name, string? sent)
        {
            using var request = new HttpRequestMessage(HttpMethod.Get, $"{app.Url}/api/{name}");
            if (sent is not null) request.Headers.TryAddWithoutValidation("authorization", $"Bearer {sent}");
            return (await client.SendAsync(request)).StatusCode;
        }
        Assert.Equal(HttpStatusCode.NoContent, await Call("local", token));
        Assert.Equal(HttpStatusCode.NoContent, await Call("introspection", token));
        Assert.Equal(HttpStatusCode.NoContent, await Call("role", token));
        Assert.Equal(HttpStatusCode.Forbidden, await Call("missing-role", token));
        Assert.Equal(HttpStatusCode.Unauthorized, await Call("local", token + "x"));
        Assert.Equal(HttpStatusCode.Unauthorized, await Call("local", null));
    }
}
