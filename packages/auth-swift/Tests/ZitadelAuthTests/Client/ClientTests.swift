import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let server = "https://mcp.example.com/mcp"
private let metadataURL = "https://mcp.example.com/.well-known/oauth-protected-resource/mcp"
private let callbackURL = "https://app.example.com/auth/callback"
private let allowedHosts = ["mcp.example.com", "issuer.example.com"]

private final class Held<T>: @unchecked Sendable {
    private let lock = NSLock()
    private var held: T
    init(_ value: T) { held = value }
    var value: T { lock.withLock { held } }
    @discardableResult func change<R>(_ work: (inout T) -> R) -> R { lock.withLock { work(&held) } }
}

private typealias Answer = @Sendable () async -> ZitadelHttpResponse

private let appClientCases: [Vector] = [
    Vector(
        id: "the listed origin",
        value: ["listed": ["https://mcp.example.com"], "server": "https://mcp.example.com/mcp", "used": true]),
    Vector(
        id: "a trailing slash",
        value: ["listed": ["https://mcp.example.com/"], "server": "https://mcp.example.com/mcp", "used": true]),
    Vector(
        id: "the default port",
        value: ["listed": ["https://mcp.example.com:443"], "server": "https://mcp.example.com/mcp", "used": true]),
    Vector(
        id: "another letter case",
        value: ["listed": ["https://MCP.example.com"], "server": "https://mcp.example.com/mcp", "used": true]),
    Vector(
        id: "a local server",
        value: ["listed": ["http://localhost:3000"], "server": "http://localhost:3000/mcp", "used": true]),
    Vector(id: "an empty list", value: ["listed": [], "server": "https://mcp.example.com/mcp", "used": false]),
    Vector(
        id: "another host",
        value: ["listed": ["https://mcp.example.com"], "server": "https://other.example.com/mcp", "used": false]),
    Vector(
        id: "a subdomain",
        value: ["listed": ["https://example.com"], "server": "https://mcp.example.com/mcp", "used": false]),
    Vector(
        id: "a longer host",
        value: [
            "listed": ["https://mcp.example.com"], "server": "https://mcp.example.com.other.test/mcp", "used": false,
        ]),
    Vector(
        id: "another port",
        value: ["listed": ["https://mcp.example.com"], "server": "https://mcp.example.com:8443/mcp", "used": false]),
    Vector(
        id: "another scheme",
        value: ["listed": ["https://localhost:3000"], "server": "http://localhost:3000/mcp", "used": false]),
]

private let appClientRefusedCases: [Vector] = [
    Vector(id: "empty", value: ""),
    Vector(id: "bare host", value: "mcp.example.com"),
    Vector(id: "http", value: "http://mcp.example.com"),
    Vector(id: "ftp", value: "ftp://mcp.example.com"),
    Vector(id: "path", value: "https://mcp.example.com/mcp"),
    Vector(id: "query", value: "https://mcp.example.com?a=1"),
    Vector(id: "fragment", value: "https://mcp.example.com#a"),
    Vector(id: "user info", value: "https://user@mcp.example.com"),
    Vector(id: "wildcard", value: "https://*.example.com"),
]

private func json(_ value: ZitadelJSON) -> ZitadelHttpResponse {
    var headers = ZitadelHeaders()
    headers.set("content-type", "application/json")
    return ZitadelHttpResponse(status: 200, headers: headers, body: Data(value.text().utf8))
}

private func challenge(_ status: Int, _ header: String) -> ZitadelHttpResponse {
    var headers = ZitadelHeaders()
    headers.set("www-authenticate", header)
    return ZitadelHttpResponse(status: status, headers: headers)
}

private func metadata(_ issuer: String, _ extra: ZitadelJSONObject = ZitadelJSONObject()) -> ZitadelJSON {
    var out = ZitadelJSONObject([
        ("issuer", .string(issuer)), ("authorization_endpoint", .string("\(issuer)/authorize")),
        ("token_endpoint", .string("\(issuer)/token")), ("code_challenge_methods_supported", ["S256"]),
        ("scopes_supported", ["offline_access"]),
    ])
    for (name, value) in extra { out[name] = value }
    return .object(out)
}

