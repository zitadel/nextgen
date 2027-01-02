// An HTTP API that accepts ZITADEL access tokens of users with the role admin.
import Foundation
import Hummingbird
import NIOCore
import ZitadelAuth
import ZitadelAuthHummingbird

private func response(_ answer: ZitadelHttpResponse) -> Response {
    var headers = HTTPFields()
    if let type = answer.headers["content-type"] { headers[.contentType] = type }
    return Response(
        status: .init(code: answer.status), headers: headers,
        body: .init(byteBuffer: ByteBuffer(bytes: answer.body)))
}

@main
enum Api {
    static func main() async throws {
        let auth = try ZitadelAuth(
            ZitadelAuthConfig.fromEnv(), options: ZitadelAuthOptions(dialect: ZitadelV4Dialect()))
        // The audience of the token when it is not the address of the API, for example
        // the ID of a ZITADEL project.
        let audience = ProcessInfo.processInfo.environment["API_AUDIENCE"] ?? ""
        let api = try auth.resource(
            ZitadelResourceUrl("http://localhost:3001"),
            options: ZitadelProtectedResourceOptions(
                audiences: audience.isEmpty ? [] : [try ZitadelAudience(audience)],
                roles: [try ZitadelRole("admin")]))
        let allowed = ZitadelHummingbirdGuard<BasicRequestContext>(api)

        let router = Router()
        router.get("/.well-known/oauth-protected-resource") { _, _ in response(api.document.response) }
        router.get("/orders") { request, _ in
            try await allowed.protect(request) { caller in
                Response(
                    status: .ok,
                    body: .init(byteBuffer: ByteBuffer(string: "Orders of \(caller.principal?.id.value ?? "")\n")))
            }
        }
        let app = Application(router: router, configuration: .init(address: .hostname("localhost", port: 3001)))
        try await app.runService()
    }
}
