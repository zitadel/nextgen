using System.Security.Claims;
using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Microsoft.Extensions.DependencyInjection;

namespace Zitadel.Auth.AspNetCore;

/// <summary>The caller that guards approved, and the instances of those guards.</summary>
internal sealed record ZitadelApproval(ZitadelPrincipal Principal, IReadOnlyList<object?> Owners);

public static class ZitadelApplicationExtensions
{
    internal static readonly object ContextKey = new();
    internal static readonly object ApprovedKey = new();

    /// <summary>Guards that run after each other approve one caller, so one that finds another caller is refused.</summary>
    internal static ZitadelGuardResult Approve(this HttpContext context, IZitadelGuard guard, ZitadelGuardResult result)
    {
        var approved = context.Items.TryGetValue(ApprovedKey, out var found) ? found as ZitadelApproval : null;
        var checkedResult = GuardChain.OnCaller(approved?.Principal, Guarding.Claimed(HttpMessages.Of(context), result));
        if (checkedResult is ZitadelProceed { Principal: { } principal })
            context.Items[ApprovedKey] = new ZitadelApproval(principal, [.. approved?.Owners ?? [], ((ZitadelProceed)checkedResult).Owner ?? GuardChain.OwnerOf(guard)]);
        return checkedResult;
    }

    public static IServiceCollection AddZitadelAuth(this IServiceCollection services, ZitadelAuth auth) => services.AddSingleton(auth);

    /// <summary>
    /// Serves the login, logout and proxy routes, and opens the session of every other request.
    /// The session becomes <see cref="HttpContext.User"/>. Call it after UseAuthentication.
    /// </summary>
    public static IApplicationBuilder UseZitadel(this IApplicationBuilder app)
    {
        var auth = app.ApplicationServices.GetRequiredService<ZitadelAuth>();
        var routes = auth.Routes();
        var sessions = auth.Middleware();
        var owner = GuardChain.OwnerOf(auth.Guards.Login());
        return app.Use(async (context, next) =>
        {
            var message = HttpMessages.Of(context);
            var path = message.RequestUri!.AbsolutePath;
            if (path.StartsWith(routes.BasePath, StringComparison.Ordinal) || (auth.Config.IsHosted
                && (path.StartsWith($"{ZitadelHostedProxy.BasePath}/", StringComparison.Ordinal)
                    || path.StartsWith(ZitadelHostedProxy.WellKnownPath, StringComparison.Ordinal))))
            {
                var answer = await routes.HandleAsync(message, context.RequestAborted);
                // Routes of the application below the same path stay its own.
                if (answer.StatusCode != System.Net.HttpStatusCode.NotFound || context.GetEndpoint() is null)
                {
                    await HttpMessages.WriteAsync(context, answer);
                    return;
                }
                answer.Dispose();
            }
            var (refused, found) = await sessions.OpenAsync(message, context.RequestAborted);
            if (refused is not null)
            {
                await HttpMessages.WriteAsync(context, refused);
                return;
            }
            var approved = context.Items.TryGetValue(ApprovedKey, out var earlier) ? earlier as ZitadelApproval : null;
            var another = approved is not null && (found?.Principal is { } own
                ? GuardChain.OnCaller(approved.Principal, new ZitadelProceed(own)) is ZitadelRefuse
                : found?.Session is { } session && session.UserId != approved.Principal.Id);
            if (another)
            {
                context.Response.StatusCode = StatusCodes.Status403Forbidden;
                context.Response.AppendZitadelCookies(Guarding.SessionCookies(message));
                return;
            }
            if (approved is null || !approved.Owners.Contains(owner))
            {
                context.Items[ContextKey] = found;
                if (found?.Principal is { } principal) context.User = principal.ToClaimsPrincipal();
            }
            if (approved is null && found?.Principal is { } first) context.Items[ApprovedKey] = new ZitadelApproval(first, [owner]);
            context.Response.OnStarting(() =>
            {
                context.Response.AppendZitadelCookies(Guarding.SessionCookies(message));
                return Task.CompletedTask;
            });
            await next(context);
        });
    }

    internal static void AppendZitadelCookies(this HttpResponse response, IReadOnlyList<string> cookies)
    {
        if (cookies.Count == 0) return;
        var set = response.Headers.SetCookie.Select(Guarding.CookieName).ToHashSet();
        foreach (var cookie in cookies.Where(c => !set.Contains(Guarding.CookieName(c)))) response.Headers.Append("set-cookie", cookie);
        response.Headers.CacheControl = "private, no-store";
    }

    /// <summary>The session that <see cref="UseZitadel"/> opened.</summary>
    public static ZitadelUserSession? GetZitadelSession(this HttpContext context) =>
        context.Items.TryGetValue(ContextKey, out var found) ? (found as ZitadelGuardContext)?.Session : null;

    /// <summary>The verified caller, when there is one.</summary>
    public static ZitadelPrincipal? GetZitadelPrincipal(this HttpContext context) =>
        context.Items.TryGetValue(ContextKey, out var found) ? (found as ZitadelGuardContext)?.Principal : null;

    public static ClaimsPrincipal ToClaimsPrincipal(this ZitadelPrincipal principal, string scheme = ZitadelAuthenticationHandler.Scheme)
    {
        var claims = new List<Claim> { new(ClaimTypes.NameIdentifier, principal.Id.Value), new("sub", principal.Id.Value) };
        if (principal.Team is { } team) claims.Add(new("team", team.Value));
        if (principal.ClientId is { } client) claims.Add(new("client_id", client.Value));
        claims.AddRange(principal.Scopes.Select(s => new Claim("scope", s.Value)));
        IReadOnlyList<ZitadelRole> roles = principal.Team is { } active ? principal.Roles(active) : [];
        claims.AddRange(roles.Select(r => new Claim(ClaimTypes.Role, r.Value)));
        return new(new ClaimsIdentity(claims, scheme, ClaimTypes.NameIdentifier, ClaimTypes.Role));
    }

    /// <summary>Puts a guard of the library in front of an endpoint.</summary>
    public static TBuilder RequireZitadel<TBuilder>(this TBuilder builder, IZitadelGuard guard) where TBuilder : IEndpointConventionBuilder =>
        builder.AddEndpointFilter(async (invocation, next) =>
        {
            var context = invocation.HttpContext;
            var message = HttpMessages.Of(context);
            var decided = context.Approve(guard, await Guarding.DecideAsync(guard, message, context.RequestAborted));
            if (decided is not ZitadelProceed proceed)
            {
                await HttpMessages.WriteAsync(context, Guarding.Response(decided, message));
                return Results.Empty;
            }
            if (proceed.Principal is not null || !context.Items.ContainsKey(ApprovedKey))
                context.Items[ContextKey] = new ZitadelGuardContext(proceed.Principal, proceed.Session);
            if (proceed.Principal is { } principal) context.User = principal.ToClaimsPrincipal();
            foreach (var (name, value) in proceed.Headers ?? new Dictionary<string, string>()) context.Response.Headers.Append(name, value);
            context.Response.OnStarting(() =>
            {
                context.Response.AppendZitadelCookies(Guarding.SessionCookies(message));
                return Task.CompletedTask;
            });
            return await next(invocation);
        });
}
