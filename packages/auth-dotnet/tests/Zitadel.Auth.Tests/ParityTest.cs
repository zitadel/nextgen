using System.Text.Json.Nodes;
using System.Text.RegularExpressions;
using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

/// <summary>The public names and the shared values of the libraries, as they must read.</summary>
public class ParityTest
{
    private static readonly string[] PublicNames =
    [
        "ZitadelApplicationExtensions",
        "ZitadelAuthenticationExtensions",
        "ZitadelAuthenticationHandler",
        "ZitadelAuthenticationOptions",
        "ZitadelMcpExtensions",
        "ZitadelAuth",
        "ZitadelAuthOptions",
        "ZitadelAssurance",
        "ZitadelAssuranceStep",
        "ZitadelAuthorizeAnswer",
        "ZitadelAuthorizeRequest",
        "ZitadelAuthorizeStepInterface",
        "ZitadelIssuerStep",
        "ZitadelPkceStep",
        "ZitadelResourceStep",
        "ZitadelStateStep",
        "ZitadelAuthZenDecider",
        "ZitadelCelSubset",
        "ZitadelCoazEvaluatorInterface",
        "ZitadelEntity",
        "ZitadelEvaluation",
        "ZitadelExpressionEvaluatorInterface",
        "ZitadelIdEncoding",
        "ZitadelClientDocument",
        "ZitadelClientInfo",
        "ZitadelFixedRegistration",
        "ZitadelMcpClient",
        "ZitadelMcpClientOptions",
        "ZitadelPinnedAddress",
        "ZitadelMemoryTokenStore",
        "ZitadelRegisteredClient",
        "ZitadelRegistrationContract",
        "ZitadelRegistrationInterface",
        "ZitadelTokenStoreContract",
        "ZitadelTokenStoreInterface",
        "ZitadelAuthConfig",
        "ZitadelLifetime",
        "ZitadelSignInOptions",
        "ZitadelAccessToken",
        "ZitadelAddOutcome",
        "ZitadelQuota",
        "ZitadelCredentialInterface",
        "ZitadelIdToken",
        "ZitadelPublicCredential",
        "ZitadelRefreshToken",
        "ZitadelSealer",
        "ZitadelSecret",
        "ZitadelSecretCredential",
        "ZitadelSignedCredential",
        "ZitadelTokenRequest",
        "ZitadelDialectInterface",
        "ZitadelExpectation",
        "ZitadelPrincipal",
        "ZitadelPrincipalKind",
        "ZitadelTokenVerifierInterface",
        "ZitadelV4Dialect",
        "ZitadelV5Dialect",
        "ZitadelAuthException",
        "ZitadelChallenge",
        "ZitadelErrorCode",
        "ZitadelProblem",
        "ZitadelAssertionGrant",
        "ZitadelCodeGrant",
        "ZitadelGrantInterface",
        "ZitadelRefreshGrant",
        "ZitadelRevocation",
        "ZitadelServiceGrant",
        "ZitadelTokenClient",
        "ZitadelTokenRenewer",
        "ZitadelTokenSet",
        "ZitadelActorGuard",
        "ZitadelAllGuards",
        "ZitadelAssuranceGuard",
        "ZitadelGuardContext",
        "ZitadelGuardInterface",
        "ZitadelGuardResult",
        "ZitadelGuards",
        "ZitadelLoginGuard",
        "ZitadelPermissionGuard",
        "ZitadelProceed",
        "ZitadelRedirectResult",
        "ZitadelRefuse",
        "ZitadelRejectGuard",
        "ZitadelRejectOptions",
        "ZitadelSignedOutGuard",
        "ZitadelAudience",
        "ZitadelClientId",
        "ZitadelIdpId",
        "ZitadelIssuer",
        "ZitadelKeyId",
        "ZitadelProjectId",
        "ZitadelResourceUrl",
        "ZitadelRole",
        "ZitadelScope",
        "ZitadelServerSessionId",
        "ZitadelSessionId",
        "ZitadelTeamId",
        "ZitadelUserId",
        "ZitadelAlgorithmInterface",
        "ZitadelClaims",
        "ZitadelDecrypterInterface",
        "ZitadelJwt",
        "ZitadelJwtExpectation",
        "ZitadelKeyFileSigner",
        "ZitadelKeySet",
        "ZitadelPemDecrypter",
        "ZitadelPemSigner",
        "ZitadelPublicKey",
        "ZitadelSignerInterface",
        "ZitadelStandardAlgorithms",
        "ZitadelThumbprint",
        "ZitadelLogin",
        "ZitadelLoginHookInterface",
        "ZitadelLoginResult",
        "ZitadelLoginStartOptions",
        "ZitadelLoopbackLogin",
        "ZitadelPrompt",
        "ZitadelRedirect",
        "ZitadelReturnTo",
        "ZitadelLogout",
        "ZitadelLogoutReceiverInterface",
        "ZitadelLogoutStartOptions",
        "ZitadelLogoutTarget",
        "ZitadelDiscovery",
        "ZitadelServerMetadata",
        "ZitadelRouteHandler",
        "ZitadelSessionMiddleware",
        "ZitadelAction",
        "ZitadelAnswer",
        "ZitadelDeciderInterface",
        "ZitadelObjectRef",
        "ZitadelQuestion",
        "ZitadelRoleDecider",
        "ZitadelScopeDecider",
        "ZitadelSubject",
        "ZitadelCoazEvaluation",
        "ZitadelCoazResource",
        "ZitadelLoginRule",
        "ZitadelMcpAuthInfo",
        "ZitadelMcpEndpoint",
        "ZitadelMcpEndpointOptions",
        "ZitadelPolicy",
        "ZitadelProof",
        "ZitadelServerCard",
        "ZitadelServerCards",
        "ZitadelTeamRule",
        "ZitadelToolContext",
        "ZitadelUrlAnswer",
        "ZitadelUrlQuestion",
        "ZitadelUrlQuestionState",
        "ZitadelCacheInterface",
        "ZitadelClockInterface",
        "ZitadelLockerInterface",
        "ZitadelMemoryCache",
        "ZitadelMemoryLocker",
        "ZitadelRandomInterface",
        "ZitadelServices",
        "ZitadelDPoPChecker",
        "ZitadelDPoPSender",
        "ZitadelHttpSignatureChecker",
        "ZitadelHttpSignatureSender",
        "ZitadelProofCheckerInterface",
        "ZitadelProofSenderInterface",
        "ZitadelReplayGuard",
        "ZitadelHostedProxy",
        "ZitadelProxyHeaders",
        "ZitadelLocalVerifier",
        "ZitadelProtectedResource",
        "ZitadelRemoteVerifier",
        "ZitadelResourceDocument",
        "ZitadelCookieSession",
        "ZitadelHostedSession",
        "ZitadelMe",
        "ZitadelMemoryStore",
        "ZitadelOpenedSession",
        "ZitadelSessionIndexInterface",
        "ZitadelSessions",
        "ZitadelStoredSession",
        "ZitadelUserSession",
        "ZitadelUserSessionRecord",
        "ZitadelUserSessionSourceInterface",
        "ZitadelUserSessionStoreInterface",
        "ZitadelAttributes",
        "ZitadelContractCase",
        "ZitadelContracts",
        "ZitadelFakeIssuer",
        "ZitadelFakeRequest",
        "ZitadelFakeUser",
        "ZitadelFakes",
        "ZitadelFixedClock",
        "ZitadelFixedRandom",
        "ZitadelIndexedStoreInterface",
        "ZitadelScriptedTransport",
        "ZitadelAuthorizedClient",
        "ZitadelResourceTokenException",
        "ZitadelServiceTokenSource",
        "ZitadelTokenSourceInterface",
        "ZitadelTokens",
        "ZitadelWebhookVerifier",
    ];

