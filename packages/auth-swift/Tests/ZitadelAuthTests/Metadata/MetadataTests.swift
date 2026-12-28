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

    @Test(arguments: [(#"{"issuer":"x"}"#, "issuer_mismatch"), (#"{"issuer":"i"}"#, "server_refused")])
    func refusesAnotherIssuerAndAMissingTokenAddress(_ text: String, _ code: String) async {
        #expect(await errorCode { _ = try parse(text, "i") } == code)
    }

    @Test(arguments: [
        ("http://localhost:1", true), ("http://a.example", false), ("http://localhost/", true),
        ("http://127.0.0.1/", true), ("http://[::1]/", true), ("http://127.0.0.2/", false),
        ("http://app.localhost/", false),
    ])
    func allowsHttpOnlyOnLoopback(_ url: String, _ accepted: Bool) {
        #expect(isSecureURL(url) == accepted)
    }

    @Test(arguments: [
        (#"{"issuer":"https://id.example.com/"}"#, "issuer_mismatch"),
        (#"{"issuer":"https://id.example.com","token_endpoint":"http://evil.example"}"#, "server_refused"),
        (#""nope""#, "server_refused"),
    ])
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
        #expect(stored == text)
        #expect(try ZitadelServerMetadata.parse(try ZitadelJSON.parse(stored), issuer: issuerURL) == read)
    }
}

@Suite private struct AServerThatIsDownIsNotARefusal {
    @Test(arguments: [(500, "server_unavailable"), (404, "server_refused")])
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
