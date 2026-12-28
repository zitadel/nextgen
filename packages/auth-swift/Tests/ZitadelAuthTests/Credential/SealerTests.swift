import Testing

@testable import ZitadelAuth

@Test func OpenSharedVectors() async throws {
    let file = try vectors("cookie")
    let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
    try await each("cookie", "cases") { one in
        #expect(sealer.open(one["purpose"]!.string!, one["sealed"]!.string!) == one["plaintext"]?.string)
    }
}
