using System.Text.Encodings.Web;
using Microsoft.AspNetCore.Authentication;
using Microsoft.AspNetCore.Http;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Options;

namespace Zitadel.Auth.AspNetCore;

public sealed class ZitadelAuthenticationOptions : AuthenticationSchemeOptions
{
    /// <summary>The protected API: see <see cref="ZitadelAuth.Resource"/>.</summary>
    public ZitadelProtectedResource? Resource { get; set; }
}

/// <summary>The "Zitadel" authentication scheme for APIs: it works with [Authorize] and authorization policies.</summary>
public sealed class ZitadelAuthenticationHandler(IOptionsMonitor<ZitadelAuthenticationOptions> options, ILoggerFactory logger, UrlEncoder encoder)
    : AuthenticationHandler<ZitadelAuthenticationOptions>(options, logger, encoder)
{
    public new const string Scheme = "Zitadel";

    private ZitadelGuardResult? _decided;

    private async Task<ZitadelGuardResult> DecideAsync()
    {
        var resource = Options.Resource ?? throw new InvalidOperationException("ZitadelAuthenticationOptions.Resource is not set");
        return _decided ??= await resource.Guard().DecideAsync(HttpMessages.Of(Context), cancellationToken: Context.RequestAborted);
    }

    protected override async Task<AuthenticateResult> HandleAuthenticateAsync()
    {
        var decided = await DecideAsync();
        switch (Context.Approve(Options.Resource!.Guard(), decided))
        {
            case ZitadelProceed { Principal: { } principal } proceed:
                foreach (var (name, value) in proceed.Headers ?? new Dictionary<string, string>()) Response.Headers.Append(name, value);
                Context.Items[ZitadelApplicationExtensions.ContextKey] = new ZitadelGuardContext(principal);
                return AuthenticateResult.Success(new AuthenticationTicket(principal.ToClaimsPrincipal(Scheme), Scheme));
            case ZitadelRefuse { Code: ZitadelErrorCode.LoginRequired }:
                return AuthenticateResult.NoResult();
            case ZitadelRefuse refuse:
                return AuthenticateResult.Fail(refuse.Code);
            default:
                return AuthenticateResult.NoResult();
        }
    }

    protected override async Task HandleChallengeAsync(AuthenticationProperties properties)
    {
        var decided = await DecideAsync();
        if (decided is ZitadelProceed)
        {
            Response.StatusCode = StatusCodes.Status401Unauthorized;
            return;
        }
        await HttpMessages.WriteAsync(Context, Guarding.Response(decided, HttpMessages.Of(Context)));
    }
}

public static class ZitadelAuthenticationExtensions
{
    public static AuthenticationBuilder AddZitadel(this AuthenticationBuilder builder, ZitadelProtectedResource resource,
        string scheme = ZitadelAuthenticationHandler.Scheme) =>
        builder.AddScheme<ZitadelAuthenticationOptions, ZitadelAuthenticationHandler>(scheme, o => o.Resource = resource);
}
