// An application on a local port that logs in at one issuer of the mock server.
import Foundation
import HTTPTypes
import Hummingbird
import NIOCore
import ZitadelAuth
import ZitadelAuthHummingbird
import ZitadelAuthTestKit

#if canImport(Darwin)
    import Darwin
#else
    import Glibc
#endif

let api = "https://orders.example.com"
let billing = "https://billing.example.com"
let seal = "0123456789abcdef0123456789abcdef"

private let image = "ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5"
private let mockConfig = URL(fileURLWithPath: #filePath)
    .deletingLastPathComponent().appendingPathComponent("../Fixtures/navikt/config.json").standardized

/// A value that several tasks read and change.
final class Locked<Value>: @unchecked Sendable {
    private let lock = NSLock()
    private var stored: Value
    init(_ value: Value) { stored = value }
    var value: Value { lock.withLock { stored } }
    @discardableResult
    func change<Result>(_ work: (inout Value) -> Result) -> Result { lock.withLock { work(&stored) } }
}

private let container = Locked<String?>(nil)

private func docker(_ arguments: [String]) throws -> String {
    let process = Process()
    let out = Pipe()
    process.executableURL = URL(fileURLWithPath: "/usr/bin/env")
    process.arguments = ["docker"] + arguments
    process.standardOutput = out
    try process.run()
    let data = out.fileHandleForReading.readDataToEndOfFile()
    process.waitUntilExit()
    guard process.terminationStatus == 0 else { throw ZitadelAuthError.config("docker \(arguments.first ?? "")") }
    return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
}

// One container for the whole run, removed when the process ends.
private let mockServer = Task<String, any Error> {
    var server = ProcessInfo.processInfo.environment["ZITADEL_MOCK_URL"] ?? ""
    if server.isEmpty {
        let id = try docker([
            "run", "-d", "--rm", "-p", "127.0.0.1::8080", "-e", "JSON_CONFIG_PATH=/config.json", "-v",
            "\(mockConfig.path):/config.json:ro", image,
        ])
        container.change { $0 = id }
        atexit { if let id = container.value { _ = try? docker(["rm", "-f", id]) } }
        let port = try docker(["port", id, "8080/tcp"]).split(separator: "\n")[0].split(separator: ":").last!
        server = "http://127.0.0.1:\(port)"
    }
    let ready = ZitadelHttpRequest(url: "\(server)/zitadel/.well-known/openid-configuration", timeout: 2)
    for _ in 0..<200 {
        if (try? await ZitadelURLSessionClient().send(ready))?.ok == true { return server }
        try await Task.sleep(for: .milliseconds(300))
    }
    throw ZitadelAuthError(.serverUnavailable)
}

func mock() async throws -> String { try await mockServer.value }

/// Stands between the application and the server.
struct Faults: ZitadelHttpClient {
    struct State {
        var renewals = 0
        var discoveries = 0
        var revocations = 0
        var tokenRequests = 0
        var refuseRevoke = false
        var refuse = false
        var down = false
        var code = "invalid_grant"
    }
    let state: Locked<State>

    init(code: String = "invalid_grant") { state = Locked(State(code: code)) }

    func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        if request.address?.path.hasSuffix("/.well-known/openid-configuration") == true {
            state.change { $0.discoveries += 1 }
        }
        if state.value.down { throw URLError(.cannotConnectToHost) }
        if request.address?.path.hasSuffix("/revoke") == true {
            state.change { $0.revocations += 1 }
            if state.value.refuseRevoke {
                return ZitadelHttpResponse(
                    status: 400, headers: ["content-type": "application/json"],
                    body: Data(#"{"error":"unsupported_token_type"}"#.utf8))
            }
        }
        if request.method == "POST", request.address?.path.hasSuffix("/token") == true {
            state.change { $0.tokenRequests += 1 }
            if String(decoding: request.body, as: UTF8.self).contains("grant_type=refresh_token") {
                state.change { $0.renewals += 1 }
            }
            let now = state.value
            if now.refuse {
                return ZitadelHttpResponse(
                    status: 400, headers: ["content-type": "application/json"],
                    body: Data(#"{"error":"\#(now.code)"}"#.utf8))
            }
        }
        return try await ZitadelURLSessionClient().send(request)
    }
}

/// The cookies of one browser.
final class Jar: Sendable {
    let cookies = Locked<[String: String]>([:])

    var header: String {
        cookies.value.sorted { $0.key < $1.key }.map { "\($0.key)=\($0.value)" }.joined(separator: "; ")
    }

    func keep(_ values: [String]) {
        for value in values {
            let pair = value.split(separator: ";", maxSplits: 1)[0]
            guard let equals = pair.firstIndex(of: "=") else { continue }
            let name = String(pair[..<equals])
            let content = String(pair[pair.index(after: equals)...])
            let ended = content.isEmpty || value.lowercased().contains("max-age=0")
            cookies.change { $0[name] = ended ? nil : content }
        }
    }
}

struct Answer {
    var status: Int
    var headers: ZitadelHeaders
    var text: String
    /// The last address that was asked.
    var url: String
    var location: String? { headers["location"] }
}

typealias Page = @Sendable (Request) async throws -> Response

func text(_ body: String, _ headers: [(String, String)] = [], status: Int = 200) -> Response {
    var fields = HTTPFields()
    for (name, value) in headers { fields.append(HTTPField(name: HTTPField.Name(name)!, value: value)) }
    return Response(status: .init(code: status), headers: fields, body: .init(byteBuffer: ByteBuffer(string: body)))
}

private func incoming(_ request: Request) async throws -> ZitadelHttpRequest {
    var copy = request
    let body = try await copy.collectBody(upTo: 1024 * 1024)
    var headers = ZitadelHeaders()
    for field in request.headers { headers.add(field.name.rawName, field.value) }
    let authority = request.head.authority ?? ""
    headers.set("host", authority)
    return ZitadelHttpRequest(
        method: request.method.rawValue, url: "http://\(authority)\(request.head.path ?? "/")", headers: headers,
        body: Data(body.readableBytesView))
}

/// A page that reads and writes the types of the library.
func raw(_ handler: @escaping @Sendable (ZitadelHttpRequest) async throws -> ZitadelHttpResponse) -> Page {
    { request in
        let answer = try await handler(try await incoming(request))
        var fields = HTTPFields()
        for (name, value) in answer.headers { fields.append(HTTPField(name: HTTPField.Name(name)!, value: value)) }
        return Response(
            status: .init(code: answer.status), headers: fields,
            body: .init(byteBuffer: ByteBuffer(bytes: answer.body)))
    }
}

private struct Server: HTTPResponder {
    let auth: Locked<ZitadelHummingbirdMiddleware<BasicRequestContext>?>
    let pages: Locked<[String: Page]>

    func respond(to request: Request, context: BasicRequestContext) async throws -> Response {
        guard let auth = auth.value else { return Response(status: .serviceUnavailable) }
        return try await auth.handle(request, context: context) { request, _ in
            let path = request.uri.path
            let found = pages.value
            let page = found[path] ?? (path.hasPrefix("/.well-known/") ? found["/.well-known/"] : nil)
            return try await page?(request) ?? Response(status: .notFound)
        }
    }
}

struct App: Sendable {
    let server: String
    let url: String
    let auth: ZitadelAuth
    let jar = Jar()
    private let pages: Locked<[String: Page]>

    static func start(_ issuer: String = "zitadel", options: ZitadelAuthOptions = ZitadelAuthOptions()) async throws
        -> App
    {
        let server = try await mock()
        let pages = Locked<[String: Page]>([:])
        let middleware = Locked<ZitadelHummingbirdMiddleware<BasicRequestContext>?>(nil)
        let (ports, port) = AsyncStream<Int>.makeStream()
        let web = Application(
            responder: Server(auth: middleware, pages: pages),
            configuration: .init(address: .hostname("127.0.0.1", port: 0)),
            onServerRunning: { channel in port.yield(channel.localAddress?.port ?? 0) })
        Task { try await web.runService() }
        var waiting = ports.makeAsyncIterator()
        let url = "http://127.0.0.1:\(await waiting.next() ?? 0)"
        let config = ZitadelAuthConfig(
            issuer: try ZitadelIssuer("\(server)/\(issuer)"), clientId: try ZitadelClientId("test-client"),
            clientSecret: try ZitadelSecret("test-client-secret"), redirectURL: "\(url)/auth/callback",
            secrets: [try ZitadelSecret(seal)], lifetime: try lifetime())
        var options = options
        if options.dialect == nil { options.dialect = ZitadelV4Dialect() }
        let auth = try ZitadelAuth(config, options: options)
        let adapter = try ZitadelHummingbirdMiddleware<BasicRequestContext>(auth)
        middleware.change { $0 = adapter }
        return App(server: server, url: url, auth: auth, pages: pages)
    }

    private init(server: String, url: String, auth: ZitadelAuth, pages: Locked<[String: Page]>) {
        self.server = server
        self.url = url
        self.auth = auth
        self.pages = pages
    }

    func page(_ path: String, _ handler: @escaping Page) { pages.change { $0[path] = handler } }

    /// A page behind a guard of the adapter.
    func guarded(
        _ path: String, _ guardian: any ZitadelGuardInterface,
        _ handler: @escaping @Sendable (ZitadelGuardContext) async throws -> Response
    ) {
        let protected = ZitadelHummingbirdGuard<BasicRequestContext>(guardian)
        page(path) { request in try await protected.protect(request, handler) }
    }

    /// Answers with the user of the session and their access token.
    func protect(_ path: String = "/orders", _ guardian: (any ZitadelGuardInterface)? = nil) throws {
        guarded(path, try guardian ?? auth.guards.login()) { caller in
            text(
                caller.session?.userId.value ?? "",
                [("x-token", try caller.session?.accessToken().reveal() ?? "")])
        }
    }

    /// One request, without cookies unless a jar or a header gives them.
    func send(
        _ path: String, method: String = "GET", headers: [(String, String)] = [], follow: Bool = false,
        jar: Jar? = nil, body: String = ""
    ) async throws -> Answer {
        var address = path.hasPrefix("http") ? path : url + path
        var method = method
        for _ in 0..<10 {
            var fields = ZitadelHeaders(headers)
            let own = address.hasPrefix(url + "/")
            if own, let jar, !jar.header.isEmpty { fields.set("cookie", jar.header) }
            let response = try await ZitadelURLSessionClient().send(
                ZitadelHttpRequest(
                    method: method, url: address, headers: fields,
                    body: method == "POST" ? Data(body.utf8) : Data(), timeout: 20))
            if own { jar?.keep(response.headers.values("set-cookie")) }
            guard follow, (300..<400).contains(response.status), let next = response.headers["location"] else {
                return Answer(status: response.status, headers: response.headers, text: response.text, url: address)
            }
            address = next.hasPrefix("/") ? URL(string: next, relativeTo: URL(string: address))!.absoluteString : next
            method = "GET"
        }
        throw ZitadelAuthError(.tryAgain)
    }

    /// As a browser: with its cookies, following redirects.
    func get(_ path: String) async throws -> Answer {
        try await send(path, headers: [("accept", "text/html")], follow: true, jar: jar)
    }

    /// Follows a login up to the address that leads back to the application.
    func callback(_ path: String = "/orders") async throws -> String {
        var location = path
        while !location.contains("/auth/callback") {
            let next = try await send(location, headers: [("accept", "text/html")], jar: jar).location
            guard let next else { throw ZitadelAuthError(.loginRefused) }
            location = next
        }
        return location
    }
}

func lifetime() throws -> ZitadelLifetime {
    try ZitadelFakeIssuer().config().lifetime ?? ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400)
}

/// An application with stored sessions.
func stored() async throws -> App {
    let source = ZitadelStoredSession(
        store: ZitadelMemoryStore(), sealer: try ZitadelSealer([ZitadelSecret(seal)]), lifetime: try lifetime(),
        secure: false)
    return try await App.start(options: ZitadelAuthOptions(sessionSource: source))
}

/// The options of an application that sends its calls through `http`.
func through(_ http: any ZitadelHttpClient) -> ZitadelAuthOptions {
    ZitadelAuthOptions(services: ZitadelServices(http: http))
}

/// The code of the library error that `work` throws, or `nil`.
func errorCode(_ work: () async throws -> Void) async -> ZitadelErrorCode? {
    do {
        try await work()
        return nil
    } catch {
        return (error as? ZitadelAuthError)?.code
    }
}

/// The address with other query values; `nil` removes one.
func changed(_ address: String, _ changes: [String: String?]) -> String {
    var parts = URLComponents(string: address)!
    var items = parts.queryItems ?? []
    for (name, value) in changes {
        items.removeAll { $0.name == name }
        if let value { items.append(URLQueryItem(name: name, value: value)) }
    }
    parts.queryItems = items
    return parts.string!
}

func query(_ address: String, _ name: String) -> String? {
    URLComponents(string: address)?.queryItems?.first { $0.name == name }?.value
}

/// The code with which a resource refuses a token, or `nil` when it accepts it.
func refused(_ resource: ZitadelProtectedResource, _ token: String) async -> ZitadelErrorCode? {
    await resource.decide(
        ZitadelHttpRequest(url: "\(api)/x", headers: ["authorization": "Bearer \(token)"])
    ).refusal?.code
}
