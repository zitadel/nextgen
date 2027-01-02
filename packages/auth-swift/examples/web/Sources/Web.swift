// A web application that logs users in with ZITADEL and shows a protected page.
import Foundation
import Hummingbird
import NIOCore
import ZitadelAuth
import ZitadelAuthHummingbird

private func escaped(_ value: String) -> String {
    value.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;")
        .replacingOccurrences(of: ">", with: "&gt;").replacingOccurrences(of: "\"", with: "&quot;")
        .replacingOccurrences(of: "'", with: "&#39;")
}

private func send(
    _ status: HTTPResponse.Status, _ type: String, _ body: String, keeping headers: HTTPFields = HTTPFields()
) -> Response {
    var fields = headers
    fields[.contentType] = type
    fields[.contentLength] = nil
    return Response(status: status, headers: fields, body: .init(byteBuffer: ByteBuffer(string: body)))
}

private func document(_ title: String, _ body: String) -> String {
    "<!doctype html>\n<meta charset=\"utf-8\">\n<title>\(escaped(title))</title>\n<h1>\(escaped(title))</h1>\n\(body)\n"
}

private func json(_ status: HTTPResponse.Status, _ body: [String: Any], keeping headers: HTTPFields = HTTPFields())
    -> Response
{
    let data = (try? JSONSerialization.data(withJSONObject: body)) ?? Data()
    return send(status, "application/json", String(decoding: data, as: UTF8.self), keeping: headers)
}

private func refusalMessage(_ status: Int) -> String {
    switch status {
    case 401: return "Send a valid bearer token to use this route."
    case 403: return "Your token does not have the scope or role that this route needs."
    default: return "The server could not check your access. Try again later."
    }
}

private func refused(_ answer: Response, path: String) -> Response {
    let code = answer.status.code
    let message = refusalMessage(code)
    if path.hasPrefix("/api/") {
        let body: [String: Any] = ["status": code, "message": message]
        return json(answer.status, body, keeping: answer.headers)
    }
    let page = "<p>\(escaped(message))</p>\n<p><a href=\"/\">Back to the start</a></p>"
    return send(
        answer.status, "text/html; charset=utf-8", document(answer.status.reasonPhrase, page),
        keeping: answer.headers)
}

private func protect(
    _ guardian: ZitadelHummingbirdGuard<BasicRequestContext>, _ request: Request,
    _ handler: (ZitadelGuardContext) async throws -> Response
) async throws -> Response {
    let answer = try await guardian.protect(request, handler)
    guard answer.status.code >= 400 else { return answer }
    return refused(answer, path: request.uri.path)
}

private func metadata(_ answer: ZitadelHttpResponse) -> Response {
    var headers = HTTPFields()
    for (name, value) in answer.headers {
        if let field = HTTPField.Name(name) { headers.append(HTTPField(name: field, value: value)) }
    }
    return Response(
        status: .init(code: answer.status), headers: headers, body: .init(byteBuffer: ByteBuffer(bytes: answer.body)))
}

private func listTodos(_ caller: ZitadelGuardContext) -> Response {
    let body: [String: Any] = [
        "caller": caller.principal?.id.value ?? "", "todos": ["Write the report", "Review the pull request"],
    ]
    return json(.ok, body)
}

private func adminRole(_ caller: ZitadelGuardContext) -> Response {
    let body: [String: Any] = ["caller": caller.principal?.id.value ?? "", "role": "admin"]
    return json(.ok, body)
}

@main
enum Web {
    static func main() async throws {
        let configured = ProcessInfo.processInfo.environment["APP_ORIGIN"] ?? ""
        let origin = configured.isEmpty ? "http://localhost:3000" : configured
        guard let base = URL(string: origin), let host = base.host else {
            throw ZitadelAuthError.config("APP_ORIGIN")
        }
        let port = base.port ?? (base.scheme == "https" ? 443 : 80)

        let config = try ZitadelAuthConfig.fromEnv()
        guard let secrets = config.secrets, let lifetime = config.lifetime, let clientId = config.clientId else {
            throw ZitadelAuthError.config("ZITADEL_REDIRECT_URL")
        }
        // Sessions live in a store, so that a logout message of the server can end them.
        // The memory store is for development. Use a database in production.
        let sessions = ZitadelStoredSession(
            store: ZitadelMemoryStore(), sealer: try ZitadelSealer(secrets), lifetime: lifetime,
            secure: config.redirectURL?.hasPrefix("https:") == true)
        let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(sessionSource: sessions))

        let audience = try ZitadelAudience(clientId.value)
        let apiURL = try ZitadelResourceUrl(origin + "/api")
        let todos = try auth.resource(
            apiURL,
            options: ZitadelProtectedResourceOptions(audiences: [audience], scopes: [try ZitadelScope("todos:read")]))
        let admin = try auth.resource(
            apiURL, options: ZitadelProtectedResourceOptions(audiences: [audience], roles: [try ZitadelRole("admin")]))
        let signedIn = ZitadelHummingbirdGuard<BasicRequestContext>(try auth.guards.login())
        let reports = ZitadelHummingbirdGuard<BasicRequestContext>(try auth.guards.role(try ZitadelRole("admin")))
        let todosGuard = ZitadelHummingbirdGuard<BasicRequestContext>(todos)
        let adminGuard = ZitadelHummingbirdGuard<BasicRequestContext>(admin)

        let router = Router()
        // /auth/login, the callback and logout.
        router.middlewares.add(try ZitadelHummingbirdMiddleware(auth))
        router.get("/") { request, _ in
            try await protect(signedIn, request) { caller in
                let name = escaped(caller.session?.userId.value ?? "")
                let body = "<p>Hello \(name).</p>\n"
                    + "<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>"
                return send(.ok, "text/html; charset=utf-8", document("Signed in", body))
            }
        }
        router.get("/api/todos") { request, _ in
            try await protect(todosGuard, request) { caller in listTodos(caller) }
        }
        router.get("/api/admin") { request, _ in
            try await protect(adminGuard, request) { caller in adminRole(caller) }
        }
        router.get("/reports") { request, _ in
            try await protect(reports, request) { caller in
                let name = escaped(caller.principal?.id.value ?? "")
                return send(.ok, "text/html; charset=utf-8", document("Reports", "<p>Reports for \(name).</p>"))
            }
        }
        router.get("/.well-known/oauth-protected-resource/api") { _, _ in metadata(todos.document.response) }
        let app = Application(router: router, configuration: .init(address: .hostname(host, port: port)))
        try await app.runService()
    }
}