    private static readonly string[] ErrorCodes =
    [
        "assurance_required",
        "callback_invalid",
        "config_invalid",
        "credential_failed",
        "issuer_mismatch",
        "issuer_not_allowed",
        "login_refused",
        "login_required",
        "permission_missing",
        "proof_invalid",
        "proof_limit_reached",
        "proof_repeated",
        "renewal_refused",
        "server_refused",
        "server_unavailable",
        "session_too_large",
        "store_unavailable",
        "token_expired",
        "token_invalid",
        "try_again",
        "webhook_invalid",
    ];

    private static readonly string[] EnvironmentNames =
    [
        "ZITADEL_ISSUER",
        "ZITADEL_CLIENT_ID",
        "ZITADEL_CLIENT_SECRET",
        "ZITADEL_REDIRECT_URL",
        "ZITADEL_SECRET",
        "ZITADEL_SESSION_IDLE",
        "ZITADEL_SESSION_MAX",
        "ZITADEL_URL",
        "ZITADEL_PROJECT_ID",
        "ZITADEL_PROJECT_SECRET",
    ];

    private static readonly string[] Settings =
    [
        "issuer",
        "clientId",
        "clientSecret",
        "redirectUrl",
        "secrets",
        "lifetime",
        "scopes",
        "defaultReturnTo",
        "leeway",
        "timeout",
        "mfaAcrValues",
        "projectId",
        "projectSecret",
        "loginPath",
        "signIn",
        "trustForwardedHeaders",
        "proxyTimeout",
    ];