/// A memory store that shows what was written.
private actor Spy: ZitadelTokenStore {
    private let next: ZitadelMemoryTokenStore
    private(set) var written: [(key: String, value: String)] = []
    init(_ clock: any ZitadelClock) { next = ZitadelMemoryTokenStore(clock: clock) }
    func get(_ key: String) async throws -> String? { await next.get(key) }
    func take(_ key: String) async throws -> String? { await next.take(key) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        written.append((key, value))
        await next.put(key, value, lifeSeconds: lifeSeconds)
    }
}

private struct Setup: Sendable {
    let issuer: ZitadelFakeIssuer
    let auth: ZitadelAuth
    let store: Spy
    let client: ZitadelMcpClient
    let answers: Held<[Answer]>
    let sent: Held<[ZitadelHttpRequest]>

    init(
        _ options: ZitadelMcpClientOptions = ZitadelMcpClientOptions(), extra: ZitadelJSONObject = ZitadelJSONObject(),
        published: String = server, offered: ZitadelJSON = ["a"], allowed: [String] = allowedHosts
    ) throws {
        let issuer = ZitadelFakeIssuer()
        let answers = Held<[Answer]>([])
        let sent = Held<[ZitadelHttpRequest]>([])
        let http = ZitadelClosureHttpClient { request in
            let url = ZitadelURL(request.url)
            if request.url == metadataURL {
                return json(
                    .object(
                        ZitadelJSONObject([
                            ("resource", .string(published)), ("authorization_servers", ZitadelJSON([issuer.issuer])),
                            ("scopes_supported", offered),
                        ])))
            }
            if url?.origin == "https://mcp.example.com" {
                sent.change { $0.append(request) }
                if request.headers["authorization"] == nil {
                    return challenge(401, "Bearer resource_metadata=\"\(metadataURL)\"")
                }
                let next = answers.change { $0.isEmpty ? nil : $0.removeFirst() }
                if let next { return await next() }
                return ZitadelHttpResponse(status: 200, body: Data("ok".utf8))
            }
            if url?.path == "/.well-known/oauth-authorization-server" { return json(metadata(issuer.issuer, extra)) }
            return try await issuer.send(request)
        }
        // The test hosts have no address, so they are named as allowed.
        auth = try ZitadelAuth(
            issuer.config(),
            options: ZitadelAuthOptions(
                services: ZitadelServices(http: http, clock: issuer.clock), allowedPrivateHosts: allowed))
        store = Spy(issuer.clock)
        var options = options
        options.store = store
        options.appClientServers = ["https://mcp.example.com"]
        client = try ZitadelMcpClient(auth, options)
        self.issuer = issuer
        self.answers = answers
        self.sent = sent
    }

    func answer(_ response: ZitadelHttpResponse) { answers.change { $0.append { response } } }

    func callback(_ url: ZitadelURL, _ query: String = "code=c") -> ZitadelHttpRequest {
        ZitadelHttpRequest(url: "\(callbackURL)?\(query)&state=\(url.queryValue("state") ?? "")")
    }

    func target() throws -> ZitadelResourceUrl { try ZitadelResourceUrl(server) }

    /// Connects, logs in and gives the client of the server.
    func login() async throws -> any ZitadelHttpClient {
        let url = try await loginURL { _ = try await client.connect(try target(), owner: "ada") }
        _ = try await client.finish(callback(url), owner: "ada")
        return try await client.connect(try target(), owner: "ada")
    }

    func grants(_ type: String) -> [ZitadelFakeRequest] { issuer.requests.filter { $0.value("grant_type") == type } }

