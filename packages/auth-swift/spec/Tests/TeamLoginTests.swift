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

@Test("asks for no team when none is named") private func AsksForNoTeamWhenNoneIsNamed() async throws {
    #expect(try await !scope(ZitadelLoginStartOptions()).contains("urn:zitadel:iam:org:id:"))
}

@Test("gives a session of that team") private func GivesASessionOfThatTeam() async throws {
    let app = try await App.start()
    try app.protect()
    #expect(try await app.get("/auth/login?team=acme&return_to=/orders").text == "ada")
}

@Test("is refused when the server answers for another team") private func IsRefusedWhenTheServerAnswersForAnotherTeam() async throws {
    let app = try await App.start()
    #expect(try await app.get("/auth/login?team=other").status >= 400)
}
