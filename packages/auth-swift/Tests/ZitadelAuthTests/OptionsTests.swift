import Foundation
import _CryptoExtras
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private struct Receiver: ZitadelLogoutReceiver {
    func receive(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse { ZitadelHttpResponse(status: 200) }
}

private struct Sender: ZitadelProofSender {
    func prove(_ request: ZitadelHttpRequest, token: ZitadelAccessToken?, nonce: String?) async throws
        -> ZitadelHttpRequest
    { request }
}

private func refused(_ options: ZitadelAuthOptions) -> String? {
    do {
        _ = try ZitadelAuth(try ZitadelFakeIssuer().config(), options: options)
        return nil
    } catch { return (error as? ZitadelAuthError)?.description }
}

// A receiver without a handler and a key without a public part do not compile.
@Test("refuses %s", arguments: ["/logout", "{x}", ""])
private func MissingPartsAreRefused(_ name: String) {
    #expect(
        refused(ZitadelAuthOptions(logoutReceivers: [name: Receiver()])) == "config_invalid (logoutReceivers)")
}

@Suite private struct DPoPNeedsAKeyThatItCanUse {
    @Test("builds with an ES256 key") func buildsWithAnES256Key() throws {
        let auth = try ZitadelAuth(
            ZitadelFakeIssuer().config(), options: ZitadelAuthOptions(dpop: zitadelFakeSigner()))
        #expect(try auth.tokens.service().proof is ZitadelDPoPSender)
    }

    @Test("refuses %s") func refusesAnRS256Key() throws {
        let key = try _RSA.Signing.PrivateKey(keySize: .bits2048)
        let signer = try ZitadelPemSigner(pem: key.pemRepresentation)
        #expect(refused(ZitadelAuthOptions(dpop: signer)) == "config_invalid (dpop)")
    }

    @Test("refuses %s") func refusesTwoProofs() {
        let options = ZitadelAuthOptions(proofSender: Sender(), dpop: zitadelFakeSigner())
        #expect(refused(options) == "config_invalid (proofSender)")
    }
}
