import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func SignatureVectors() async throws {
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

@Test private func Signature() async throws {
    let signer = zitadelFakeSigner()
    let clock = ZitadelFixedClock()
    let sent = try await ZitadelHttpSignatureSender(signer, clock: clock).prove(
        ZitadelHttpRequest(method: "GET", url: "https://api.example.com/a"), token: nil, nonce: "n")
    func code(_ request: ZitadelHttpRequest) async throws -> String? {
        let checker = try ZitadelHttpSignatureChecker(
            keys: [try signer.publicKey()], clock: clock, replayProtection: false)
        return await errorCode { _ = try await checker.check(request, claims: ZitadelJSONObject()) }
    }
    // The padding of the signature can be left out.
    var unpadded = sent
    let header = sent.headers["signature"] ?? ""
    unpadded.headers.set("signature", "sig1=:" + header.dropFirst(6).filter { $0 != "=" && $0 != ":" } + ":")
    #expect(header.contains("="))
    #expect(try await code(unpadded) == nil)
    // The time is digits only: a fraction is refused before the signature is checked.
    var fraction = sent
    let input = sent.headers["signature-input"] ?? ""
    let at = Int(clock.now().timeIntervalSince1970)
    let changed = input.replacingOccurrences(of: "created=\(at)", with: "created=\(at).0")
    fraction.headers.set("signature-input", changed)
    let params = String(changed.dropFirst("sig1=".count))
    var base = ""
    for (name, value) in [("@method", "GET"), ("@authority", "api.example.com"), ("@path", "/a"), ("@query", "?")] {
        base += "\"\(name)\": \(value)\n"
    }
    let signature = try await signer.sign(Data((base + "\"@signature-params\": \(params)").utf8))
    fraction.headers.set("signature", "sig1=:\(signature.base64EncodedString()):")
    #expect(try await code(fraction) == "proof_invalid")
}
