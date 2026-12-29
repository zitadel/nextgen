using Microsoft.AspNetCore.WebUtilities;
using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

public class LoopbackSpec
{
    [Fact]
    public async Task AToolWhoseBrowserDoesNotOpenIsRefused()
    {
        await using var app = await App.StartAsync();
        await Throws(ZitadelErrorCode.LoginRefused, () => new ZitadelLoopbackLogin(app.Auth.Login).LoginAsync(_ => throw new InvalidOperationException("no browser")));
    }

    [Fact]
    public async Task AToolWhoseLoginTheServerRefusesIsRefused()
    {
        await using var app = await App.StartAsync();
        await Throws(ZitadelErrorCode.LoginRefused, () => new ZitadelLoopbackLogin(app.Auth.Login).LoginAsync(address =>
        {
            var asked = QueryHelpers.ParseQuery(address.Query);
            var back = QueryHelpers.AddQueryString(asked["redirect_uri"].ToString(), new Dictionary<string, string?>
            {
                ["error"] = "access_denied",
                ["state"] = asked["state"].ToString(),
            });
            _ = Task.Run(async () =>
            {
                using var client = new HttpClient();
                await client.GetAsync(back);
            });
            return Task.CompletedTask;
        }));
    }
}
