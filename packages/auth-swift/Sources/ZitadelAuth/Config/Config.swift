import Foundation

/// How long a session lasts: without use, and at most.
public struct ZitadelLifetime: Sendable, Equatable {
    public var idleSeconds: Int
    public var maxSeconds: Int
    public init(idleSeconds: Int, maxSeconds: Int) {
        self.idleSeconds = idleSeconds
        self.maxSeconds = maxSeconds
    }
}

/// What the login page of the hosted mode is told.
public struct ZitadelSignInOptions: Sendable, Equatable {
    public var accountName: String?
    public var flowPurpose: String?
    public var teamId: String?

    public init(accountName: String? = nil, flowPurpose: String? = nil, teamId: String? = nil) {
        self.accountName = accountName
        self.flowPurpose = flowPurpose
        self.teamId = teamId
    }

    private static let purposes = ["login", "register", "recovery", "profiling", "reauth", "link_account"]

    public func check() throws {
        // No control character and no character that changes the reading direction.
        func plain(_ value: String, _ limit: Int) -> Bool {
            value.unicodeScalars.count <= limit
                && !value.unicodeScalars.contains {
                    $0.properties.generalCategory == .control || $0.properties.isBidiControl
                }
        }
        if let flowPurpose, !flowPurpose.isEmpty, !Self.purposes.contains(flowPurpose) {
            throw ZitadelAuthError.config("flowPurpose")
        }
        guard plain(accountName ?? "", 254) else { throw ZitadelAuthError.config("accountName") }
        guard plain(teamId ?? "", 128) else { throw ZitadelAuthError.config("teamId") }
    }
}

/// A path on this site, or `nil`.
func parseLocalPath(_ value: String) -> String? {
    guard value.hasPrefix("/"), !value.hasPrefix("//"),
        !value.unicodeScalars.contains(where: { $0 == "\\" || $0.value < 0x20 || $0.value == 0x7f })
    else { return nil }
    let path = value.prefix { $0 != "?" && $0 != "#" }
    let segments = path.dropFirst().split(separator: "/", omittingEmptySubsequences: false)
    for (index, segment) in segments.enumerated() {
        let read = segment.lowercased().replacingOccurrences(of: "%2e", with: ".")
        if read == "." || read == ".." || (read.isEmpty && index != segments.count - 1) { return nil }
    }
    return value
}

public struct ZitadelAuthConfig: Sendable {
    public var issuer: ZitadelIssuer
    public var clientId: ZitadelClientId?
    public var clientSecret: ZitadelSecret?
    public var redirectURL: String?
    public var secrets: [ZitadelSecret]?
    public var lifetime: ZitadelLifetime?
    public var scopes: [ZitadelScope]
    public var defaultReturnTo: String
    public var leewaySeconds: Int
    public var projectId: ZitadelProjectId?
    public var projectSecret: ZitadelSecret?
    public var loginPath: String
    public var signIn: ZitadelSignInOptions
    public var trustForwardedHeaders: Bool
    /// The time limit of each call of the hosted mode to ZITADEL, in seconds.
    public var proxyTimeout: Double

    public init(
        issuer: ZitadelIssuer, clientId: ZitadelClientId? = nil, clientSecret: ZitadelSecret? = nil,
        redirectURL: String? = nil, secrets: [ZitadelSecret]? = nil, lifetime: ZitadelLifetime? = nil,
        scopes: [ZitadelScope] = [], defaultReturnTo: String = "/", leewaySeconds: Int = 60,
        projectId: ZitadelProjectId? = nil, projectSecret: ZitadelSecret? = nil, loginPath: String = "/login",
        signIn: ZitadelSignInOptions = ZitadelSignInOptions(), trustForwardedHeaders: Bool = false,
        proxyTimeout: Double = 5
    ) {
        self.issuer = issuer
        self.clientId = clientId
        self.clientSecret = clientSecret
        self.redirectURL = redirectURL
        self.secrets = secrets
        self.lifetime = lifetime
        self.scopes = scopes
        self.defaultReturnTo = defaultReturnTo
        self.leewaySeconds = leewaySeconds
        self.projectId = projectId
        self.projectSecret = projectSecret
        self.loginPath = loginPath.isEmpty ? "/login" : loginPath
        self.signIn = signIn
        self.trustForwardedHeaders = trustForwardedHeaders
        self.proxyTimeout = proxyTimeout
    }

    public var isHosted: Bool { clientId == nil && projectId != nil }

