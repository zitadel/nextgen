import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func sessionOf(_ user: ZitadelFakeUser, _ path: String = "/") async throws -> ZitadelUserSession? {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    return try await auth.sessions.load(try user.request("GET", path, clock: issuer.clock))
}

private func refusedOnce(_ transport: ZitadelScriptedTransport) async throws {
    let request = ZitadelHttpRequest(url: "https://a.example")
    await #expect(throws: (any Error).self) { _ = try await transport.send(request) }
    #expect(try await transport.send(request).status == 200)
}

private func transport() -> ZitadelScriptedTransport {
    ZitadelScriptedTransport(ZitadelClosureHttpClient { _ in ZitadelHttpResponse(status: 200) })
}

@Suite private struct ClockAndRandom {
    @Test func movesTheClock() {
        let clock = ZitadelFixedClock(Date(timeIntervalSince1970: 0))
        clock.advance(5)
        #expect(clock.now().timeIntervalSince1970 == 5)
    }

    @Test func breaksTheNextCallsAndRepeatsKnownBytes() async throws {
        let broken = transport()
        broken.failNext(1)
        try await refusedOnce(broken)
        #expect(ZitadelFixedRandom([1, 2]).bytes(3) == Data([1, 2, 1]))
    }
}

@Test private func FakeUserIsInTheContextOfItsRequest() async throws {
    let session = try await sessionOf(ZitadelFakeUser.named("ada").inTeam(try ZitadelTeamId("acme")).withMfa())
    #expect(session?.userId.value == "ada")
    #expect(session?.team?.value == "acme")
    #expect(try session?.principal(ZitadelV4Dialect()).amr == ["mfa"])
}

@Suite private struct FakeUserRequest {
    @Test func makesAUserAndAnOpaqueToken() throws {
        #expect(try zitadelFakeUserSession().tokens.accessToken.reveal() == "fake-access-token")
        #expect(!ZitadelJwt.looksLike(try zitadelFakeOpaqueToken().reveal()))
    }

    @Test func givesAFakeUserASessionAndAToken() async throws {
        let ada = ZitadelFakeUser.named("ada").withRole(try ZitadelRole("admin")).withScope(try ZitadelScope("s"))
        #expect(try await sessionOf(ada.inTeam(try ZitadelTeamId("t")))?.userId.value == "ada")
        let token = try await ZitadelFakeIssuer().token(ada.asService(), audience: "a")
        let claims = try ZitadelJwt.peek(token)
        #expect(claims["sub"]?.string == "ada")
        #expect(claims["client_id"]?.string == "ada")
        #expect(claims["aud"] == ["a"])
        #expect(claims["scope"]?.string == "s")
    }

    @Test func givesTheRequestOfAUser() async throws {
        let session = try await sessionOf(ZitadelFakeUser.named("ada").withMfa(), "/x")
        #expect(session?.userId.value == "ada")
        #expect(session?.claims["amr"] == ["mfa"])
    }
}

@Test private func FixedClockMovesOnlyOnAdvance() {
    let clock = ZitadelFixedClock(Date(timeIntervalSince1970: 10))
    let first = clock.now()
    clock.advance(60)
    #expect(first.timeIntervalSince1970 == 10)
    #expect(clock.now().timeIntervalSince1970 == 70)
}

@Test private func FixedRandomRepeats() {
    #expect(ZitadelFixedRandom([1, 2]).bytes(5) == Data([1, 2, 1, 2, 1]))
}

@Test private func ScriptedTransportFailsAsAsked() async throws {
    let broken = transport()
    broken.failNext(1)
    try await refusedOnce(broken)
}

// Python and Node differ only in how a service shows, so this checks the claims and the principal.
@Test private func AServiceIsAPrincipalWithoutASession() async throws {
    let job = ZitadelFakeUser.named("job").withRole(try ZitadelRole("admin")).withScope(try ZitadelScope("s"))
        .asService()
    let claims = try ZitadelJwt.peek(try await ZitadelFakeIssuer().token(job, audience: "a"))
    #expect(claims["client_id"]?.string == "job")
    #expect(claims["sid"] == nil)
    #expect(claims["scope"]?.string == "s")
    let principal = try ZitadelV4Dialect().principal(claims, token: try ZitadelAccessToken("t"))
    #expect(principal.kind == .service)
    #expect(principal.id.value == "job")
    #expect(principal.scopes.map(\.value) == ["s"])
    #expect(principal.roles(in: nil).map(\.value) == ["admin"])
}
