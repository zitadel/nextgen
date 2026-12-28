import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

private let target = ZitadelHttpRequest(url: "https://orders.example.com/x")

@Test private func ASignedRequestIsAcceptedOnce() async throws {
    let key = zitadelFakeSigner()
    let checker = try ZitadelHttpSignatureChecker(
        keys: [key.publicKey()], replay: ZitadelReplayGuard(try ZitadelMemoryCache()))
    let signed = try await ZitadelHttpSignatureSender(key).prove(target, token: nil, nonce: nil)
    _ = try await checker.check(signed, claims: ZitadelClaims())
    #expect(await errorCode { _ = try await checker.check(signed, claims: ZitadelClaims()) } == .proofRepeated)
}

@Test private func ARequestWithoutAValidSignatureIsRefused() async throws {
    let key = zitadelFakeSigner()
    let checker = try ZitadelHttpSignatureChecker(keys: [key.publicKey()])
    #expect(await errorCode { _ = try await checker.check(target, claims: ZitadelClaims()) } != nil)
    var signed = try await ZitadelHttpSignatureSender(key).prove(target, token: nil, nonce: nil)
    signed.method = "DELETE"
    let changed = signed
    #expect(await errorCode { _ = try await checker.check(changed, claims: ZitadelClaims()) } != nil)
}
