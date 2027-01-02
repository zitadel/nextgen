using System.Net;
using Zitadel.Auth;
using Zitadel.Auth.AspNetCore;

var builder = WebApplication.CreateBuilder(args);
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
builder.Services.AddZitadelAuth(auth);

var app = builder.Build();
app.UseZitadel();

static IResult Page(string body) => Results.Content($"<!doctype html><title>Example</title>{body}", "text/html; charset=utf-8");

app.MapGet("/", (HttpContext context) => Page(context.GetZitadelSession() is null
    ? "<p><a href=\"/auth/login?return_to=/profile\">Log in</a></p>"
    : "<p>You are logged in. <a href=\"/profile\">Profile</a></p>"));

// Logout changes state, so it is a form and not a link.
app.MapGet("/profile", (HttpContext context) => Page(
        $"<p>User {WebUtility.HtmlEncode(context.GetZitadelPrincipal()!.Id.Value)}</p>"
        + "<p><a href=\"/admin\">Admin</a></p>"
        + "<form method=\"post\" action=\"/auth/logout\"><button>Log out</button></form>"))
    .RequireZitadel(auth.Guards.Login());

app.MapGet("/admin", () => Page("<p>You are an admin.</p>"))
    .RequireZitadel(auth.Guards.Role(ZitadelRole.From("admin")));

app.Run("http://localhost:3000");
