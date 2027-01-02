import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let url = "https://app.example.com/"

private final class Fixed: ZitadelGuardInterface {
    private let result: ZitadelGuardResult
    init(_ result: ZitadelGuardResult) { self.result = result }
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult { result }
}

private func serve(_ guardian: any ZitadelGuardInterface, _ address: String = url) async -> ZitadelHttpResponse {
    await guardian.wrap(ZitadelHttpRequest(url: address)) { _, _ in ZitadelHttpResponse(status: 299) }
}

private func refuse(_ status: Int, _ code: ZitadelErrorCode, problemDetails: Bool = false) -> ZitadelGuardResult {
    .refuse(ZitadelRefuse(status: status, code: code, headers: ["x-a": "b"], problemDetails: problemDetails))
}

// A result without a kind and a missing guard do not compile.
@Test("writes a result %s", arguments: [
    ("that proceeds", ZitadelGuardResult.proceed(ZitadelProceed()), 299),
    ("that refuses", refuse(403, .permissionMissing), 403),
    ("that refuses with 200", refuse(200, .permissionMissing), 500),
    ("with problem details", refuse(503, .tryAgain, problemDetails: true), 503),
])
private func writesAResult(_ name: String, _ result: ZitadelGuardResult, _ status: Int) async {
    #expect(await serve(Fixed(result)).status == status)
}

private func read(_ authorization: String, _ address: String = url) throws -> ZitadelAccessToken? {
    try bearerToken(ZitadelHttpRequest(url: address, headers: ["authorization": authorization]))
}

@Suite private struct BearerToken {
    @Test func readsTheTokenOfALowerCaseScheme() throws {
        #expect(try read("bearer abc")?.reveal() == "abc")
    }

    @Test("refuses the header %j", arguments: ["Bearer", "Bearer a b", "Bearer a,b"])
    func refusesTheHeader(_ header: String) {
        #expect(throws: ZitadelAuthError.self) { _ = try read(header) }
    }

    @Test func refusesATokenInTheQuery() {
        #expect(throws: ZitadelAuthError.self) { _ = try read("Bearer abc", "\(url)?access_token=x") }
    }

    @Test func ignoresAnotherScheme() throws {
        #expect(try read("Basic abc") == nil)
    }
}

private struct Parts {
    static func make() throws -> ZitadelGuardParts {
        let auth = try ZitadelAuth(ZitadelFakeIssuer().config())
        return ZitadelGuardParts(dialect: auth.dialect, verifier: auth.tokenVerifier)
    }
}

@Suite private struct RejectConfiguration {
    @Test func refusesToBuildForServicesWithoutAnExpectation() throws {
        let auth = try ZitadelAuth(ZitadelFakeIssuer().config())
        do {
            _ = try auth.guards.reject(ZitadelRejectOptions(callers: [.service]))
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.description == "config_invalid (expectation)")
        }
    }

    @Test("refuses to build %s", arguments: ["without callers", "with an expectation without audiences"])
    func refusesToBuild(_ name: String) throws {
        let expectation = ZitadelExpectation(issuer: try ZitadelIssuer("https://i.example"), audiences: [])
        let options = name == "without callers" ? ZitadelRejectOptions(callers: []) : ZitadelRejectOptions(expectation: expectation)
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelRejectGuard(try Parts.make(), options) }
    }

    @Test func challengesACallerWithoutAVerifier() async throws {
        let response = await serve(try ZitadelRejectGuard(try Parts.make()))
        #expect(response.status == 401)
        #expect(response.headers["www-authenticate"]?.hasPrefix("Bearer") == true)
    }
}

@Test private func writesAnEmpty403() async {
    let response = await serve(Fixed(refuse(403, .permissionMissing)))
    #expect(response.status == 403 && response.body.isEmpty)
}

@Test private func leavesATokenOfTheDPoPSchemeAlone() throws {
    #expect(try read("DPoP at") == nil)
}

@Suite private struct AResultThatPassesCanAddHeaders {
    @Test func addsThemToTheAnswerOfTheHandler() async {
        let response = await serve(Fixed(.proceed(ZitadelProceed(headers: ["dpop-nonce": "n"]))))
        #expect(response.status == 299 && response.headers["dpop-nonce"] == "n")
    }

    @Test func writesSeveralChallengesOfARefusal() {
        let refused = ZitadelRefuse(
            status: 401, code: .loginRequired, challenges: [ZitadelChallenge(), ZitadelChallenge(scheme: "DPoP")])
        #expect(refused.headers["www-authenticate"] == "Bearer, DPoP")
    }

    @Test func leavesOutASessionCookieThatTheHandlerWroteItself() {
        let answer = ZitadelHttpResponse(status: 200, headers: ["set-cookie": "a=; Max-Age=0"])
        let response = withSessionCookies(answer, ["a=renewed; Path=/", "b=1; Path=/"])
        #expect(response.headers.values("set-cookie") == ["a=; Max-Age=0", "b=1; Path=/"])
    }
}

private let cookie = "a=1; Path=/"

@Suite private struct CookiesAreSecureExceptOnTheOwnMachine {
    @Test("on %s", arguments: [
        ("app.example.com", true), ("localhost.evil.example", true), ("10.0.0.2:8080", true),
        ("localhost:3000", false), ("127.0.0.1", false), ("[::1]:8080", false), ("app.localhost", true),
        ("127.0.0.2", true),
    ])
    func on(_ host: String, _ secure: Bool) async {
        let redirect = Fixed(.redirect(ZitadelRedirect(location: "/", cookies: [cookie])))
        let response = await serve(redirect, "http://\(host)/")
        #expect(response.headers.values("set-cookie") == [secure ? "\(cookie); Secure" : cookie])
    }

    @Test func doesNotAddTheAttributeTwice() async {
        let guardian = Fixed(.redirect(ZitadelRedirect(location: "/", cookies: ["\(cookie); secure"])))
        #expect(await serve(guardian).headers.values("set-cookie") == ["\(cookie); secure"])
    }
}

private actor CountingSource: ZitadelUserSessionSource {
    private(set) var loads = 0
    func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession? {
        loads += 1
        return nil
    }
    func save(_ session: ZitadelUserSession) async throws -> [String] { [] }
    func end(_ session: ZitadelUserSession) async throws -> [String] { [] }
}

@Test private func doesNotGiveOneInstanceTheSessionThatAnotherOpened() async throws {
    let (first, second) = (CountingSource(), CountingSource())
    let (one, other) = (ZitadelSessions(source: first), ZitadelSessions(source: second))
    let state = ZitadelRequestState()
    let request = ZitadelHttpRequest(url: "https://app.example.com/", headers: ZitadelHeaders())
    for sessions in [one, other, one] {
        _ = try await state.open(sessions, request)
    }
    #expect(await first.loads == 1)
    #expect(await second.loads == 1)
}
