import Testing

@testable import ZitadelAuth

private func caller(team: String? = "t", roles: [String: [String]] = ["admin": ["t"]]) throws -> ZitadelPrincipal {
    var claims = ZitadelJSONObject([("sub", "u"), ("sid", "s"), ("scope", "root")])
    if let team { claims["urn:zitadel:iam:user:resourceowner:id"] = .string(team) }
    var found = ZitadelJSONObject()
    for (role, teams) in roles {
        found[role] = .object(ZitadelJSONObject(teams.map { ($0, ZitadelJSON.string("x")) }))
    }
    claims["urn:zitadel:iam:org:project:roles"] = .object(found)
    return try ZitadelV4Dialect().principal(claims, token: nil)
}

private struct Own: ZitadelDecider {
    let found: [ZitadelAnswer]
    func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] { found }
}

private func refusal(_ work: () async throws -> Void) async -> ZitadelErrorCode? {
    do {
        try await work()
        return nil
    } catch {
        return (error as? ZitadelAuthError)?.code
    }
}

@Suite private struct Decide {
    private func ask(_ subject: ZitadelSubject, team: String? = nil) async throws -> Bool? {
        let question = ZitadelQuestion(
            principal: try caller(), subject: subject, team: try team.map { try ZitadelTeamId($0) })
        return try await ZitadelPermissions().decide([question]).first?.allowed
    }

    @Test func keepsRolesAndScopesApart() async throws {
        #expect(try await ask(.role(try ZitadelRole("admin"))) == true)
        #expect(try await ask(.scope(try ZitadelScope("admin"))) == false)
        #expect(try await ask(.role(try ZitadelRole("root"))) == false)
    }

    @Test func looksAtTheNamedTeam() async throws {
        #expect(try await ask(.role(try ZitadelRole("admin")), team: "other") == false)
    }

    @Test func givesAnActionToTheOwnDecider() async throws {
        let permissions = ZitadelPermissions([Own(found: [ZitadelAnswer(allowed: true)])])
        let question = ZitadelQuestion(
            principal: try caller(), subject: .action(try ZitadelAction("edit")),
            object: try ZitadelObjectRef("document", "42"))
        #expect(try await permissions.decide([question]) == [ZitadelAnswer(allowed: true)])
    }

    @Test func givesConfigInvalidForAQuestionThatNothingCanAnswer() async throws {
        let permissions = ZitadelPermissions()
        let principal = try caller()
        let action = ZitadelQuestion(principal: principal, subject: .action(try ZitadelAction("read")))
        #expect(await refusal { _ = try await permissions.decide([action]) } == .configInvalid)
        let object = ZitadelQuestion(
            principal: principal, subject: .role(try ZitadelRole("a")),
            object: try ZitadelObjectRef("document", "1"))
        #expect(await refusal { _ = try await permissions.decide([object]) } == .configInvalid)
    }

    @Test func deniesWhenADeciderAnswersNothing() async throws {
        let permissions = ZitadelPermissions([Own(found: [])])
        let question = ZitadelQuestion(principal: try caller(), subject: .action(try ZitadelAction("read")))
        #expect(await refusal { _ = try await permissions.decide([question]) } == .serverRefused)
    }

    @Test func refusesARoleQuestionToTheScopeDecider() async throws {
        let question = ZitadelQuestion(principal: try caller(), subject: .role(try ZitadelRole("admin")))
        #expect(await refusal { _ = try await ZitadelScopeDecider().decide([question]) } == .configInvalid)
    }

    @Test func refusesEmptyNames() {
        #expect(throws: ZitadelAuthError.self) { try ZitadelAction("") }
        #expect(throws: ZitadelAuthError.self) { try ZitadelObjectRef("", "1") }
    }
}

@Suite private struct ARoleNeedsATeam {
    @Test func neverCountsARoleOfSomeTeamWhenTheCallerHasNoTeam() async throws {
        let question = ZitadelQuestion(
            principal: try caller(team: nil), subject: .role(try ZitadelRole("admin")))
        let answer = try await ZitadelPermissions().decide([question]).first
        #expect(answer?.allowed == false)
    }

    @Test func refusesARoleThatBelongsToNoTeam() async throws {
        let question = ZitadelQuestion(
            principal: try caller(roles: ["admin": []]), subject: .role(try ZitadelRole("admin")))
        let answer = try await ZitadelRoleDecider().decide([question]).first
        #expect(answer?.allowed == false)
    }
}
