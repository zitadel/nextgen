import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let sealer = try! ZitadelSealer([try! ZitadelSecret(String(repeating: "a", count: 32))])
private let lifetime = ZitadelLifetime(idleSeconds: 600, maxSeconds: 3600)

private func request(_ cookies: [String]) -> ZitadelHttpRequest {
    var headers = ZitadelHeaders()
    let sent = cookies.filter { !$0.contains("Max-Age=0") }.map { String($0.prefix { $0 != ";" }) }
    headers.set("cookie", sent.joined(separator: "; "))
    return ZitadelHttpRequest(url: "https://app.example.com/", headers: headers)
}

private struct Opened {
    let issuer: ZitadelFakeIssuer
    let sessions: ZitadelSessions
    let cookies: [String]
    var clock: ZitadelFixedClock { issuer.clock }
}

private func openSessions(stored: Bool = false) async throws -> Opened {
    let issuer = ZitadelFakeIssuer()
    let url = issuer.issuer
    let metadata = try ZitadelServerMetadata.parse(
        .object(ZitadelJSONObject([("issuer", .string(url)), ("token_endpoint", .string("\(url)/token"))])),
        issuer: url)
    let client = ZitadelTokenClient(
        metadata: { metadata }, credential: ZitadelPublicCredential(try ZitadelClientId("c")),
        services: issuer.services, clientId: try ZitadelClientId("c"))
    let source: any ZitadelUserSessionSource =
        stored
        ? ZitadelStoredSession(
            store: ZitadelMemoryStore(), sealer: sealer, lifetime: lifetime, clock: issuer.clock)
        : ZitadelCookieSession(sealer: sealer, lifetime: lifetime, clock: issuer.clock)
    let sessions = ZitadelSessions(
        source: source, renewer: ZitadelTokenRenewer(client: client, sealer: sealer, services: issuer.services),
        clock: issuer.clock, loginURL: { _, _ in "https://app.example.com/auth/login" })
    var session = try zitadelFakeUserSession(clock: issuer.clock)
    session.tokens.refreshToken = try ZitadelRefreshToken("r")
    session.tokens.expiresAt = issuer.clock.now().addingTimeInterval(10)
    return Opened(issuer: issuer, sessions: sessions, cookies: try await sessions.save(session))
}