    func record(_ value: String) throws -> ZitadelJSON {
        let sealer = try ZitadelSealer(auth.config.secrets ?? [])
        return try ZitadelJSON.parse(try #require(sealer.open("mcp-client", value)))
    }
}

private func loginURL(_ work: () async throws -> Void) async throws -> ZitadelURL {
    do {
        try await work()
    } catch let error as ZitadelAuthError where error.code == .loginRequired {
        let location = error.loginURL ?? ""
        return try #require(ZitadelURL(location))
    }
    Issue.record("no login needed")
    throw ZitadelAuthError(.loginRequired)
}

private func refusal(_ work: () async throws -> Void) async -> ZitadelAuthError? {
    do {
        try await work()
        return nil
    } catch {
        return error as? ZitadelAuthError
    }
}

private func get(_ url: String = server) -> ZitadelHttpRequest { ZitadelHttpRequest(url: url) }

@Suite private struct ConnectLogsInAndCallsTheServer {
    @Test func asksForALoginWithPKCEResourceAndTheScopesOfTheServer() async throws {
        let setup = try Setup()
        let url = try await loginURL { _ = try await setup.client.connect(try setup.target(), owner: "ada") }
        #expect(url.queryValue("resource") == server)
        #expect(url.queryValue("code_challenge_method") == "S256")
        #expect(url.queryValue("scope") == "a offline_access")
        #expect(url.queryValue("client_id") == "client-1")
    }

    @Test func sendsTheTokenOfTheOwnerAfterTheLogin() async throws {
        let setup = try Setup()
        let http = try await setup.login()
        #expect(try await http.send(get()).text == "ok")
        #expect(setup.sent.value.last?.headers["authorization"]?.hasPrefix("Bearer ") == true)
        #expect(setup.issuer.requests.first { $0.url.path == "/token" }?.value("resource") == server)
    }

    @Test func completesALoginOnceAndOnlyForItsOwner() async throws {
        let setup = try Setup()
        let url = try await loginURL { _ = try await setup.client.connect(try setup.target(), owner: "ada") }
        for owner in ["eve", "ada"] {
            let error = await refusal { _ = try await setup.client.finish(setup.callback(url), owner: owner) }
            #expect(error?.code == .callbackInvalid)
        }
    }

    @Test func refusesAnAnswerOfAnotherIssuer() async throws {
        let setup = try Setup()
        let url = try await loginURL { _ = try await setup.client.connect(try setup.target(), owner: "ada") }
        let answer = setup.callback(url, "code=c&iss=https://evil.example")
        let error = await refusal { _ = try await setup.client.finish(answer, owner: "ada") }
        #expect(error?.code == .issuerMismatch)
    }

    @Test func haveTheFormAndTheKeysThatAllLibrariesShare() async throws {
        let setup = try Setup()
        _ = try await setup.login()
        let written = await setup.store.written
        #expect(written.allSatisfy { $0.key.wholeMatch(of: /zitadel:mcp:[0-9a-f]{64}/) != nil })
        let records = try written.map { try setup.record($0.value) }
        for record in records {
            #expect(record["owner"]?.string == "ada")
            #expect(record["server"]?.string == server)
            #expect(record["issuer"]?.string == setup.auth.config.issuer.value)
        }
        let attempt = try #require(records.first)
        let grant = try #require(records.dropFirst().first)
        #expect(attempt["verifier"]?.string != nil)
        #expect(grant["clientId"]?.string == "client-1")
        #expect(grant["access"]?.string != nil)
        #expect(grant["expires"]?.int != nil)
        #expect(grant["verifier"] == nil)
    }

    @Test func sendsATokenOfTheClientCredentialsGrant() async throws {
        let setup = try Setup()
        let http = try await setup.client.connectService(try setup.target())
        #expect(try await http.send(get()).status == 200)
        #expect(setup.grants("client_credentials").count == 1)
        #expect(setup.sent.value.last?.headers["authorization"]?.hasPrefix("Bearer ") == true)
    }

    @Test(arguments: [(nil, "a b c"), (["b", "team:t"], "b team:t"), ([], "")])
    func takesTheScopesOfTheServer(_ listed: [String]?, _ expected: String) async throws {
        let offered: ZitadelJSON = [
            "a b", "urn:zitadel:iam:org:project:id:x:aud", "URN:Zitadel:x", "team:t", "c IdP:g", 7,
        ]
        let scopes = try listed?.map { try ZitadelScope($0) }
        let setup = try Setup(ZitadelMcpClientOptions(serverScopes: scopes), offered: offered)
        let url = try await loginURL { _ = try await setup.client.connect(try setup.target(), owner: "ada") }
        #expect(url.queryValue("scope") == "\(expected) offline_access".trimmingCharacters(in: .whitespaces))
        _ = try await setup.client.connectService(try setup.target()).send(get())
        #expect((setup.grants("client_credentials").first?.value("scope") ?? "") == expected)
    }
}

private let elsewhereURLs = ["https://evil.example/mcp", "https://mcp.example.com/mcpx"]

private let encodedPaths = ["..%2fadmin", "%2e%2e%2fadmin", "..%5Cadmin", "a%2Fb"]

@Suite private struct TheTokenStaysBelowTheServerAddress {
    @Test(arguments: elsewhereURLs)
    func neverSendsTheTokenElsewhere(_ url: String) async throws {
        try await assertRefusedWithoutSending(url)
    }

