import Foundation
import Testing
import ZitadelAuth

private func switched(_ team: String) async throws -> ZitadelErrorCode? {
    let app = try await App.start()
    let sessions = try app.auth.sessions
    let code = Locked<ZitadelErrorCode?>(nil)
    app.guarded("/switch", try app.auth.guards.login()) { caller in
        let session = try #require(caller.session)
        let found = await errorCode { _ = try sessions.switchTeam(session, to: ZitadelTeamId(team)) }
        code.change { $0 = found }
        return text("")
    }
    #expect(try await app.get("/switch").status == 200)
    return code.value
}

@Test("needs a new login for another team") private func NeedsANewLoginForAnotherTeam() async throws {
    #expect(try await switched("other") == .loginRequired)
}

@Test private func TheTeamOfTheSessionNeedsNoNewLogin() async throws {
    #expect(try await switched("acme") == nil)
}