private func refuse(_ issuer: ZitadelFakeIssuer) {
    issuer.answer("/token") { ZitadelHttpResponse(status: 400, body: Data(#"{"error":"invalid_grant"}"#.utf8)) }
}

private func code(_ work: () throws -> Void) -> ZitadelErrorCode? {
    do {
        try work()
        return nil
    } catch {
        return (error as? ZitadelAuthError)?.code
    }
}

@Suite private struct FreshRenews {
    @Test func renewsAnExpiringTokenAndReturnsTheNewCookie() async throws {
        let opened = try await openSessions()
        let next = try await opened.sessions.open(request(opened.cookies))
        #expect(try next.session?.accessToken().reveal() != "fake-access-token")
        #expect(!next.cookies.isEmpty)
    }

    @Test func keepsTheSessionWhenTheServerIsDown() async throws {
        let opened = try await openSessions()
        opened.issuer.answer("/token") { ZitadelHttpResponse(status: 503) }
        let next = try await opened.sessions.open(request(opened.cookies))
        #expect(try next.session?.accessToken().reveal() == "fake-access-token")
        opened.clock.advance(20)
        let later = try await opened.sessions.open(request(opened.cookies))
        #expect(code { _ = try later.session?.accessToken() } == .serverUnavailable)
    }

    @Test func keepsTheStoredRecordWhenTheServerIsDown() async throws {
        let opened = try await openSessions(stored: true)
        let saved = try await opened.sessions.load(request(opened.cookies))?.lastUsed
        opened.issuer.answer("/token") { ZitadelHttpResponse(status: 503) }
        opened.clock.advance(120)
        _ = try await opened.sessions.open(request(opened.cookies))
        let after = try await opened.sessions.load(request(opened.cookies))
        #expect(after?.lastUsed == saved)
        #expect(after?.tokens.refreshToken?.reveal() == "r")
    }

    @Test(arguments: [false, true]) func clearsTheCookieOfAnExpiredSession(stored: Bool) async throws {
        let opened = try await openSessions(stored: stored)
        opened.clock.advance(660)
        let next = try await opened.sessions.open(request(opened.cookies))
        #expect(next.session == nil)
        #expect(next.cookies.contains { $0.hasPrefix("__Host-zitadel-session=; Path=/; Max-Age=0") })
    }

    @Test func renewsAStoredSessionOnceForParallelRequestsAndSavesIt() async throws {
        let opened = try await openSessions(stored: true)
        async let first = opened.sessions.open(request(opened.cookies))
        async let second = opened.sessions.open(request(opened.cookies))
        _ = try await (first, second)
        #expect(opened.issuer.requests.filter { $0.url.path == "/token" }.count == 1)
        let after = try await opened.sessions.load(request(opened.cookies))
        #expect(after?.tokens.refreshToken?.reveal() == "refresh-1")
    }

    @Test func savesTheRenewedTokensOfAStoredSessionWhenTheCallerHasLeft() async throws {
        let opened = try await openSessions(stored: true)
        let task = Task { try await opened.sessions.open(request(opened.cookies)) }
        await Task.yield()
        task.cancel()
        _ = try? await task.value
        _ = try await opened.sessions.open(request(opened.cookies))
        let after = try await opened.sessions.load(request(opened.cookies))
        #expect(after?.tokens.refreshToken?.reveal() == "refresh-1")
    }

    @Test func doesNotRenewOnLoadSoThatNoCookieIsLost() async throws {
        let opened = try await openSessions()
        _ = try await opened.sessions.load(request(opened.cookies))
        #expect(opened.issuer.requests.isEmpty)
    }
}

@Suite private struct PrincipalAndContext {
    @Test func describesTheCaller() throws {
        var session = try zitadelFakeUserSession()
        session.amr = ["mfa"]
        session.actor = try ZitadelUserId("boss")
        let principal = try session.principal(ZitadelV4Dialect())
        #expect(principal.id.description == "user-1")
        #expect(principal.actor?.description == "boss")
        #expect(principal.amr == ["mfa"])
    }

    @Test func givesTheTokenUntilItExpiresThenTryAgain() throws {
        let clock = ZitadelFixedClock()
        let session = try zitadelFakeUserSession(clock: clock)
        #expect(try session.accessToken().reveal() == "fake-access-token")
        clock.advance(3600)
        #expect(code { _ = try session.accessToken() } == .tryAgain)
    }

    @Test func needsALoginForAResourceThatItHasNoTokenFor() throws {
        let session = try zitadelFakeUserSession()
        let resource = try ZitadelResourceUrl("https://a.example.com")
        #expect(code { _ = try session.accessToken(for: resource) } == .loginRequired)
    }

    @Test func leavesOutAnAuthTimeThatNoNumberHolds() throws {
        var session = try zitadelFakeUserSession()
        session.authTime = Date(timeIntervalSince1970: 1e30)
        #expect(try session.principal(ZitadelV5Dialect()).authTime == nil)
    }
}

@Test private func endsAStoredSessionAfterARefusal() async throws {
    let opened = try await openSessions(stored: true)
    refuse(opened.issuer)
    await #expect {
        try await opened.sessions.open(request(opened.cookies))
    } throws: { ($0 as? ZitadelAuthError)?.code == .renewalRefused }
    let after = try await opened.sessions.load(request(opened.cookies))
    #expect(after == nil)
}

@Suite private struct RefusedRenewalKeepsTheCookie {
    @Test("never deletes the cookie after a refusal, %s s later gives %s", arguments: [(20.0, ZitadelErrorCode.tryAgain), (90.0, .loginRequired), (120.0, .loginRequired)])
    func neverDeletesTheCookieAfterARefusal(_ seconds: Double, _ want: ZitadelErrorCode) async throws {
        let opened = try await openSessions()
        refuse(opened.issuer)
        opened.clock.advance(seconds)
        let next = try await opened.sessions.open(request(opened.cookies))
        #expect(next.session != nil)
        #expect(code { _ = try next.session?.accessToken() } == want)
        #expect(next.cookies.isEmpty)
    }

    @Test func endsALoginWithoutARefreshTokenWithItsToken() async throws {
        let opened = try await openSessions()
        var last = try zitadelFakeUserSession(clock: opened.clock)
        last.tokens.expiresAt = opened.clock.now()
        last.tokens.refreshToken = nil
        let cookies = try await opened.sessions.save(last)
        let next = try await opened.sessions.open(request(cookies))
        #expect(next.session == nil)
    }
}

@Test private func switchesOnlyToTheActiveTeamWithoutANewLogin() async throws {
    let sessions = try await openSessions().sessions
    let session = try zitadelFakeUserSession(team: "a")
    #expect(try sessions.switchTeam(session, to: try ZitadelTeamId("a")).id == session.id)
    let other = try ZitadelTeamId("b")
    #expect(code { _ = try sessions.switchTeam(session, to: other) } == .loginRequired)
}

@Test private func givesThePrincipalTheGrantedScopes() throws {
    var session = try zitadelFakeUserSession()
    session.tokens.scopes = [try ZitadelScope("orders:read")]
    let principal = try session.principal(ZitadelV4Dialect())
    #expect(principal.hasScope(try ZitadelScope("orders:read")))
    #expect(!principal.hasScope(try ZitadelScope("orders:write")))
}
