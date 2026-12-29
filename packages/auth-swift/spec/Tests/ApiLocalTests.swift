import Foundation
import Testing
import ZitadelAuth

@Test private func AnAPIRefusesTheTokenOfAnotherAPI() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let other = try app.auth.resource(ZitadelResourceUrl(billing))
    #expect(await refused(other, token) == .tokenInvalid)
}

@Test("refuses a changed token") private func AnAPIRefusesAChangedToken() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let resource = try app.auth.resource(ZitadelResourceUrl(api))
    #expect(await refused(resource, token + "x") == .tokenInvalid)
}
