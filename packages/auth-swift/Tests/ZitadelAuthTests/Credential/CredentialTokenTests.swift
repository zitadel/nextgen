import Testing

@testable import ZitadelAuth

@Test private func RefusesAnEmptyValue() {
    let error = #expect(throws: ZitadelAuthError.self) { _ = try ZitadelSecret("") }
    #expect(error?.field == "secret")
}

@Test private func RefusesEmptyTokens() {
    for type in [ZitadelAccessToken.self, ZitadelRefreshToken.self, ZitadelIdToken.self] as [ZitadelSecret.Type] {
        #expect(throws: ZitadelAuthError.self) { _ = try type.from("") }
    }
}

@Test private func HidesTheValueOfOnEveryPath() throws {
    for type in [ZitadelSecret.self, ZitadelAccessToken.self] as [ZitadelSecret.Type] {
        let secret = try type.from("s3cret")
        var dumped = ""
        dump(secret, to: &dumped)
        #expect(!"\(secret) \(String(reflecting: secret)) \(dumped) \([secret])".contains("s3cret"))
        #expect(secret.reveal() == "s3cret")
    }
}
