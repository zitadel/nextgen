// A web application with the hosted login of ZITADEL.
import Foundation
import Hummingbird
import NIOCore
import ZitadelAuth
import ZitadelAuthHummingbird

private func content(_ type: String, _ value: String) -> Response {
    Response(status: .ok, headers: [.contentType: type], body: .init(byteBuffer: ByteBuffer(string: value)))
}

@main
enum Hosted {
    static func main() async throws {
        let config = try ZitadelAuthConfig.fromEnv()
        let auth = try ZitadelAuth(config)
        let project = (config.projectId?.value ?? "")
            .replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "\"", with: "&quot;")
        // The login page loads the web component, which talks to ZITADEL through the
        // proxy of the library.
        let page = """
            <!doctype html>
            <meta charset="utf-8">
            <title>Sign in</title>
            <script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
            <zitadel-login variant="page" proxy-path="/__nextgen" \
            project-id="\(project)"></zitadel-login>

            """
        let signedIn = ZitadelHummingbirdGuard<BasicRequestContext>(try auth.guards.login())
        let signedOut = ZitadelHummingbirdGuard<BasicRequestContext>(try auth.guards.signedOut(redirectTo: "/"))

        let router = Router()
        // The logout route, the proxy under /__nextgen and the OAuth metadata.
        router.middlewares.add(try ZitadelHummingbirdMiddleware(auth))
        router.get("/login") { request, _ in
            try await signedOut.protect(request) { _ in content("text/html; charset=utf-8", page) }
        }
        router.get("/") { request, _ in
            try await signedIn.protect(request) { caller in
                let session = caller.session
                let name = session?.display ?? session?.identifier ?? session?.userId.value ?? ""
                return content("text/plain; charset=utf-8", "Hello \(name)\n")
            }
        }
        let app = Application(router: router, configuration: .init(address: .hostname("localhost", port: 3000)))
        try await app.runService()
    }
}
