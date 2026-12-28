using Zitadel.Auth;
using Zitadel.Auth.AspNetCore;

static string Env(string name) => Environment.GetEnvironmentVariable(name) ?? "";

var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
var api = auth.Resource(
    ZitadelResourceUrl.From(Env("ZITADEL_RESOURCE_URL")),
    // ZITADEL v4 puts the project ID into `aud`, not the address of the API.
    audiences: [ZitadelAudience.From(Env("ZITADEL_PROJECT_ID"))],
    scopes: [ZitadelScope.From("orders:read")],
    callers: [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service],
    problemDetails: true);

var app = WebApplication.CreateBuilder(args).Build();

app.MapGet(new Uri(api.Document.Url).AbsolutePath, () => Results.Content(api.Document.ToJson(), "application/json"));

IResult Orders(HttpContext context) =>
    Results.Json(new { caller = context.GetZitadelPrincipal()?.Id.Value, orders = Array.Empty<string>() });

app.MapGet("/orders", Orders).RequireZitadel(api.Guard());
// The same token check, and then the caller must hold the role `admin`.
app.MapGet("/admin/orders", Orders).RequireZitadel(api.Guard())
    .AddEndpointFilter(async (invocation, next) =>
        (await auth.CanAsync(invocation.HttpContext.GetZitadelPrincipal()!, ZitadelRole.From("admin"))).Allowed
            ? await next(invocation)
            : Results.StatusCode(StatusCodes.Status403Forbidden));

app.Run("http://localhost:3000");
