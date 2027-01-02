import Foundation

/// What an application can replace.
public struct ZitadelAuthOptions: Sendable {
    public var services: ZitadelServices
    public var clientAddress: (@Sendable (ZitadelHttpRequest) -> String?)?
    public var sessionSource: (any ZitadelUserSessionSource)?
    public var credential: (any ZitadelCredential)?
    public var algorithms: [any ZitadelAlgorithm]
    public var authorizeSteps: [any ZitadelAuthorizeStep]
    public var proofSender: (any ZitadelProofSender)?
    /// Binds the tokens of the application to this ES256 or EdDSA key, with DPoP (RFC 9449). Token,
    /// introspection and revocation requests then carry a proof. It cannot go with `proofSender`.
    public var dpop: (any ZitadelSigner)?
    public var loginHooks: [any ZitadelLoginHook]
    public var logoutReceivers: [String: any ZitadelLogoutReceiver]?
    public var tokenVerifier: (any ZitadelTokenVerifier)?
    public var decider: (any ZitadelDecider)?
    public var defaultGuard: (any ZitadelGuardInterface)?
    /// Reads the claims of another ZITADEL version. Without one the library reads Nextgen, the
    /// `ZitadelV5Dialect`; pass `ZitadelV4Dialect()` for ZITADEL v4.
    public var dialect: (any ZitadelDialect)?
    public var mfaAcrValues: [String]
    public var serverMetadata: ZitadelServerMetadata?
    public var signingKeys: [ZitadelPublicKey]?
    /// Hosts of a private network that the MCP client may call.
    public var allowedPrivateHosts: [String]
    /// Origins, such as `https://consent.example.com`, that a consent link may use besides the login server.
    public var consentOrigins: [String]

    public init(
        services: ZitadelServices = ZitadelServices(),
        clientAddress: (@Sendable (ZitadelHttpRequest) -> String?)? = nil,
        sessionSource: (any ZitadelUserSessionSource)? = nil, credential: (any ZitadelCredential)? = nil,
        algorithms: [any ZitadelAlgorithm] = ZitadelStandardAlgorithms.all,
        authorizeSteps: [any ZitadelAuthorizeStep] = [], proofSender: (any ZitadelProofSender)? = nil,
        dpop: (any ZitadelSigner)? = nil, loginHooks: [any ZitadelLoginHook] = [],
        logoutReceivers: [String: any ZitadelLogoutReceiver]? = nil,
        tokenVerifier: (any ZitadelTokenVerifier)? = nil, decider: (any ZitadelDecider)? = nil,
        defaultGuard: (any ZitadelGuardInterface)? = nil, dialect: (any ZitadelDialect)? = nil,
        mfaAcrValues: [String] = ["mfa"], serverMetadata: ZitadelServerMetadata? = nil,
        signingKeys: [ZitadelPublicKey]? = nil, allowedPrivateHosts: [String] = [], consentOrigins: [String] = []
    ) {
        self.services = services
        self.clientAddress = clientAddress
        self.sessionSource = sessionSource
        self.credential = credential
        self.algorithms = algorithms
        self.authorizeSteps = authorizeSteps
        self.proofSender = proofSender
        self.dpop = dpop
        self.loginHooks = loginHooks
        self.logoutReceivers = logoutReceivers
        self.tokenVerifier = tokenVerifier
        self.decider = decider
        self.defaultGuard = defaultGuard
        self.dialect = dialect
        self.mfaAcrValues = mfaAcrValues
        self.serverMetadata = serverMetadata
        self.signingKeys = signingKeys
        self.allowedPrivateHosts = allowedPrivateHosts
        self.consentOrigins = consentOrigins
    }
}
