import Foundation
import Testing
import ZitadelAuth

@Test("gets a token without a user and can revoke it") private func GetsATokenWithoutAUserAndCanRevokeIt() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    #expect(!token.reveal().isEmpty)
    try await app.auth.tokens.revoke(token)
}

@Test private func AJobWithARefusedCredentialGetsNoToken() async throws {
    let faults = Faults()
    faults.state.change { $0.refuse = true }
    let app = try await App.start(options: through(faults))
    let source = app.auth.tokens.service(resource: try ZitadelResourceUrl(api))
    let code = await errorCode { _ = try await source.token() }
    #expect(code == .serverRefused || code == .renewalRefused)
}

@Test("reuses the token while it lasts") private func ReusesTheTokenWhileItLasts() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    _ = try await app.auth.tokens.service().token()
    _ = try await app.auth.tokens.service().token()
    #expect(faults.state.value.tokenRequests == 1)
}

@Test("gets a new token before the old one expires") private func GetsANewTokenBeforeTheOldOneExpires() async throws {
    let faults = Faults()
    let app = try await App.start("short", options: through(faults))
    _ = try await app.auth.tokens.service().token()
    _ = try await app.auth.tokens.service().token()
    #expect(faults.state.value.tokenRequests == 2)
}

@Test("fails when the server cannot be reached") private func FailsWhenTheServerCannotBeReached() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    faults.state.change { $0.down = true }
    #expect(await errorCode { _ = try await app.auth.tokens.service().token() } == .serverUnavailable)
}

@Test("passes on the refusal of a client that proves nothing") private func PassesOnTheRefusalOfAClientThatProvesNothing() async throws {
    let faults = Faults(code: "invalid_client")
    let app = try await App.start(options: through(faults))
    faults.state.change { $0.refuse = true }
    let source = app.auth.tokens.service()
    let thrown = await #expect(throws: ZitadelAuthError.self) { _ = try await source.token() }
    #expect(thrown?.serverError == "invalid_client")
}
