import Foundation
import Testing
import ZitadelAuth

private func ask(_ check: @escaping @Sendable (ZitadelAuth, ZitadelPrincipal) async throws -> Void) async throws {
    let app = try await App.start()
    let auth = app.auth
    app.guarded("/can", try auth.guards.login()) { caller in
        try await check(auth, try #require(caller.principal))
        return text("")
    }
    #expect(try await app.get("/can").status == 200)
}

@Test private func TheRolesOfATokenAnswerQuestions() async throws {
    try await ask { auth, principal in
        let admin = try await auth.can(principal, .role(ZitadelRole("admin")))
        let owner = try await auth.can(principal, .role(ZitadelRole("owner")))
        #expect(admin)
        #expect(!owner)
    }
}

@Test("refuses an action without a decision point") private func RefusesAnActionWithoutADecisionPoint() async throws {
    try await ask { auth, principal in
        await #expect(throws: ZitadelAuthError.self) {
            _ = try await auth.can(principal, .action(ZitadelAction("read")))
        }
    }
}

@Test("answers a user with the role %s with %i", arguments: zip(["admin", "owner"], [200, 403]))
private func AnswersAUserWithTheRoleWith(_ role: String, _ status: Int) async throws {
    let app = try await App.start()
    try app.protect("/orders", try app.auth.guards.role(try ZitadelRole(role)))
    #expect(try await app.get("/orders").status == status)
}
