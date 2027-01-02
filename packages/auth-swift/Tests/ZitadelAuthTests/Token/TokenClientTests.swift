import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private struct Source: ZitadelTokenSource {
    var proof: (any ZitadelProofSender)?
    func token() async throws -> ZitadelAccessToken { try ZitadelAccessToken("fake-access-token") }
}

private struct Marking: ZitadelProofSender {
    func prove(_ request: ZitadelHttpRequest, token: ZitadelAccessToken?, nonce: String?) async throws
        -> ZitadelHttpRequest
    {
        var out = request
        out.headers.set("x-proof", "1")
        return out
    }
}

private actor Seen {
    private(set) var requests: [ZitadelHttpRequest] = []
    func add(_ request: ZitadelHttpRequest) { requests.append(request) }
}

private func client(
    _ source: any ZitadelTokenSource, _ seen: Seen,
    _ answer: @escaping @Sendable (ZitadelHttpRequest) throws -> ZitadelHttpResponse = { _ in
        ZitadelHttpResponse(status: 200)
    }
) throws -> ZitadelAuthorizedClient {
    let http = ZitadelClosureHttpClient {
        await seen.add($0)
        return try answer($0)
    }
    return try ZitadelAuthorizedClient(source, origin: "https://api.example", services: ZitadelServices(http: http))
}

private let address = "https://api.example/orders"

private func refusedField(_ work: () async throws -> Void) async -> String? {
    do {
        try await work()
        return nil
    } catch let error as ZitadelAuthError {
        return error.field
    } catch {
        return "\(error)"
    }
}

@Suite private struct ClientSendsTheTokenToOneOriginOnly {
    @Test func addsTheToken() async throws {
        let seen = Seen()
        _ = try await client(Source(), seen).send(ZitadelHttpRequest(url: address))
        #expect(await seen.requests.first?.headers["authorization"] == "Bearer fake-access-token")
    }

    @Test func givesARedirectBackToTheCaller() async throws {
        let api = try client(Source(), Seen()) { _ in .redirect("https://evil.example/") }
        #expect(try await api.send(ZitadelHttpRequest(url: address)).status == 302)
    }

    @Test(arguments: ["https://evil.example/", "http://api.example/", "https://a@api.example/"])
    func neverSendsTheTokenElsewhere(_ url: String) async throws {
        let seen = Seen()
        let api = try client(Source(), seen)
        #expect(await refusedField { _ = try await api.send(ZitadelHttpRequest(url: url)) } == "origin")
        #expect(await seen.requests.isEmpty)
    }

    @Test func refusesAPlainOrigin() async {
        #expect(
            await refusedField { _ = try ZitadelAuthorizedClient(Source(), origin: "http://api.example") } == "origin")
    }

    @Test func addsTheProofOfTheApplicationToAnAuthorizedFetch() async throws {
        let seen = Seen()
        _ = try await client(Source(proof: Marking()), seen).send(ZitadelHttpRequest(url: address))
        #expect(await seen.requests.first?.headers["x-proof"] == "1")
    }
}

private func nonce(of request: ZitadelHttpRequest) throws -> String? {
    try ZitadelJwt.peek(try #require(request.headers["dpop"]))["nonce"]?.string
}

/// An API that asks for the nonce n-1, and at /always for one more each time.
private func proven(_ seen: Seen) throws -> ZitadelAuthorizedClient {
    try client(Source(proof: try ZitadelDPoPSender(zitadelFakeSigner())), seen) { request in
        if try nonce(of: request) != "n-1" || request.url.hasSuffix("/always") {
            return ZitadelHttpResponse(
                status: 401,
                headers: [
                    "dpop-nonce": "n-1", "www-authenticate": "Bearer, DPoP error=\"use_dpop_nonce\", algs=\"ES256\"",
                ])
        }
        return ZitadelHttpResponse(status: 200, body: request.body)
    }
}

@Suite private struct ClientSendsAProofAndTheNonce {
    @Test func learnsTheNonceSendsTheBodyAgainAndKeepsTheNonce() async throws {
        let seen = Seen()
        let api = try proven(seen)
        let first = try await api.send(ZitadelHttpRequest(method: "POST", url: address, body: Data("order".utf8)))
        #expect(first.text == "order")
        #expect(await seen.requests.count == 2)
        #expect(await seen.requests.last?.headers["authorization"] == "DPoP fake-access-token")
        #expect(try await api.send(ZitadelHttpRequest(url: address)).status == 200)
        let all = await seen.requests
        #expect(all.count == 3)
        #expect(Set(try all.compactMap { try ZitadelJwt.peek($0.headers["dpop"] ?? "")["jti"]?.string }).count == 3)
    }

    @Test func triesOnlyOnceMore() async throws {
        let seen = Seen()
        #expect(try await proven(seen).send(ZitadelHttpRequest(url: "\(address)/always")).status == 401)
        #expect(await seen.requests.count == 2)
    }
}

@Test private func AProofNeverGoesToAnotherOrigin() async throws {
    let seen = Seen()
    let api = try client(Source(proof: try ZitadelDPoPSender(zitadelFakeSigner())), seen)
    #expect(await refusedField { _ = try await api.send(ZitadelHttpRequest(url: "https://evil.example/")) } == "origin")
    #expect(await seen.requests.isEmpty)
}
