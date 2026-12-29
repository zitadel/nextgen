using System.Text.Json;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class BackChannelLogoutSpec
{
    /// <summary>Asks the mock server for a logout message about the user.</summary>
    private static async Task<string> LogoutTokenAsync()
    {
        using var client = new HttpClient();
        var response = await client.PostAsync($"{MockServer.Address}/zitadel/token", new FormUrlEncodedContent(new Dictionary<string, string>
        {
            ["grant_type"] = "client_credentials",
            ["scope"] = "logout",
            ["client_id"] = "test-client",
            ["client_secret"] = "test-client-secret",
        }));
        using var answer = JsonDocument.Parse(await response.Content.ReadAsStringAsync());
        return answer.RootElement.GetProperty("access_token").GetString()!;
    }

    private static Task<App> Receiving() => App.StartAsync(options: new() { SessionSource = App.Stored() }, map: Protect);

    private static async Task<HttpStatusCode> DeliverAsync(App app, string message)
    {
        using var client = new HttpClient();
        var response = await client.PostAsync(app.Url + "/auth/backchannel-logout",
            new FormUrlEncodedContent(new Dictionary<string, string> { ["logout_token"] = message }));
        return response.StatusCode;
    }

    [Fact]
    public async Task RefusesAMessageThatWasChanged()
    {
        await using var app = await Receiving();
        Assert.Equal(HttpStatusCode.BadRequest, await DeliverAsync(app, await LogoutTokenAsync() + "x"));
    }

    [Fact]
    public async Task RefusesAnAccessTokenAsAMessage()
    {
        await using var app = await Receiving();
        Assert.Equal(HttpStatusCode.BadRequest, await DeliverAsync(app, (await ServiceToken(app)).Reveal()));
    }

    [Fact]
    public async Task RefusesAMessageThatWasReceivedBefore()
    {
        await using var app = await Receiving();
        var message = await LogoutTokenAsync();
        Assert.Equal(HttpStatusCode.OK, await DeliverAsync(app, message));
        Assert.Equal(HttpStatusCode.BadRequest, await DeliverAsync(app, message));
    }

    [Fact]
    public async Task EndsTheStoredSession()
    {
        await using var app = await Receiving();
        Assert.Equal("ada", (await app.GetAsync("/orders")).Body);
        Assert.Equal(HttpStatusCode.OK, await DeliverAsync(app, await LogoutTokenAsync()));
        Assert.Equal(HttpStatusCode.Found, (await app.GetAsync("/orders", app.Stay)).Response.StatusCode);
    }

    [Fact]
    public async Task IsNotServedWhenSessionsCannotBeFoundByUser()
    {
        await using var app = await App.StartAsync();
        Assert.Equal(HttpStatusCode.NotFound, await DeliverAsync(app, await LogoutTokenAsync()));
    }
}
