import Testing

@testable import ZitadelAuth

@Test func LoginPathVectors() throws {
    let file = try vectors("hosted")["loginPaths"]
    func config(_ path: String) throws -> ZitadelAuthConfig {
        ZitadelAuthConfig(
            issuer: try ZitadelIssuer("https://zitadel.example.com"), projectId: try ZitadelProjectId("abc"),
            projectSecret: try ZitadelSecret("s"), loginPath: path)
    }
    for one in try list(file?["valid"]) { try config(one.string!).check() }
    // An empty path means the default one.
    for one in try list(file?["invalid"]) where one.string != "" {
        #expect(throws: ZitadelAuthError.self, "\(one.string!)") { try config(one.string!).check() }
    }
}

@Test func SignInOptionVectors() throws {
    let file = try vectors("hosted")["signInOptions"]
    func options(_ value: ZitadelJSON) -> ZitadelSignInOptions {
        ZitadelSignInOptions(
            accountName: value["accountName"]?.string, flowPurpose: value["flowPurpose"]?.string,
            teamId: value["teamId"]?.string)
    }
    for one in try list(file?["valid"]) { try options(one).check() }
    for one in try list(file?["invalid"]) {
        #expect(throws: ZitadelAuthError.self, "\(one.text())") { try options(one).check() }
    }
}
