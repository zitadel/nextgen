using System.Net;
using Zitadel.Auth;
using Zitadel.Auth.AspNetCore;

var builder = WebApplication.CreateBuilder(args);
var config = ZitadelAuthConfig.FromEnv();
var auth = new ZitadelAuth(config);
builder.Services.AddZitadelAuth(auth);

var app = builder.Build();
// Serves logout and the proxy under /__nextgen.
app.UseZitadel();

// The login page loads the web component, which talks to ZITADEL through the proxy of the library.
app.MapGet("/login", () => Results.Content(
        "<!doctype html><meta charset=\"utf-8\"><title>Sign in</title>"
        + "<script type=\"module\" src=\"https://cdn.jsdelivr.net/npm/@zitadel/components\"></script>"
        + $"<zitadel-login variant=\"page\" proxy-path=\"/__nextgen\" project-id=\"{WebUtility.HtmlEncode(config.ProjectId)}\"></zitadel-login>",
        "text/html; charset=utf-8"))
    .RequireZitadel(auth.Guards.SignedOut());

app.MapGet("/", (HttpContext context) =>
    {
        var session = context.GetZitadelSession()!;
        return Results.Text($"Hello {session.Display ?? session.Identifier ?? session.UserId.Value}\n");
    })
    .RequireZitadel(auth.Guards.Login());

app.Run("http://localhost:3000");
