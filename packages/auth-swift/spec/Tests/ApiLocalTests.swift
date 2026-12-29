import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

private func inMemory() throws -> (ZitadelFakeIssuer, ZitadelProtectedResource) {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    return (issuer, try auth.resource(ZitadelResourceUrl(api)))
}

@Test("accepts a token for this API and refuses one for another")
private func AcceptsATokenForThisAPIAndRefusesOneForAnother() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let callers = ZitadelProtectedResourceOptions(callers: [.user, .service])
    let mine = try app.auth.resource(ZitadelResourceUrl(api), options: callers)
    let other = try app.auth.resource(ZitadelResourceUrl(billing), options: callers)
    #expect(await refused(mine, token) == nil)
    #expect(await refused(other, token) == .tokenInvalid)
}

@Test("accepts an unchanged token") private func AcceptsAnUnchangedToken() async throws {
    let (issuer, resource) = try inMemory()
    let token = try await issuer.token(ZitadelJSONObject([("aud", .string(api))]))
    #expect(await refused(resource, token) == nil)
}

@Test("refuses a changed token") private func RefusesAChangedToken() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let resource = try app.auth.resource(ZitadelResourceUrl(api))
    #expect(await refused(resource, token + "x") == .tokenInvalid)
}

@Test("refuses an expired token") private func RefusesAnExpiredToken() async throws {
    let (issuer, resource) = try inMemory()
    let token = try await issuer.token(ZitadelJSONObject([("aud", .string(api)), ("exp", ZitadelJSON(1_000_000))]))
    #expect(await refused(resource, token) == .tokenExpired)
}

@Test("refuses a token in the address") private func RefusesATokenInTheAddress() async throws {
    let (issuer, resource) = try inMemory()
    let token = try await issuer.token(ZitadelJSONObject([("aud", .string(api))]))
    let answer = await resource.decide(ZitadelHttpRequest(url: "\(api)/x?access_token=\(token)"))
    #expect(answer.refusal != nil)
}
