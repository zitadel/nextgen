import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func LogoutVectors() async throws {
    let file = try vectors("logout")
    let issuer = file["issuer"]!.string!
    let clock = clockAt(file["now"])
    let jwks = file["jwks"]!.text()
    let metadata = ZitadelJSON.object(
        ZitadelJSONObject([
            ("issuer", .string(issuer)), ("authorization_endpoint", .string("\(issuer)/authorize")),
            ("token_endpoint", .string("\(issuer)/token")), ("jwks_uri", .string("\(issuer)/keys")),
        ])
    ).text()
    let http = ZitadelClosureHttpClient { request in
        ZitadelHttpResponse(
            status: 200, body: Data((request.url.hasSuffix("/keys") ? jwks : metadata).utf8))
    }
    let secret = try ZitadelSecret(String(repeating: "s", count: 32))
    let lifetime = ZitadelLifetime(idleSeconds: 3600, maxSeconds: 3600)
    try await each("logout", "cases") { one in
        let auth = try ZitadelAuth(
            ZitadelAuthConfig(
                issuer: try ZitadelIssuer(issuer), clientId: try ZitadelClientId(file["clientId"]!.string!),
                redirectURL: "https://app.example.com/auth/callback", secrets: [secret], lifetime: lifetime),
            options: ZitadelAuthOptions(
                services: ZitadelServices(http: http, clock: clock),
                sessionSource: ZitadelStoredSession(
                    store: ZitadelMemoryStore(), sealer: try ZitadelSealer([secret]), lifetime: lifetime,
                    clock: clock)))
        var head = ZitadelHeaders()
        head.set("content-type", "application/x-www-form-urlencoded")
        let response = try await auth.logout.backChannel().receive(
            ZitadelHttpRequest(
                method: "POST", url: "https://app.example.com/auth/backchannel-logout", headers: head,
                body: Data("logout_token=\(one["token"]!.string!)".utf8)))
        #expect(response.ok == one["accepted"]?.bool, "\(one["name"]!.text()) \(response.status)")
    }
}

@Test private func BackChannel() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(
        issuer.config(),
        options: ZitadelAuthOptions(
            services: issuer.services,
            sessionSource: ZitadelStoredSession(
                store: ZitadelMemoryStore(), sealer: try ZitadelSealer(try issuer.config().secrets!),
                lifetime: try issuer.config().lifetime!, clock: issuer.clock)))
    let receiver = try auth.logout.backChannel()
    func send(_ token: String) async -> Int {
        var head = ZitadelHeaders()
        head.set("content-type", "application/x-www-form-urlencoded")
        return await receiver.receive(
            ZitadelHttpRequest(
                method: "POST", url: "https://app.example.com/auth/backchannel-logout", headers: head,
                body: Data("logout_token=\(token)".utf8))
        ).status
    }
    let event = "http://schemas.openid.net/event/backchannel-logout"
    let extra = ZitadelJSONObject([
        ("sid", "server-session-1"), ("jti", "one"), ("auth_time", .null),
        ("events", .object(ZitadelJSONObject([(event, .string("yes"))]))),
    ])
    #expect(await send(try await issuer.token(extra, type: "logout+jwt")) == 400)
    let good = try await issuer.logoutToken(sessionId: "server-session-1")
    #expect(await send(good) == 200)
    #expect(await send(good) == 400)
    let untyped = ZitadelJSONObject([
        ("sid", "server-session-2"), ("jti", "two"), ("auth_time", .null),
        ("events", .object(ZitadelJSONObject([(event, .object(ZitadelJSONObject()))]))),
    ])
    #expect(await send(try await issuer.token(untyped, type: "")) == 200)
}
