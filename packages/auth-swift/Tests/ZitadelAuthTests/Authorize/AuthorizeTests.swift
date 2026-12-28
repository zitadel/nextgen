import Foundation
import Testing

@testable import ZitadelAuth

@Test func PKCEVectors() async throws {
    try await each("pkce", "cases") { one in
        #expect(Base64URL.encode(sha256(Data(one["verifier"]!.string!.utf8))) == one["challenge"]?.string)
    }
}
