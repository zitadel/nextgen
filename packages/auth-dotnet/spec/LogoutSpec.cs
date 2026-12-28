using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class LogoutSpec
{
    [Fact]
    public async Task LogoutEndsTheSessionInTheApplicationAndAtTheServer()
    {
        await using var app = await App.StartAsync(map: Protect);
        await app.GetAsync("/orders");
        var response = await app.Stay.PostAsync(app.Url + "/auth/logout", new FormUrlEncodedContent(new Dictionary<string, string>()));
        Assert.True(response.Headers.Location is not null, $"{response.StatusCode} {await response.Content.ReadAsStringAsync()}");
        Assert.StartsWith($"{MockServer.Address}/zitadel/endsession?", response.Headers.Location?.OriginalString);
        Assert.Equal(HttpStatusCode.Found, (await app.GetAsync("/orders", app.Stay)).Response.StatusCode);
    }

    [Fact]
    public async Task ALogoutByALinkOrAStrangeReturnIsRefused()
    {
        await using var app = await App.StartAsync(map: Protect);
        await app.GetAsync("/orders");
        foreach (var path in new[] { "/auth/logout", "/auth/logout/callback?state=unknown" })
            Assert.True((int)(await app.SendAsync(HttpMethod.Get, path, app.Cookies())).StatusCode >= 400, path);
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
    }
}
