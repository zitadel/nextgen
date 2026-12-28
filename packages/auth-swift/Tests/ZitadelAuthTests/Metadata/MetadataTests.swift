import Testing

@testable import ZitadelAuth

@Test func MetadataVectors() async throws {
    for one in try list(vectors("metadata")["cases"]) {
        let code = await errorCode {
            _ = try ZitadelServerMetadata.parse(try #require(one["document"]), issuer: one["issuer"]!.string!)
        }
        #expect(code == one["error"]?.string, "\(one["name"]!.text())")
    }
}
