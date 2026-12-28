import Testing

@testable import ZitadelAuth

@Test func OpenSharedVectors() throws {
    let file = try vectors("cookie")
    let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
    for one in try list(file["cases"]) {
        #expect(sealer.open(one["purpose"]!.string!, one["sealed"]!.string!) == one["plaintext"]?.string)
    }
}
