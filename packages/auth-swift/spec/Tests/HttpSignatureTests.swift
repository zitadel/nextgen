import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

private let target = ZitadelHttpRequest(url: "https://orders.example.com/x")

@Test("refuses a request that was sent before") private func RefusesARequestThatWasSentBefore() async throws {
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

@Test("needs the signature when the API checks it") private func NeedsTheSignatureWhenTheAPIChecksIt() async throws {
    let key = zitadelFakeSigner()
    let app = try await App.start()
    let proofs: [any ZitadelProofChecker] = [try ZitadelHttpSignatureChecker(keys: [key.publicKey()])]
    let options = ZitadelProtectedResourceOptions(callers: [.user, .service], proofs: proofs)
    try app.protect("/api", try app.auth.resource(ZitadelResourceUrl(api), options: options))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    let headers: ZitadelHeaders = ["authorization": "Bearer \(token.reveal())"]
    let unsigned = try await app.send("/api", headers: [("authorization", "Bearer \(token.reveal())")])
    #expect(unsigned.status == 401)
    let plain = ZitadelHttpRequest(url: "\(api)/api", headers: headers)
    let signed = try await ZitadelHttpSignatureSender(key).prove(plain, token: token, nonce: nil)
    let arriving = ZitadelHttpRequest(method: signed.method, url: "\(app.url)/api", headers: signed.headers)
    #expect(try await ZitadelURLSessionClient().send(arriving).status == 200)
}

@Test("refuses a request whose body was changed") private func RefusesARequestWhoseBodyWasChanged() async throws {
    let key = zitadelFakeSigner()
    let checker = try ZitadelHttpSignatureChecker(keys: [key.publicKey()])
    let posted = ZitadelHttpRequest(method: "POST", url: "https://orders.example.com/x", body: Data("{}".utf8))
    var signed = try await ZitadelHttpSignatureSender(key).prove(posted, token: nil, nonce: nil)
    signed.body = Data("[]".utf8)
    let changed = signed
    #expect(await errorCode { _ = try await checker.check(changed, claims: ZitadelClaims()) } != nil)
}
