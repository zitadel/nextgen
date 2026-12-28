import Testing

@testable import ZitadelAuth

@Test func LoginPathVectors() async throws {
        func config(_ path: String) throws -> ZitadelAuthConfig {
        ZitadelAuthConfig(
            issuer: try ZitadelIssuer("https://zitadel.example.com"), projectId: try ZitadelProjectId("abc"),
            projectSecret: try ZitadelSecret("s"), loginPath: path)
    }
    try await each("hosted", "loginPaths.valid") { one in try config(one.string!).check() }
    // An empty path means the default one.
    try await each("hosted", "loginPaths.invalid") { one in
        if one.string != "" {
            #expect(throws: ZitadelAuthError.self, "\(one.string!)") { try config(one.string!).check() }
        }
    }
}

@Test func SignInOptionVectors() async throws {
    func options(_ value: ZitadelJSON) -> ZitadelSignInOptions {
        ZitadelSignInOptions(
            accountName: value["accountName"]?.string, flowPurpose: value["flowPurpose"]?.string,
            teamId: value["teamId"]?.string)
    }
    try await each("hosted", "signInOptions.valid") { one in try options(one).check() }
    try await each("hosted", "signInOptions.invalid") { one in
        #expect(throws: ZitadelAuthError.self, "\(one.text())") { try options(one).check() }
    }
}
