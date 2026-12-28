import Foundation
import Testing

@testable import ZitadelAuth

@Test func SignatureVectors() async throws {
    let file = try vectors("http_signature")
    try await each("http_signature", "cases") { one in
        let checker = try ZitadelHttpSignatureChecker(
            keys: publicKeys(file["jwks"]), clock: clockAt(file["now"]), maxAgeSeconds: file["maxAgeSeconds"]!.int!)
        let request = ZitadelHttpRequest(
            method: one["method"]!.string!, url: one["url"]!.string!, headers: headers(one["headers"]),
            body: Data((one["body"]?.string ?? "").utf8))
        let code = await errorCode { _ = try await checker.check(request, claims: ZitadelJSONObject()) }
        #expect((code == nil) == one["valid"]?.bool, "\(one["name"]!.text()) \(code ?? "")")
    }
}
