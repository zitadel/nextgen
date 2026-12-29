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

private func refusal(_ work: () async throws -> Void) async -> ZitadelAuthError? {
    do {
        try await work()
        return nil
    } catch {
        return error as? ZitadelAuthError
    }
}

@Test private func AServerRefusalOfAnAssertionIsServerRefused() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    faults.state.change { $0.refuse = true }
    let source = try app.auth.tokens.assertion(
        subject: "robot", signer: zitadelFakeSigner(), scopes: [ZitadelScope("openid")],
        resource: ZitadelResourceUrl(api))
    #expect(await errorCode { _ = try await source.token() } == .serverRefused)
}

@Test private func AServerRefusalOfAnAssertionKeepsTheErrorOfTheServer() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    faults.state.change { $0.refuse = true }
    let source = try app.auth.tokens.assertion(
        subject: "robot", signer: zitadelFakeSigner(), scopes: [ZitadelScope("openid")],
        resource: ZitadelResourceUrl(api))
    #expect(await refusal { _ = try await source.token() }?.serverError == "invalid_grant")
}
