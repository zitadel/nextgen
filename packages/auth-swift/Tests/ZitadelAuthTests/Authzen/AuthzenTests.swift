import Foundation
import Testing

@testable import ZitadelAuth

private final class Sent: @unchecked Sendable {
    var body = Data()
}

@Test private func Evaluate() async throws {
    let sent = Sent()
    let http = ZitadelClosureHttpClient { request in
        sent.body = request.body
        return ZitadelHttpResponse(status: 200, body: Data("{\"decision\":true}".utf8))
    }
    let decider = try ZitadelAuthZenDecider(
        ZitadelAuthZenSource(issuer: "https://id.example", services: ZitadelServices(http: http)),
        ZitadelAuthZenConfig(endpoint: "https://pdp.example", idEncoding: .openfga))
    // U+FEFF is encoded and U+0085 is not, as in the other libraries.
    _ = try await decider.evaluate([
        ZitadelEvaluation(
            subject: ZitadelEntity(type: "identity", id: "a b\u{FEFF}c\u{85}d"), action: "read",
            resource: ZitadelEntity(type: "list", id: "1"))
    ])
    let id = try ZitadelJSON.parse(sent.body)["subject"]?["id"]?.string
    #expect(id == "a%20b%EF%BB%BFc\u{85}d")
}
