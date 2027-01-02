// A web application that logs users in with ZITADEL and shows a protected page.
import Hummingbird
import NIOCore
import ZitadelAuth
import ZitadelAuthHummingbird

private func text(_ value: String) -> Response {
    Response(
        status: .ok, headers: [.contentType: "text/plain; charset=utf-8"],
        body: .init(byteBuffer: ByteBuffer(string: value)))
}

@main
enum Web {
    static func main() async throws {
        let config = try ZitadelAuthConfig.fromEnv()
        guard let secrets = config.secrets, let lifetime = config.lifetime else {
            throw ZitadelAuthError.config("ZITADEL_REDIRECT_URL")
        }
        // Sessions live in a store, so that a logout message of the server can end them.
        // The memory store is for development. Use a database in production.
        let sessions = ZitadelStoredSession(
            store: ZitadelMemoryStore(), sealer: try ZitadelSealer(secrets), lifetime: lifetime,
            secure: config.redirectURL?.hasPrefix("https:") == true)
        let auth = try ZitadelAuth(
            config, options: ZitadelAuthOptions(sessionSource: sessions, dialect: ZitadelV4Dialect()))
        let signedIn = ZitadelHummingbirdGuard<BasicRequestContext>(try auth.guards.login())

        let router = Router()
        // /auth/login, the callback and logout.
        router.middlewares.add(try ZitadelHummingbirdMiddleware(auth))
        router.get("/") { request, _ in
            try await signedIn.protect(request) { caller in
                text("Hello \(caller.session?.userId.value ?? "")\n")
            }
        }
        // For the local try only: it shows the access token, so that you can call the API
        // with curl. Do not copy it into a real app.
        router.get("/token") { request, _ in
            try await signedIn.protect(request) { caller in
                text("\(try caller.session?.accessToken().reveal() ?? "")\n")
            }
        }
        let app = Application(router: router, configuration: .init(address: .hostname("localhost", port: 3000)))
        try await app.runService()
    }
}
