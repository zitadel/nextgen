import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private struct Asking {
    let issuer: ZitadelFakeIssuer
    let endpoint: ZitadelMcpEndpoint
    let name: String
    // The error of the last question.
    let refused = Box<ZitadelAuthError?>(nil)

    init(
        path: String = "/connect/google", message: String = "Connect first.", ttlSeconds: Int? = nil,
        issuerName: String? = nil, cache: (any ZitadelCache)? = nil
    ) throws {
        let asker = Box<ZitadelMcpEndpoint?>(nil)
        let refused = self.refused
        let handler = ClosureMcpHandler { request, authInfo in
            let asked = try ZitadelJSON.parse(request.body)
            var result: ZitadelJSON = ["tools": [["name": "connect"]]]
            if asked["method"]?.string == "tools/call", let endpoint = asker.value {
                let context = ZitadelToolContext(
                    requestId: asked["id"] ?? .null, authInfo: authInfo,
                    envelope: asked["params"]?["_meta"])
                let question = ZitadelUrlQuestion(path: path, message: message, ttlSeconds: ttlSeconds)
                do {
                    switch try await endpoint.askURL(context, question) {
                    case .answered: result = ["content": [["type": "text", "text": "connected"]]]
                    case .unanswered(let unanswered): result = unanswered
                    }
                } catch let error as ZitadelAuthError {
                    refused.change { $0 = error }
                    result = ["isError": true]
                }
            }
            var headers = ZitadelHeaders()
            headers.set("content-type", "application/json")
            var answer = ZitadelJSONObject([("jsonrpc", "2.0")])
            answer["id"] = asked["id"] ?? .null
            answer["result"] = result
            return ZitadelHttpResponse(
                status: 200, headers: headers, body: Data(ZitadelJSON.object(answer).text().utf8))
        }
        let app = try McpApp(
            handler, services: { services in if let cache { services.cache = cache } }, issuerName: issuerName)
        issuer = app.issuer
        endpoint = app.endpoint
        name = issuerName ?? app.issuer.issuer
        asker.change { $0 = app.endpoint }
    }

    func call(_ capabilities: ZitadelJSON = ["elicitation": ["url": [:]]]) async throws -> ZitadelJSON {
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/json")
        let claims = ZitadelJSONObject([("sub", "ada"), ("iss", .string(name))])
        headers.set("authorization", "Bearer \(try await issuer.token(claims))")
        headers.set("mcp-protocol-version", "2026-07-28")
        let body = message(
            "tools/call",
            [
                "name": "connect", "arguments": [:],
                "_meta": ["io.modelcontextprotocol/clientCapabilities": capabilities],
            ])
        let response = await endpoint.fetch(
            ZitadelHttpRequest(method: "POST", url: mcpURL, headers: headers, body: Data(body.utf8)))
        return try #require(try ZitadelJSON.parse(response.body)["result"])
    }

    func link() async throws -> String {
        try #require(try await call()["inputRequests"]?["url"]?["params"]?["url"]?.string)
    }

    func open(_ address: String, _ user: String) async throws -> ZitadelUrlAnswer {
        let path = try #require(ZitadelURL(address)?.path)
        let request = try await ZitadelFakeUser.named(user).request("GET", path, clock: issuer.clock)
        return try await endpoint.urlAnswer(
            ZitadelHttpRequest(method: "GET", url: address, headers: request.headers))
    }
}

@Suite private struct AskURL {
    @Test func asksWithALinkAndTakesTheAnswerOfThatUserOnce() async throws {
        let app = try Asking()
        let address = try await app.link()
        #expect(address.hasPrefix("https://mcp.example.com/connect/google?question="))
        try await app.open(address, "ada").complete()
        #expect(try await app.call()["content"]?[0]?["text"]?.string == "connected")
        #expect(try await app.call()["resultType"]?.string == "input_required")
    }

    @Test func refusesAnotherUserAChangedLinkAndAnOldQuestion() async throws {
        let app = try Asking()
        let address = try await app.link()
        #expect(await errorCode { _ = try await app.open(address, "eve") } == "permission_missing")
        #expect(await errorCode { _ = try await app.open("\(address)x", "ada") } == "callback_invalid")
        app.issuer.clock.advance(601)
        #expect(await errorCode { _ = try await app.open(address, "ada") } == "callback_invalid")
    }

    @Test func keepsTheAnswerOfOneIssuerApartFromAnotherIssuer() async throws {
        let cache = try ZitadelMemoryCache(clock: ZitadelFixedClock())
        let first = try Asking(cache: cache)
        try await first.open(try await first.link(), "ada").complete()
        let second = try Asking(issuerName: "https://other.example.com", cache: cache)
        #expect(try await second.call()["resultType"]?.string == "input_required")
    }

    @Test func givesTheLinkAsTextToAClientThatCannotOpenOne() async throws {
        let result = try await Asking().call([:])
        #expect(result["isError"]?.bool == true)
        #expect(result["content"]?[0]?["text"]?.string?.contains("/connect/google?question=") == true)
    }

    @Test(
        arguments: [
            ("https://evil.example/x", "Connect first.", nil),
            ("//evil.example/x", "Connect first.", nil),
            ("/connect/google", "", nil),
            ("/connect/google", "Connect first.", 3601),
        ] as [(String, String, Int?)])
    func refuses(_ path: String, _ message: String, _ ttlSeconds: Int?) async throws {
        let app = try Asking(path: path, message: message, ttlSeconds: ttlSeconds)
        #expect(try await app.call()["isError"]?.bool == true)
        #expect(app.refused.value?.field == "question")
    }
}
