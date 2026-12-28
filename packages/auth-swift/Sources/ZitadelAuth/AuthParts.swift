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
        let clientId = try config.clientId ?? ZitadelClientId("hosted")
        self.clientId = clientId
        credential =
            options.credential
            ?? config.clientSecret.map { ZitadelSecretCredential(clientId, $0) as any ZitadelCredential }
            ?? ZitadelPublicCredential(clientId)
    }
}
