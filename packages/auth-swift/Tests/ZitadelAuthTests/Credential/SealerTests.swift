import Testing

@testable import ZitadelAuth

@Test private func OpenSharedVectors() async throws {
    let file = try vectors("cookie")
    let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
    try await each("cookie", "cases") { one in
        #expect(sealer.open(one["purpose"]!.string!, one["sealed"]!.string!) == one["plaintext"]?.string)
    }
}

private func secrets(_ letter: String) throws -> ZitadelSecret {
    try ZitadelSecret(String(repeating: letter, count: 32))
}

@Test private func SealerNeedsLongSecrets() throws {
    for list in [[], [try ZitadelSecret("short")]] as [[ZitadelSecret]] {
        let error = #expect(throws: ZitadelAuthError.self) { _ = try ZitadelSealer(list) }
        #expect(error?.field == "secrets")
    }
}

@Test private func SealerRotationAndPurpose() throws {
    let sealer = try ZitadelSealer([secrets("a")])
    let value = try sealer.seal("session", "text")
    #expect(try ZitadelSealer([secrets("b"), secrets("a")]).open("session", value) == "text")
    let changed = String(value.dropLast(2)) + (value.hasSuffix("AA") ? "BB" : "AA")
    #expect(sealer.open("session", changed) == nil)
    #expect(sealer.open("attempt", value) == nil)
    #expect(try ZitadelSealer([secrets("c")]).open("session", value) == nil)
    #expect(sealer.open("session", "%%") == nil)
}