    /// Checks the settings, without a network call.
    public func check() throws {
        if isHosted {
            guard projectSecret != nil else { throw ZitadelAuthError.config("projectSecret") }
        } else if clientSecret != nil || redirectURL != nil || secrets != nil || lifetime != nil {
            // Protecting an API needs no client. Login, logout and the other flows need one.
            guard clientId != nil else { throw ZitadelAuthError.config("clientId") }
        }
        guard parseLocalPath(loginPath) != nil else { throw ZitadelAuthError.config("loginPath") }
        try signIn.check()
        guard proxyTimeout > 0 else { throw ZitadelAuthError.config("proxyTimeout") }
        if let redirectURL, !isSecureURL(redirectURL) || redirectURL.contains("#") {
            throw ZitadelAuthError.config("redirectUrl")
        }
        // The hosted mode keeps no session of its own, so it needs no secret.
        if !isHosted, redirectURL != nil || secrets != nil || lifetime != nil {
            guard redirectURL != nil else { throw ZitadelAuthError.config("redirectUrl") }
            guard let secrets, !secrets.isEmpty, secrets.allSatisfy({ $0.reveal().utf8.count >= 32 }) else {
                throw ZitadelAuthError.config("secrets")
            }
            guard let lifetime else { throw ZitadelAuthError.config("lifetime") }
            guard lifetime.idleSeconds > 0 else { throw ZitadelAuthError.config("lifetime.idle") }
            guard lifetime.maxSeconds >= lifetime.idleSeconds else { throw ZitadelAuthError.config("lifetime.max") }
        }
        let start = Array(defaultReturnTo.unicodeScalars.prefix(2))
        guard start.first == "/", start.count < 2 || (start[1] != "/" && start[1] != "\\") else {
            throw ZitadelAuthError.config("defaultReturnTo")
        }
        guard (0...300).contains(leewaySeconds) else { throw ZitadelAuthError.config("leewaySeconds") }
    }

    /// Reads the settings from environment variables. An error names the variable.
    public static func fromEnv(_ env: [String: String] = ProcessInfo.processInfo.environment) throws
        -> ZitadelAuthConfig
    {
        func required(_ name: String) throws -> String {
            guard let value = env[name], !value.isEmpty else { throw ZitadelAuthError.config(name) }
            return value
        }
        func seconds(_ name: String) throws -> Int {
            let value = try required(name)
            guard value.first != "0", value.utf8.allSatisfy({ $0 >= 48 && $0 <= 57 }), let number = Int(value) else {
                throw ZitadelAuthError.config(name)
            }
            return number
        }
        func set(_ name: String) -> Bool { !(env[name] ?? "").isEmpty }
        // Without a client ID, a project ID selects the hosted mode.
        if !set("ZITADEL_CLIENT_ID"), set("ZITADEL_PROJECT_ID") {
            let config = ZitadelAuthConfig(
                issuer: try ZitadelIssuer(required("ZITADEL_URL")),
                projectId: try ZitadelProjectId(required("ZITADEL_PROJECT_ID")),
                projectSecret: try ZitadelSecret(required("ZITADEL_PROJECT_SECRET")))
            try config.check()
            return config
        }
        var config = ZitadelAuthConfig(
            issuer: try ZitadelIssuer(required("ZITADEL_ISSUER")),
            clientId: try ZitadelClientId(required("ZITADEL_CLIENT_ID")))
        // Set but empty is an error, so a lost value never makes the client public.
        if env["ZITADEL_CLIENT_SECRET"] != nil {
            config.clientSecret = try ZitadelSecret(required("ZITADEL_CLIENT_SECRET"))
        }
        let web = ["ZITADEL_REDIRECT_URL", "ZITADEL_SECRET", "ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX"]
        if web.contains(where: { env[$0] != nil }) {
            config.redirectURL = try required("ZITADEL_REDIRECT_URL")
            // An empty entry is a lost secret, so it names the variable.
            let parts = try required("ZITADEL_SECRET").split(separator: ",", omittingEmptySubsequences: false)
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            guard !parts.contains("") else { throw ZitadelAuthError.config("ZITADEL_SECRET") }
            config.secrets = try parts.map { try ZitadelSecret($0) }
            config.lifetime = ZitadelLifetime(
                idleSeconds: try seconds("ZITADEL_SESSION_IDLE"), maxSeconds: try seconds("ZITADEL_SESSION_MAX"))
        }
        try config.check()
        return config
    }
}
