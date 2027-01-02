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

@Test("accepts a signed call once") private func AcceptsASignedCallOnce() async throws {
    let verifier = try ZitadelWebhookVerifier(
        ZitadelSecret(key), replay: ZitadelReplayGuard(try ZitadelMemoryCache()))
    let now = Date()
    #expect(try await verifier.verify(hook(now)) == Data(sent.utf8))
    #expect(await errorCode { _ = try await verifier.verify(hook(now)) } == .webhookInvalid)
}

@Test("refuses a body that was changed") private func RefusesABodyThatWasChanged() async throws {
    let verifier = try ZitadelWebhookVerifier(ZitadelSecret(key))
    #expect(await errorCode { _ = try await verifier.verify(hook(Date(), "[]")) } == .webhookInvalid)
    #expect(await errorCode { _ = try await verifier.verify(hook(Date(), sent + " ")) } == .webhookInvalid)
}

@Test("refuses an old call") private func RefusesAnOldCall() async throws {
    let verifier = try ZitadelWebhookVerifier(ZitadelSecret(key))
    #expect(await errorCode { _ = try await verifier.verify(hook(Date().addingTimeInterval(-3600))) } == .webhookInvalid)
}

@Test("refuses a call without a signature") private func RefusesACallWithoutASignature() async throws {
    let verifier = try ZitadelWebhookVerifier(ZitadelSecret(key))
    #expect(await errorCode { _ = try await verifier.verify(hook(nil)) } == .webhookInvalid)
}
