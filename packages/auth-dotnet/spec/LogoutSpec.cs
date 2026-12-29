using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class LogoutSpec
{
    [Fact]
    public async Task EndsTheSessionInTheApplicationAndAtTheServer()
    {
        await using var app = await App.StartAsync(map: Protect);
        await app.GetAsync("/orders");
        var response = await app.Stay.PostAsync(app.Url + "/auth/logout", new FormUrlEncodedContent(new Dictionary<string, string>()));
        Assert.StartsWith($"{MockServer.Address}/zitadel/endsession?", response.Headers.Location?.OriginalString);
        Assert.Equal(HttpStatusCode.Found, (await app.GetAsync("/orders", app.Stay)).Response.StatusCode);
    }

    [Fact]
    public async Task RefusesALogoutByALink()
    {
        await using var app = await App.StartAsync(map: Protect);
        await app.GetAsync("/orders");
        Assert.True((int)(await app.SendAsync(HttpMethod.Get, "/auth/logout", app.Cookies())).StatusCode >= 400);
        var (response, body) = await app.GetAsync("/orders");
        Assert.Equal((HttpStatusCode.OK, "ada"), (response.StatusCode, body));
    }

    [Fact]
    public async Task RefusesAnAnswerThatNoLogoutOfTheBrowserStarted()
    {
        await using var app = await App.StartAsync(map: Protect);
        Assert.True((int)(await app.SendAsync(HttpMethod.Get, "/auth/logout/callback?state=unknown")).StatusCode >= 400);
    }
}
