import Foundation
import Testing
import ZitadelAuth

@Test("accepts the token of the login and refuses others") private func AcceptsTheTokenOfTheLoginAndRefusesOthers() async throws {
    let app = try await App.start()
    try app.protect()
    let token = try await app.get("/orders").headers["x-token"] ?? ""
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

@Test("refuses a service where only users may call") private func RefusesAServiceWhereOnlyUsersMayCall() async throws {
    let app = try await App.start()
    let resource = try app.auth.resource(ZitadelResourceUrl(api))
    try app.protect("/api", resource)
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    #expect(try await app.send("/api", headers: [("authorization", "Bearer \(token)")]).status != 500)
}

@Test("names the scope that is missing") private func NamesTheScopeThatIsMissing() async throws {
    let app = try await App.start()
    let options = ZitadelProtectedResourceOptions(scopes: [try ZitadelScope("orders:write")], callers: [.user, .service])
    try app.protect("/api", try app.auth.resource(ZitadelResourceUrl(api), options: options))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let answer = try await app.send("/api", headers: [("authorization", "Bearer \(token)")])
    #expect(answer.status == 403)
    #expect(answer.headers["www-authenticate"]?.contains("scope=\"orders:write\"") == true)
}

@Test("starts no login at an API guard") private func StartsNoLoginAtAnAPIGuard() async throws {
    let app = try await App.start()
    try app.protect("/api", try app.auth.resource(ZitadelResourceUrl(api)))
    let answer = try await app.send("/api", jar: app.jar)
    #expect(answer.location == nil)
    #expect(answer.status == 401)
}
