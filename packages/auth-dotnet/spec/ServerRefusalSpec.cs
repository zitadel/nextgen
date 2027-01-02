using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class ServerRefusalSpec
{
    [Fact]
    public async Task DoesNotLogTheUserIn()
    {
        var faults = new Faults { Refuse = true };
        await using var app = await App.StartAsync(options: new() { Http = faults }, map: Protect);
        var (response, _) = await app.GetAsync("/orders");
        Assert.True((int)response.StatusCode >= 400);
        Assert.DoesNotContain(app.Jar.GetAllCookies().Cast<Cookie>(), cookie => cookie.Name.Contains("session"));
    }

    [Fact]
    public async Task ARefusedCodeIsSentOnce()
    {
        var faults = new Faults();
        await using var app = await App.StartAsync(options: new() { Http = faults }, map: Protect);
        var path = (await app.CallbackAsync("/orders")).PathAndQuery;
        var cookies = app.Cookies();
        faults.Refuse = true;
        var first = await app.SendAsync(HttpMethod.Get, path, cookies);
        var second = await app.SendAsync(HttpMethod.Get, path, cookies);
        Assert.True((int)first.StatusCode >= 400);
        Assert.Equal(HttpStatusCode.BadRequest, second.StatusCode);
    }
}