    @Test(arguments: encodedPaths)
    func neverSendsTheTokenToTheEncodedPath(_ path: String) async throws {
        try await assertRefusedWithoutSending("\(server)/\(path)")
    }

    private func assertRefusedWithoutSending(_ url: String) async throws {
        let setup = try Setup()
        let http = try await setup.login()
        let before = setup.sent.value.count
        let error = await refusal { _ = try await http.send(get(url)) }
        #expect(error?.code == .configInvalid)
        #expect(setup.sent.value.count == before)
    }

    @Test func takesAServerThatPublishesItsAddressWithTheDefaultPort() async throws {
        let setup = try Setup(published: "https://mcp.example.com:443/mcp")
        _ = try await loginURL { _ = try await setup.client.connect(try setup.target(), owner: "ada") }
    }

    @Test(arguments: ["https://mcp.example.com:8443/mcp", "not an address"])
    func refusesAServerThatPublishesTheAddress(_ published: String) async throws {
        let setup = try Setup(published: published)
        let error = await refusal { _ = try await setup.client.connect(try setup.target(), owner: "ada") }
        #expect(error?.code == .serverRefused)
    }

    @Test func sendsTheTokenToNoOtherAddress() async throws {
        let setup = try Setup()
        let http = try await setup.client.connectService(try setup.target())
        let error = await refusal { _ = try await http.send(get("https://other.example.com/")) }
        #expect(error?.code == .configInvalid)
    }
}

private let stepUp = "Bearer error=\"insufficient_scope\", scope=\"a b\""

@Suite private struct RenewalAndStepUps {
    @Test func renewsBeforeExpiryAndAfterInvalidToken() async throws {
        let setup = try Setup()
        let http = try await setup.login()
        setup.issuer.clock.advance(280)
        _ = try await http.send(get())
        setup.answer(challenge(401, "Bearer error=\"invalid_token\""))
        #expect(try await http.send(get()).text == "ok")
        #expect(setup.grants("refresh_token").count == 2)
    }

    @Test func startsANewLoginWithTheLargerScopeAtMostTwice() async throws {
        let setup = try Setup()
        let http = try await setup.login()
        for _ in 0..<3 { setup.answer(challenge(403, stepUp)) }
        let url = try await loginURL { _ = try await http.send(get()) }
        #expect(url.queryValue("scope") == "a offline_access b")
        _ = try await loginURL { _ = try await http.send(get()) }
        let error = await refusal { _ = try await http.send(get()) }
        #expect(error?.code == .permissionMissing)
    }

