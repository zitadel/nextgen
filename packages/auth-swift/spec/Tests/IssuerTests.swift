import Foundation
import Testing
import ZitadelAuth

@Test private func AnAnswerOfAnotherIssuerIsRefused() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = changed(try await app.callback(), ["iss": "https://evil.example.com"])
    #expect(try await app.send(callback, jar: app.jar).status == 400)
}

@Test("is a configuration error when it differs by a trailing slash")
private func AnIssuerThatDiffersByATrailingSlashIsAConfigurationError() async throws {
    let app = try await App.start("zitadel/")
    #expect(await errorCode { try await app.auth.ready() } == .configInvalid)
}

@Test private func TheAnswerOfTheIssuerOfTheLoginIsAccepted() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = try await app.callback()
    #expect(try await app.send(callback, headers: [("cookie", app.jar.header)]).status < 400)
}

@Test private func AnAnswerWithoutTheIssuerOfAServerThatSendsItIsRefused() async throws {
    var found = try await App.start().auth.metadata()
    found.authorizationResponseIssParameterSupported = true
    let app = try await App.start(options: ZitadelAuthOptions(serverMetadata: found))
    try app.protect()
    let callback = changed(try await app.callback(), ["iss": nil])
    #expect(try await app.send(callback, headers: [("cookie", app.jar.header)]).status == 400)
}
