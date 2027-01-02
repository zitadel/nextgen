namespace Zitadel.Auth;

/// <summary>Replaces one part of the defaults each.</summary>
public sealed record ZitadelAuthOptions
{
    /// <summary>The handler for every call to the server. It must not follow redirects. The MCP client gives your handler the address that it checked in the <c>ZitadelPinnedAddress.Option</c> option of the request. Connect to it.</summary>
    public HttpMessageHandler? Http { get; init; }
    public TimeSpan? Timeout { get; init; }
    public IZitadelClock? Clock { get; init; }
    public IZitadelRandom? Random { get; init; }
    public Func<HttpRequestMessage, string?>? ClientAddress { get; init; }
    public IZitadelCache? Cache { get; init; }
    public IZitadelLocker? Locker { get; init; }
    public IZitadelUserSessionSource? SessionSource { get; init; }
    public IZitadelCredential? Credential { get; init; }
    public IReadOnlyList<IZitadelAlgorithm>? Algorithms { get; init; }
    public IReadOnlyList<IZitadelAuthorizeStep>? AuthorizeSteps { get; init; }
    public IZitadelProofSender? ProofSender { get; init; }
    /// <summary>
    /// Binds the tokens of the application to this ES256 or EdDSA key, with DPoP (RFC 9449). Token,
    /// introspection and revocation requests then carry a proof. It cannot go with <see cref="ProofSender"/>.
    /// </summary>
    public IZitadelSigner? Dpop { get; init; }
    public IReadOnlyList<IZitadelLoginHook>? LoginHooks { get; init; }
    public IReadOnlyDictionary<string, IZitadelLogoutReceiver>? LogoutReceivers { get; init; }
    public IZitadelTokenVerifier? TokenVerifier { get; init; }
    public IZitadelDecider? Decider { get; init; }
    public IZitadelGuard? DefaultGuard { get; init; }
    public IZitadelDialect? Dialect { get; init; }
    public IReadOnlyList<string>? MfaAcrValues { get; init; }
    public ZitadelServerMetadata? ServerMetadata { get; init; }
    public IReadOnlyList<ZitadelPublicKey>? SigningKeys { get; init; }
    public IReadOnlyList<string>? AllowedPrivateHosts { get; init; }
    public Action<Exception>? Warn { get; init; }
}
