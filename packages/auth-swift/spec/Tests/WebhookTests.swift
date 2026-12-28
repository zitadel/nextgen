import Crypto
import Foundation
import Testing
import ZitadelAuth

private let key = "0123456789abcdef0123456789abcdef"
private let sent = #"{"event":"user.added"}"#

private func hook(_ at: Date?, _ body: String = sent) -> ZitadelHttpRequest {
    var headers = ZitadelHeaders()
    if let at {
        let time = Int(at.timeIntervalSince1970)
        let mac = HMAC<SHA256>.authenticationCode(
            for: Data("\(time).\(sent)".utf8), using: SymmetricKey(data: Data(key.utf8)))
        headers.set("zitadel-signature", "t=\(time),v1=\(mac.map { String(format: "%02x", $0) }.joined())")
    }
    return ZitadelHttpRequest(
        method: "POST", url: "https://app.example.com/hook", headers: headers, body: Data(body.utf8))
}

@Test private func ASignedCallOfTheServerIsAccepted() async throws {
    let verifier = try ZitadelWebhookVerifier(ZitadelSecret(key))
    #expect(try await verifier.verify(hook(Date())) == Data(sent.utf8))
}

@Test private func ACallThatIsUnsignedOldChangedOrRepeatedIsRefused() async throws {
    let verifier = try ZitadelWebhookVerifier(
        ZitadelSecret(key), replay: ZitadelReplayGuard(try ZitadelMemoryCache()))
    let now = Date()
    for bad in [hook(nil), hook(now - 3600), hook(now, sent + " ")] {
        #expect(await errorCode { _ = try await verifier.verify(bad) } != nil)
    }
    _ = try await verifier.verify(hook(now))
    #expect(await errorCode { _ = try await verifier.verify(hook(now)) } != nil)
}
