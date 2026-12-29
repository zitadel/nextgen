import Testing

@testable import ZitadelAuth

@Test private func OpensTheValueSealedForPurpose() async throws {
    let sealer = try ZitadelSealer([try ZitadelSecret("0123456789abcdef0123456789abcdef")])
    let cases: [ZitadelJSON] = [
        [
            "plaintext": "{\"sub\":\"ada\"}",
            "purpose": "session",
            "sealed": "AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66",
        ],
        ["plaintext": "", "purpose": "attempt", "sealed": "AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo"],
    ]
    for one in cases {
        #expect(sealer.open(one["purpose"]!.string!, one["sealed"]!.string!) == one["plaintext"]?.string)
    }
}

private func secrets(_ letter: String) throws -> ZitadelSecret {
    try ZitadelSecret(String(repeating: letter, count: 32))
}

@Test private func RefusesTheSecrets() throws {
    for list in [[], [try ZitadelSecret("short")]] as [[ZitadelSecret]] {
        let error = #expect(throws: ZitadelAuthError.self) { _ = try ZitadelSealer(list) }
        #expect(error?.field == "secrets")
    }
}

@Test private func OpensWhatItSealedAlsoAfterANewFirstSecret() throws {
    let sealer = try ZitadelSealer([secrets("a")])
    let value = try sealer.seal("session", "text")
    #expect(try ZitadelSealer([secrets("b"), secrets("a")]).open("session", value) == "text")
}

@Test private func RefusesAChangeAnotherPurposeAnotherSecretAndJunk() throws {
    let sealer = try ZitadelSealer([secrets("a")])
    let value = try sealer.seal("session", "text")
    let changed = String(value.dropLast(2)) + (value.hasSuffix("AA") ? "BB" : "AA")
    #expect(sealer.open("session", changed) == nil)
    #expect(sealer.open("attempt", value) == nil)
    #expect(try ZitadelSealer([secrets("c")]).open("session", value) == nil)
    #expect(sealer.open("session", "%%") == nil)
}