    @Test func keepsATokenThatWasRenewedWhileACallWasRunning() async throws {
        let setup = try Setup()
        let http = try await setup.login()
        setup.answer(challenge(403, stepUp))
        _ = try await loginURL { _ = try await http.send(get()) }
        let (arrived, arrive) = AsyncStream.makeStream(of: Void.self)
        let (released, release) = AsyncStream.makeStream(of: Void.self)
        setup.answers.change {
            $0.append {
                arrive.finish()
                for await _ in released {}
                return ZitadelHttpResponse(status: 200)
            }
        }
        let pending = Task { try await http.send(get()) }
        for await _ in arrived {}
        setup.issuer.clock.advance(3600)
        _ = try await http.send(get())
        release.finish()
        _ = try await pending.value
        let refreshed = setup.grants("refresh_token")
        #expect(refreshed.count == 1)
        let saved = try setup.record(try #require(await setup.store.written.last).value)
        #expect(saved["stepUps"] == nil)
        #expect(saved["refresh"]?.string != refreshed.first?.value("refresh_token"))
    }

    @Test func getsANewTokenOnceForInvalidToken() async throws {
        let setup = try Setup()
        let http = try await setup.client.connectService(try setup.target())
        setup.answer(challenge(401, "Bearer error=\"invalid_token\""))
        #expect(try await http.send(get()).status == 200)
        #expect(setup.issuer.requests.filter { $0.url.path == "/token" }.count == 2)
    }

    @Test func givesPermissionMissingBecauseAJobCannotLogInAgain() async throws {
        let setup = try Setup()
        let http = try await setup.client.connectService(try setup.target())
        setup.answer(challenge(403, "Bearer error=\"insufficient_scope\""))
        let error = await refusal { _ = try await http.send(get()) }
        #expect(error?.code == .permissionMissing)
    }

    @Test func dropsAReservedScopeOfAChallenge() async throws {
        let setup = try Setup()
        let http = try await setup.login()
        setup.answer(challenge(403, "Bearer error=\"insufficient_scope\", scope=\"a urn:zitadel:x b\""))
        let url = try await loginURL { _ = try await http.send(get()) }
        #expect(url.queryValue("scope") == "a offline_access b")
    }
}

private struct OwnStore: ZitadelTokenStore {
    func get(_ key: String) async throws -> String? { nil }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {}
    func take(_ key: String) async throws -> String? { nil }
}

private struct RefusedConnect: Sendable {
    let options: ZitadelMcpClientOptions
    let extra: ZitadelJSONObject
    let allowed: [String]
    let target: String
    let code: ZitadelErrorCode
}

private func noPKCE() -> ZitadelJSONObject { ZitadelJSONObject([("code_challenge_methods_supported", [])]) }

private let refusedConnects: [RefusedConnect] = [
    RefusedConnect(
        options: ZitadelMcpClientOptions(allowedIssuers: []), extra: ZitadelJSONObject(), allowed: allowedHosts,
        target: server, code: .issuerNotAllowed),
    RefusedConnect(
        options: ZitadelMcpClientOptions(), extra: noPKCE(), allowed: allowedHosts, target: server,
        code: .serverRefused),
    RefusedConnect(
        options: ZitadelMcpClientOptions(), extra: ZitadelJSONObject(), allowed: [],
        target: "https://127.0.0.1/mcp", code: .serverRefused),
]

private let startRefusals: [(ZitadelMcpClientOptions, String)] = [
    (ZitadelMcpClientOptions(registrations: []), "registrations"),
    (ZitadelMcpClientOptions(redirectURL: "http://app.example.com/cb"), "redirectUrl"),
]

@Suite private struct ConnectRefusesPrivateAndPlainAddresses {
    @Test(arguments: refusedConnects)
    func failsWithTheOptionsAndTheExtraByTheCode(_ one: RefusedConnect) async throws {
        let setup = try Setup(one.options, extra: one.extra, allowed: one.allowed)
        let error = await refusal {
            _ = try await setup.client.connect(try ZitadelResourceUrl(one.target), owner: "ada")
        }
        #expect(error?.code == one.code)
    }

    @Test func refusesANameThatDoesNotResolve() async throws {
        let setup = try Setup(allowed: [])
        let error = await refusal {
            _ = try await setup.client.connect(try ZitadelResourceUrl("https://nowhere.invalid/mcp"), owner: "ada")
        }
        #expect(error?.code == .serverRefused)
    }

    @Test(arguments: startRefusals)
    func refusesToStartWithTheOptions(_ options: ZitadelMcpClientOptions, _ field: String) async {
        let error = await refusal { _ = try Setup(options) }
        #expect(error?.field == field)
    }

    @Test func refusesARedirectAddressWithAFragment() async {
        let error = await refusal { _ = try Setup(ZitadelMcpClientOptions(redirectURL: "\(callbackURL)#part")) }
        #expect(error?.field == "redirectUrl")
    }

