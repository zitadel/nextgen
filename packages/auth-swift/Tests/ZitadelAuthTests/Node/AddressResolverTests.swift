import Testing

@testable import ZitadelAuth

@Test private func privateAddressVectors() async throws {
    try await each("addresses", "private") { one in #expect(isPrivateAddress(one.string!), "\(one.string!)") }
    try await each("addresses", "public") { one in #expect(!isPrivateAddress(one.string!), "\(one.string!)") }
}
