import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func RefusedRenewalKeepsTheCookie() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    var session = try zitadelFakeUserSession(clock: issuer.clock)
    session.tokens.refreshToken = try ZitadelRefreshToken("refresh")
    session.tokens.expiresAt = issuer.clock.now()
    let saved = try await auth.sessions.save(session)
    var headers = ZitadelHeaders()
    headers.set("cookie", saved.map { String($0.prefix { $0 != ";" }) }.joined(separator: "; "))
    issuer.answer("/token") {
        ZitadelHttpResponse(status: 400, body: Data(#"{"error":"invalid_grant"}"#.utf8))
    }
    // Idle for more than a minute, when the cookie is normally written again.
    issuer.clock.advance(120)
    let opened = try await auth.sessions.open(
        ZitadelHttpRequest(url: "https://app.example.com/", headers: headers))
    #expect(opened.session != nil)
    #expect(opened.cookies.isEmpty)
    #expect(throws: ZitadelAuthError.self) { try opened.session?.accessToken() }
}

@Test private func PrincipalAndContext() throws {
    var session = try zitadelFakeUserSession()
    session.authTime = Date(timeIntervalSince1970: 1e30)
    #expect(try session.principal(ZitadelV5Dialect()).authTime == nil)
}
