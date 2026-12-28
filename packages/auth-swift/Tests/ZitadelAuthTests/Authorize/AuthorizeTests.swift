import Foundation
import Testing

@testable import ZitadelAuth

@Test func PKCEVectors() async throws {
    for one in try list(vectors("pkce")["cases"]) {
        #expect(Base64URL.encode(sha256(Data(one["verifier"]!.string!.utf8))) == one["challenge"]?.string)
    }
}