    @Test func needsSecretsForAStoreOfTheApplication() async throws {
        let issuer = ZitadelFakeIssuer()
        var config = try issuer.config()
        config.secrets = nil
        config.redirectURL = nil
        config.lifetime = nil
        let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: issuer.services))
        let error = await refusal {
            _ = try ZitadelMcpClient(auth, ZitadelMcpClientOptions(store: OwnStore(), redirectURL: callbackURL))
        }
        #expect(error?.field == "secrets")
        _ = try ZitadelMcpClient(
            auth, ZitadelMcpClientOptions(store: ZitadelMemoryTokenStore(), redirectURL: callbackURL))
    }
}

private final class Warned: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var fields: [String] { lock.withLock { found } }
    func add(_ event: ZitadelEvent) {
        guard event.name == "warn" else { return }
        lock.withLock { found.append(event.attributes["field"] ?? "") }
    }
}

@Suite private struct OnlyPublicAddressesAreDialed {
    // A literal address takes the same check as the answer of a name lookup.
    @Test(arguments: [
        "127.0.0.1", "[::1]", "169.254.169.254", "10.0.0.1", "100.100.100.200", "0.0.0.0", "[::ffff:127.0.0.1]",
        "[64:ff9b::a9fe:a9fe]", "[64:ff9b:1::a00:1]", "[2002:7f00:1::]", "[::127.0.0.1]", "198.18.0.1",
        "198.19.255.1", "192.0.0.192", "240.0.0.1", "[2001::1]",
    ])
    func refusesAPrivateAddress(_ host: String) async throws {
        let issuer = ZitadelFakeIssuer()
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
        let client = try ZitadelMcpClient(auth, ZitadelMcpClientOptions(store: ZitadelMemoryTokenStore()))
        let error = await refusal {
            _ = try await client.connect(try ZitadelResourceUrl("https://\(host)/mcp"), owner: "ada")
        }
        #expect(error?.code == .serverRefused)
        #expect(issuer.requests.isEmpty)
    }

    @Test func warnsThatTokensWithoutAStoreAreLostOnARestart() throws {
        let issuer = ZitadelFakeIssuer()
        let warned = Warned()
        let services = ZitadelServices(http: issuer, clock: issuer.clock, observer: { warned.add($0) })
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: services))
        _ = try ZitadelMcpClient(auth)
        #expect(warned.fields == ["store"])
    }
}

@Suite private struct AppClientServerVectors {
    private func client(_ listed: [String], _ server: String) throws -> ZitadelMcpClient {
        let issuer = ZitadelFakeIssuer()
        let target = try #require(ZitadelURL(server))
        let http = ZitadelClosureHttpClient { request in
            let url = ZitadelURL(request.url)
            if url?.path.hasPrefix("/.well-known/oauth-protected-resource") == true {
                return json(
                    .object(
                        ZitadelJSONObject([
                            ("resource", .string(server)), ("authorization_servers", ZitadelJSON([issuer.issuer])),
                        ])))
            }
            if url?.origin == target.origin { return ZitadelHttpResponse(status: 401) }
            if url?.path == "/.well-known/oauth-authorization-server" { return json(metadata(issuer.issuer)) }
            return try await issuer.send(request)
        }
        let auth = try ZitadelAuth(
            issuer.config(),
            options: ZitadelAuthOptions(
                services: ZitadelServices(http: http, clock: issuer.clock),
                allowedPrivateHosts: [target.host, "issuer.example.com"]))
        return try ZitadelMcpClient(
            auth,
            ZitadelMcpClientOptions(
                store: ZitadelMemoryTokenStore(clock: issuer.clock), appClientServers: listed))
    }

    @Test(arguments: appClientCases)
    func usesTheOwnClientOnlyForAListedServer(_ one: Vector) async throws {
        let listed = one["listed"]?.strings ?? []
        let url = one["server"]?.string ?? ""
        let used = one["used"]?.bool == true
        let client = try client(listed, url)
        let error = await refusal { _ = try await client.connect(try ZitadelResourceUrl(url), owner: "ada") }
        #expect(error?.code == (used ? .loginRequired : .serverRefused))
        if used { #expect(ZitadelURL(error?.loginURL ?? "")?.queryValue("client_id") == "client-1") }
    }

    @Test(arguments: appClientRefusedCases)
    func refusesTheEntry(_ one: Vector) async throws {
        let error = await refusal { _ = try client([one.value.string ?? ""], server) }
        #expect(error?.field == "appClientServers")
    }
}
