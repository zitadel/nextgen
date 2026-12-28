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

@Test private func AnActionWithoutADecisionPointIsRefused() async throws {
    try await ask { auth, principal in
        await #expect(throws: ZitadelAuthError.self) {
            _ = try await auth.can(principal, .action(ZitadelAction("read")))
        }
    }
}
