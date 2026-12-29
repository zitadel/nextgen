import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func MetadataVectors() async throws {
    let cases: [Vector] = [
        Vector(
            id: "v4",
            value: [
                "issuer": "https://zitadel.example.com",
                "document": [
                    "issuer": "https://zitadel.example.com",
                    "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
                    "token_endpoint": "https://zitadel.example.com/oauth/v2/token",
                    "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
                    "introspection_endpoint": "https://zitadel.example.com/oauth/v2/introspect",
                    "end_session_endpoint": "https://zitadel.example.com/oidc/v1/end_session",
                ],
                "error": nil,
            ]),
        Vector(
            id: "v5",
            value: [
                "issuer": "https://zitadel.example.com/project",
                "document": [
                    "issuer": "https://zitadel.example.com/project",
                    "authorization_endpoint": "https://zitadel.example.com/project/oauth/v2/authorize",
                    "token_endpoint": "https://zitadel.example.com/project/oauth/v2/token",
                    "jwks_uri": "https://zitadel.example.com/project/oauth/v2/keys",
                    "authorization_response_iss_parameter_supported": true,
                    "client_id_metadata_document_supported": true,
                    "code_challenge_methods_supported": ["S256"],
                ],
                "error": nil,
            ]),
        Vector(
            id: "loopback",
            value: [
                "issuer": "http://localhost:8080",
                "document": [
                    "issuer": "http://localhost:8080",
                    "authorization_endpoint": "http://localhost:8080/oauth/v2/authorize",
                    "token_endpoint": "http://localhost:8080/oauth/v2/token",
                    "jwks_uri": "http://localhost:8080/oauth/v2/keys",
                ],
                "error": nil,
            ]),
        Vector(
            id: "other issuer",
            value: [
                "issuer": "https://zitadel.example.com",
                "document": [
                    "issuer": "https://zitadel.example.com/",
                    "authorization_endpoint": "https://zitadel.example.com//oauth/v2/authorize",
                    "token_endpoint": "https://zitadel.example.com//oauth/v2/token",
                    "jwks_uri": "https://zitadel.example.com//oauth/v2/keys",
                ],
                "error": "issuer_mismatch",
            ]),
        Vector(
            id: "plain endpoint",
            value: [
                "issuer": "https://zitadel.example.com",
                "document": [
                    "issuer": "https://zitadel.example.com",
                    "authorization_endpoint": "https://zitadel.example.com/oauth/v2/authorize",
                    "token_endpoint": "http://zitadel.example.com/token",
                    "jwks_uri": "https://zitadel.example.com/oauth/v2/keys",
                ],
                "error": "server_refused",
            ]),
        Vector(
            id: "not an object",
            value: [
                "issuer": "https://zitadel.example.com",
                "document": [1],
                "error": "server_refused",
            ]),
    ]
    for one in cases {
        let code = await errorCode {
            _ = try ZitadelServerMetadata.parse(try #require(one["document"]), issuer: one["issuer"]!.string!)
        }
        #expect(code == one["error"]?.string, "\(one.id)")
    }
}

private let issuerURL = "https://id.example.com"

private func status(_ code: Int) -> ZitadelHttpResponse { ZitadelHttpResponse(status: code) }

private func refusal(_ http: any ZitadelHttpClient, _ issuer: String = "https://a.example") async -> String? {
    await errorCode { _ = try await ZitadelDiscovery(ZitadelServices(http: http)).discover(issuer) }
}

@Suite private struct DiscoverCachesAndFallsBack {
    @Test func readsTheDocumentOnce() async throws {
        let issuer = ZitadelFakeIssuer()
        let discovery = ZitadelDiscovery(issuer.services)
        _ = try await discovery.discover(issuer.issuer)
        #expect(try await discovery.discover(issuer.issuer).issuer == issuer.issuer)
        #expect(issuer.requests.count == 1)
    }

    @Test func fallsBackToTheRFC8414Address() async throws {
        let issuer = ZitadelFakeIssuer()
        issuer.answer("/.well-known/openid-configuration") { status(404) }
        let body = Data("{\"issuer\":\"\(issuer.issuer)\",\"token_endpoint\":\"\(issuer.issuer)/token\"}".utf8)
        issuer.answer("/.well-known/oauth-authorization-server") { ZitadelHttpResponse(status: 200, body: body) }
        _ = try await ZitadelDiscovery(issuer.services).discover(issuer.issuer)
    }
}

private let documentRefusals: [(String, String)] = [
    (#"{"issuer":"https://id.example.com/"}"#, "issuer_mismatch"),
    (#"{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}"#, "server_refused"),
    (#""nope""#, "server_refused"),
]

private let hostHttpCases: [(String, Bool)] = [
    ("http://localhost/", true), ("http://127.0.0.1/", true), ("http://[::1]/", true),
    ("http://127.0.0.2/", false), ("http://app.localhost/", false),
]

@Suite private struct ParseRefusals {
    private func parse(_ text: String, _ issuer: String = issuerURL) throws -> ZitadelServerMetadata {
        try ZitadelServerMetadata.parse(try ZitadelJSON.parse(text), issuer: issuer)
    }

    @Test func dropsAddressesThatAreNotSecure() throws {
        let found = try parse(
            #"{"issuer":"i","token_endpoint":"https://a/t","jwks_uri":"http://evil.example/k"}"#, "i")
        #expect(found.tokenEndpoint == "https://a/t")
        #expect(found.keysURL == nil)
    }

    @Test func reportsATrailingSlashInTheConfiguredIssuerAsAConfigurationError() throws {
        let error = #expect(throws: ZitadelAuthError.self) {
            _ = try parse(#"{"issuer":"https://id.example.com"}"#, "https://id.example.com/")
        }
        #expect(error?.code == .configInvalid)
        #expect(error?.field == "issuer")
    }

    @Test(arguments: [(#"{"issuer":"x"}"#, "issuer_mismatch"), (#"{"issuer":"i"}"#, "server_refused")])
    func refusesAnotherIssuerAndAMissingTokenAddress(_ text: String, _ code: String) async {
        #expect(await errorCode { _ = try parse(text, "i") } == code)
    }

    @Test func refusesAnotherIssuerAndAMissingTokenAddress() async throws {
        #expect(await errorCode { _ = try parse(#"{"issuer":"x"}"#, "i") } == "issuer_mismatch")
        #expect(await errorCode { _ = try parse(#"{"issuer":"i"}"#, "i") } == "server_refused")
    }

    @Test func allowsHttpOnlyOnLoopback() {
        #expect(isSecureURL("http://localhost:1"))
        #expect(!isSecureURL("http://a.example"))
    }

    @Test(arguments: hostHttpCases)
    func takesHttpOnHost(_ url: String, _ accepted: Bool) {
        #expect(isSecureURL(url) == accepted)
    }

    @Test(arguments: documentRefusals)
    func refusesTheDocument(_ text: String, _ code: String) async {
        #expect(await errorCode { _ = try parse(text) } == code)
    }
}

@Suite private struct DocumentRoundTrip {
    // The cache holds the document of the server, so the cache is the round trip.
    @Test func readsItsCachedDocumentAsTheOneOfTheServer() async throws {
        let text = """
            {"issuer":"\(issuerURL)","token_endpoint":"\(issuerURL)/token","jwks_uri":"\(issuerURL)/keys"}
            """
        let cache = try ZitadelMemoryCache()
        let http = ZitadelClosureHttpClient { _ in ZitadelHttpResponse(status: 200, body: Data(text.utf8)) }
        var services = ZitadelServices(http: http)
        services.cache = cache
        let read = try await ZitadelDiscovery(services).discover(issuerURL)
        let stored = try #require(try await cache.get("zitadel:metadata:\(issuerURL)"))
        let document = try #require(try ZitadelJSON.parse(stored).object?["document"])
        #expect(document == (try ZitadelJSON.parse(text)))
        #expect(try ZitadelServerMetadata.parse(document, issuer: issuerURL) == read)
    }
}

private let outageStatuses: [(Int, String)] = [(500, "server_unavailable"), (404, "server_refused")]

@Suite private struct AServerThatIsDownIsNotARefusal {
    @Test(arguments: outageStatuses)
    func mapsTheStatus(_ code: Int, _ expected: String) async {
        #expect(await refusal(ZitadelClosureHttpClient { _ in status(code) }) == expected)
    }

    @Test func reportsAnOutageAlthoughTheSecondAddressIsUnknown() async {
        let http = ZitadelClosureHttpClient { status($0.url.contains("openid") ? 503 : 404) }
        #expect(await refusal(http) == "server_unavailable")
    }

    @Test func mapsANetworkFailure() async {
        struct Offline: Error {}
        #expect(await refusal(ZitadelClosureHttpClient { _ in throw Offline() }) == "server_unavailable")
    }
}

private actor Server {
    private(set) var requests = 0
    private var next: @Sendable () async throws -> ZitadelHttpResponse = good

    func answer(_ answer: @escaping @Sendable () async throws -> ZitadelHttpResponse) { next = answer }

    func send() async throws -> ZitadelHttpResponse {
        requests += 1
        let answer = next
        return try await answer()
    }
}

private struct Offline: Error {}

@Sendable private func good() async throws -> ZitadelHttpResponse {
    ZitadelHttpResponse(
        status: 200, body: Data("{\"issuer\":\"\(issuerURL)\",\"token_endpoint\":\"\(issuerURL)/token\"}".utf8))
}

private struct Found {
    let server = Server()
    let clock = ZitadelFixedClock()
    let discovery: ZitadelDiscovery

    init() {
        let server = server
        let http = ZitadelClosureHttpClient { _ in try await server.send() }
        discovery = ZitadelDiscovery(ZitadelServices(http: http, clock: clock))
    }

    static func expired() async throws -> Found {
        let found = Found()
        _ = try await found.discovery.discover(issuerURL)
        found.clock.advance(3601)
        return found
    }

    func code() async -> String? {
        await errorCode { _ = try await discovery.discover(issuerURL) }
    }
}

@Suite private struct OldCopy {
    @Test(arguments: [503, 429, 0])
    func isUsedOnAndTheServerIsAskedAgainAfter30Seconds(_ code: Int) async throws {
        let found = try await Found.expired()
        await found.server.answer {
            if code == 0 { throw Offline() }
            return status(code)
        }
        #expect(await found.code() == nil)
        let asked = await found.server.requests
        found.clock.advance(29)
        #expect(await found.code() == nil)
        #expect(await found.server.requests == asked)
        found.clock.advance(1)
        await found.server.answer(good)
        #expect(await found.code() == nil)
        #expect(await found.server.requests == asked + 1)
    }

    @Test func isNotWaitedForWhileAnotherCallerRefreshes() async throws {
        let found = try await Found.expired()
        let (release, open) = AsyncStream.makeStream(of: Void.self)
        await found.server.answer {
            for await _ in release {}
            return try await good()
        }
        async let first = found.code()
        while await found.server.requests < 2 { await Task.yield() }
        #expect(await found.code() == nil)
        open.finish()
        #expect(await first == nil)
        #expect(await found.server.requests == 2)
    }

    @Test(arguments: invalidAnswers)
    func isDroppedOnAnInvalidAnswer(_ answer: Int, _ body: String, _ expected: String) async throws {
        let found = try await Found.expired()
        await found.server.answer { ZitadelHttpResponse(status: answer, body: Data(body.utf8)) }
        #expect(await found.code() == expected)
        await found.server.answer { status(503) }
        #expect(await found.code() == "server_unavailable")
    }

    @Test func isNotUsedAfter24Hours() async throws {
        let late = try await Found.expired()
        late.clock.advance(86_400 - 3601)
        await late.server.answer { status(503) }
        #expect(await late.code() == "server_unavailable")
    }

    @Test func isAbsentAtTheFirstLoadSoTheFailureIsAnError() async throws {
        let found = Found()
        await found.server.answer { status(503) }
        #expect(await found.code() == "server_unavailable")
    }
}

private let invalidAnswers: [(Int, String, String)] = [
    (200, #"{"issuer":"x"}"#, "issuer_mismatch"),
    (200, #"{"issuer":"https://id.example.com"}"#, "server_refused"),
    (200, "<html>", "server_unavailable"),
    (404, "", "server_refused"),
]

private struct FailingCache: ZitadelCache {
    func get(_ key: String) async throws -> String? { throw Offline() }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws { throw Offline() }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { throw Offline() }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws -> ZitadelAddOutcome {
        throw Offline()
    }
}

@Test private func countsAsEmptyAndTakesNothing() async throws {
    let server = Server()
    let http = ZitadelClosureHttpClient { _ in try await server.send() }
    let discovery = ZitadelDiscovery(ZitadelServices(http: http, cache: FailingCache()))
    _ = try await discovery.discover(issuerURL)
    #expect(try await discovery.discover(issuerURL).issuer == issuerURL)
    #expect(await server.requests == 2)
}

@Test(arguments: ["not JSON", #"{"until":9999999999,"document":{"issuer":"x"}}"#])
private func isReadAgainFromTheServer(_ entry: String) async throws {
    let server = Server()
    let clock = ZitadelFixedClock()
    let cache = try ZitadelMemoryCache(clock: clock)
    try await cache.put("zitadel:metadata:\(issuerURL)", entry, lifeSeconds: 60)
    let http = ZitadelClosureHttpClient { _ in try await server.send() }
    let discovery = ZitadelDiscovery(ZitadelServices(http: http, clock: clock, cache: cache))
    #expect(try await discovery.discover(issuerURL).issuer == issuerURL)
    #expect(await server.requests == 1)
}
