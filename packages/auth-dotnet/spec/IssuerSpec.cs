using static Zitadel.Auth.Spec.Spec;

namespace Zitadel.Auth.Spec;

// The answer of the login server names it (RFC 9207). Another name is refused.
public class IssuerSpec
{
    internal static string WithQuery(Uri address, Action<System.Collections.Specialized.NameValueCollection> change)
    {
        var query = System.Web.HttpUtility.ParseQueryString(address.Query);
        change(query);
        return $"{address.GetLeftPart(UriPartial.Path)}?{query}";
    }

    [Fact]
    public async Task AnIssuerThatDiffersByATrailingSlashIsAConfigurationError()
    {
        var auth = new ZitadelAuth(new() { Issuer = $"{MockServer.Address}/zitadel/", ClientId = "test-client" });
        await Throws(ZitadelErrorCode.ConfigInvalid, () => auth.ReadyAsync());
    }

    [Fact]
    public async Task AnAnswerOfAnotherIssuerIsRefused()
    {
        await using var app = await App.StartAsync(map: Protect);
        var callback = await app.CallbackAsync("/orders");
        var forged = WithQuery(callback, q => q.Set("iss", "https://evil.example.com"));
        Assert.Equal(HttpStatusCode.BadRequest, (await app.GetAsync(forged)).Response.StatusCode);
    }

    [Fact]
    public async Task TheAnswerOfTheIssuerOfTheLoginIsAccepted()
    {
        await using var app = await App.StartAsync(map: Protect);
        var callback = await app.CallbackAsync("/orders");
        var response = await app.SendAsync(HttpMethod.Get, callback.PathAndQuery, app.Cookies());
        Assert.True((int)response.StatusCode < 400, response.StatusCode.ToString());
    }

    [Fact]
    public async Task AnAnswerWithoutTheIssuerOfAServerThatSendsItIsRefused()
    {
        await using var probe = await App.StartAsync();
        var metadata = await probe.Auth.MetadataAsync() with { AuthorizationResponseIssParameterSupported = true };
        await using var app = await App.StartAsync(options: new() { ServerMetadata = metadata }, map: Protect);
        var callback = new Uri(WithQuery(await app.CallbackAsync("/orders"), q => q.Remove("iss")));
        var response = await app.SendAsync(HttpMethod.Get, callback.PathAndQuery, app.Cookies());
        Assert.Equal(HttpStatusCode.BadRequest, response.StatusCode);
    }
}
