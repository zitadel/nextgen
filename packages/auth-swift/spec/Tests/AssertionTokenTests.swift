import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

@Test private func AMachineKeyGetsAToken() async throws {
    let app = try await App.start()
    let source = try app.auth.tokens.assertion(
        subject: "robot", signer: zitadelFakeSigner(), scopes: [ZitadelScope("openid")],
        resource: ZitadelResourceUrl(api))
    #expect(try await !source.token().reveal().isEmpty)
}

@Test private func AFileThatIsNotAKeyIsRefused() {
    let error = #expect(throws: ZitadelAuthError.self) {
        _ = try ZitadelKeyFileSigner(#"{"type":"serviceaccount"}"#)
    }
    #expect(error?.code == .configInvalid)
}
