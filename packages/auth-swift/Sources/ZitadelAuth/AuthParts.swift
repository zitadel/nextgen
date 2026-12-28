import Foundation

/// The replaceable parts after the options, with their defaults. It makes no call.
struct Parts {
    let services: ZitadelServices
    let clientId: ZitadelClientId
    let dialect: any ZitadelDialect
    /// How the application proves itself to the login server.
    let credential: any ZitadelCredential

    init(_ config: ZitadelAuthConfig, _ options: ZitadelAuthOptions) throws {
        if config.clientSecret != nil, options.credential != nil {
            throw ZitadelAuthError.config("clientSecret, credential")
        }
        services = options.services
        dialect = options.dialect ?? ZitadelV4Dialect()
        // The hosted mode has no client, and never calls with its credential.
        self.clientId = try config.clientId ?? ZitadelClientId("hosted")
        if let given = options.credential {
            credential = given
        } else if let configured = config.clientId {
            credential =
                config.clientSecret.map { ZitadelSecretCredential(configured, $0) as any ZitadelCredential }
                ?? ZitadelPublicCredential(configured)
        } else {
            credential = ZitadelNoClientCredential()
        }
    }
}

/// The credential of a setting without a client ID. A call that needs one fails before it is sent.
struct ZitadelNoClientCredential: ZitadelCredential {
    func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest {
        throw ZitadelAuthError.config("clientId")
    }
}
