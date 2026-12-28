import Testing

@testable import ZitadelAuth

@Test func privateAddressVectors() throws {
    let file = try vectors("addresses")
    for one in try list(file["private"]) { #expect(isPrivateAddress(one.string!), "\(one.string!)") }
    for one in try list(file["public"]) { #expect(!isPrivateAddress(one.string!), "\(one.string!)") }
}
