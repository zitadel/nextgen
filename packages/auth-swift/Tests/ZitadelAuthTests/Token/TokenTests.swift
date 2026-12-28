import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func ResourceVectorAudiences() async throws {
    try await each("resources", "audience") { one in
        let name = one["name"]!.text()
        let issuer = ZitadelFakeIssuer()
        var options = ZitadelAuthOptions(services: issuer.services)
        if one["dialect"]?.string == "v5" { options.dialect = ZitadelV5Dialect() }
        let auth = try ZitadelAuth(issuer.config(), options: options)
        let access = try await issuer.token(ZitadelJSONObject([("aud", one["aud"]!)]))
        let body = ZitadelJSON.object(
            ZitadelJSONObject([
                ("access_token", .string(access)), ("token_type", "Bearer"), ("refresh_token", "rotated"),
                ("expires_in", ZitadelJSON(60)),
            ])
        ).text()
        issuer.answer("/token") { ZitadelHttpResponse(status: 200, body: Data(body.utf8)) }
        let resource = try ZitadelResourceUrl(one["resource"]!.string!)
        var session = try zitadelFakeUserSession(clock: issuer.clock)
        session.tokens.refreshToken = try ZitadelRefreshToken("old")
        session.requestedResources = [resource: one["project"]?.string]
        var accepted = true
        var next: ZitadelUserSession
        do {
            next = try await auth.tokens.accessTokenFor(session, resource: resource)
        } catch let error as ZitadelResourceTokenError {
            accepted = false
            next = error.session
        }
        #expect(accepted == one["accepted"]?.bool, "\(name)")
        // The refused token is not kept, the rotated refresh token is.
        #expect((next.resourceTokens[resource] != nil) == accepted, "\(name)")
        #expect(next.tokens.refreshToken?.reveal() == "rotated", "\(name)")
    }
}
