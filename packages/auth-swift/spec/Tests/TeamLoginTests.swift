import Foundation
import Testing
import ZitadelAuth

private func scope(_ options: ZitadelLoginStartOptions) async throws -> String {
    let redirect = try await App.start().auth.login.start(options)
    return query(redirect.location, "scope") ?? ""
}

@Test private func ALoginForATeamAsksForTheTeam() async throws {
    let options = ZitadelLoginStartOptions(team: try ZitadelTeamId("acme"))
    #expect(try await scope(options).contains("urn:zitadel:iam:org:id:acme"))
}

@Test private func ALoginWithoutATeamAsksForNone() async throws {
    #expect(try await !scope(ZitadelLoginStartOptions()).contains("urn:zitadel:iam:org:id:"))
}
