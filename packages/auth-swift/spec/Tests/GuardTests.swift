import Foundation
import Testing
import ZitadelAuth

@Test private func AnAPIAcceptsTheTokenOfTheLogin() async throws {
    let app = try await App.start()
    try app.protect()
    let token = try await app.get("/orders").headers["x-token"] ?? ""
    // The mock answers introspection without the claims of the login, so its user
    // counts as a service there.
    let remote = ZitadelRemoteVerifier(app.auth.tokenClient, services: app.auth.services)
    let cases: [(String, ZitadelProtectedResourceOptions, (any ZitadelTokenVerifier)?, String, Int)] = [
        ("local", ZitadelProtectedResourceOptions(), nil, token, 204),
        ("introspection", ZitadelProtectedResourceOptions(callers: [.service]), remote, token, 204),
        ("role", ZitadelProtectedResourceOptions(roles: [try ZitadelRole("admin")]), nil, token, 204),
        ("missing-role", ZitadelProtectedResourceOptions(roles: [try ZitadelRole("owner")]), nil, token, 403),
        ("broken", ZitadelProtectedResourceOptions(), nil, token + "x", 401),
        ("none", ZitadelProtectedResourceOptions(), nil, "", 401),
    ]
    for (name, options, verifier, sent, status) in cases {
        let resource = try app.auth.resource(ZitadelResourceUrl(api), options: options, verifier: verifier)
        app.guarded("/api/\(name)", resource) { _ in text("", status: 204) }
        let headers = sent.isEmpty ? [] : [("authorization", "Bearer \(sent)")]
        #expect(try await app.send("/api/\(name)", headers: headers).status == status, "\(name)")
    }
}