    private static readonly string[] CacheKeys =
    [
        "zitadel:keys:",
        "zitadel:metadata:",
        "zitadel:token:",
        "zitadel:renewal:",
        "zitadel:introspection:",
        "zitadel:attempt:",
        "zitadel:replay:",
        "zitadel:mcp:",
        "zitadel:mcp:question:",
    ];

    private static readonly string[] SessionCookies =
    [
        "__Host-zitadel-session",
        "__Host-zitadel-attempt",
        "__Host-zitadel-logout",
    ];

    private static string Package()
    {
        var at = new DirectoryInfo(AppContext.BaseDirectory);
        while (!File.Exists(Path.Combine(at.FullName, "Zitadel.Auth.slnx"))) at = at.Parent!;
        return at.FullName;
    }

    [Fact]
    public void ThePublicNamesAreThoseOfTheParityFile()
    {
        var found = new[] { typeof(ZitadelAuth).Assembly, typeof(ZitadelPolicy).Assembly, typeof(ZitadelAuthenticationHandler).Assembly, typeof(ZitadelMcpExtensions).Assembly }
            .SelectMany(a => a.GetExportedTypes())
            .Where(t => !t.IsNested && t.Name.Contains("Zitadel", StringComparison.Ordinal))
            .Select(t => t.IsInterface ? $"{t.Name[1..]}Interface" : t.Name)
            .Order(StringComparer.Ordinal).ToList();
        Assert.Equal(PublicNames.Order(StringComparer.Ordinal), found);
    }

    [Fact]
    public void TheErrorCodesAreTheSharedOnes()
    {
        var codes = typeof(ZitadelErrorCode).GetFields().Select(f => (string)f.GetRawConstantValue()!).Order(StringComparer.Ordinal);
        Assert.Equal(ErrorCodes.Order(StringComparer.Ordinal), codes);
    }

    [Fact]
    public void TheEnvironmentVariablesAreTheSharedOnes()
    {
        var source = File.ReadAllText(Path.Combine(Package(), "src", "Zitadel.Auth", "Config", "Config.cs"));
        var found = Regex.Matches(source, "ZITADEL_[A-Z_]+").Select(m => m.Value).Distinct().Order(StringComparer.Ordinal);
        Assert.Equal(EnvironmentNames.Order(StringComparer.Ordinal), found);
    }

    [Fact]
    public void TheSettingsAreTheSharedOnes()
    {
        var found = typeof(ZitadelAuthConfig).GetProperties().Where(p => p.CanWrite)
            .Select(p => char.ToLowerInvariant(p.Name[0]) + p.Name[1..]).Order(StringComparer.Ordinal);
        Assert.Equal(Settings.Order(StringComparer.Ordinal), found);
    }

    [Fact]
    public void TheCacheKeysAndCookiesAreTheSharedOnes()
    {
        var sources = string.Concat(Directory.GetFiles(Path.Combine(Package(), "src"), "*.cs", SearchOption.AllDirectories)
            .Where(f => !f.Contains($"{Path.DirectorySeparatorChar}obj{Path.DirectorySeparatorChar}", StringComparison.Ordinal))
            .Select(File.ReadAllText));
        foreach (var key in CacheKeys) Assert.Contains(key, sources, StringComparison.Ordinal);
        foreach (var cookie in SessionCookies) Assert.Contains(cookie.Replace("__Host-", ""), sources, StringComparison.Ordinal);
    }
}
