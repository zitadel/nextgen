import Testing

@testable import ZitadelAuth

@Test private func MetadataVectors() async throws {
    try await each("metadata", "cases") { one in
        let code = await errorCode {
            _ = try ZitadelServerMetadata.parse(try #require(one["document"]), issuer: one["issuer"]!.string!)
        }
        #expect(code == one["error"]?.string, "\(one["name"]!.text())")
    }
}
