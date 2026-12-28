using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class ServerRefusalSpec
{
    [Fact]
    public async Task ARefusedLoginIsForbidden()
    {
        await using var app = await App.StartAsync(map: Protect);
        var refused = IssuerSpec.WithQuery(await app.CallbackAsync("/orders"), q =>
        {
            q.Remove("code");
            q.Set("error", "access_denied");
        });
        Assert.Equal(HttpStatusCode.Forbidden, (await app.GetAsync(refused)).Response.StatusCode);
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
