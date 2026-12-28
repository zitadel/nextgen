import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func JWTVectors() async throws {
    let file = try vectors("jwt")
    let clock = clockAt(file["now"])
    let set = ZitadelKeySet(
        url: "\(file["issuer"]!.string!)/keys",
        services: ZitadelServices(http: always(200, file["jwks"]), clock: clock))
    let verifier = ZitadelLocalVerifier(
        keys: { { try await set.keys($0) } }, dialect: ZitadelV4Dialect(), clock: clock)
    let want = ZitadelExpectation(
        issuer: try ZitadelIssuer(file["issuer"]!.string!),
        audiences: [try ZitadelAudience(file["audience"]!.string!)])
    try await each("jwt", "cases") { one in
        let code = await errorCode {
            _ = try await verifier.verify(try ZitadelAccessToken(one["token"]!.string!), expecting: want)
        }
        #expect(code == one["error"]?.string, "\(one["name"]!.text())")
    }
}

private func refusedByTheServer(_ extra: ZitadelJSONObject, without: [String] = []) async throws -> String? {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    var claims = ZitadelJSONObject([
        ("active", true), ("iss", .string(issuer.issuer)), ("aud", .string(issuer.clientId)), ("sub", "u"),
        ("exp", ZitadelJSON(Int(issuer.clock.now().timeIntervalSince1970) + 600)),
    ])
    for (name, value) in extra { claims[name] = value }
    for name in without { claims[name] = nil }
    let body = Data(ZitadelJSON.object(claims).text().utf8)
    issuer.answer("/introspect") { ZitadelHttpResponse(status: 200, body: body) }
    let want = ZitadelExpectation(
        issuer: try ZitadelIssuer(issuer.issuer), audiences: [try ZitadelAudience(issuer.clientId)])
    return await errorCode {
        _ = try await ZitadelRemoteVerifier(auth.tokenClient, services: issuer.services)
            .verify(try ZitadelAccessToken("opaque"), expecting: want)
    }
}

@Suite private struct IntrospectionNeedsExpiryIssuerAndStart {
    @Test func refusesATokenWithoutExp() async throws {
        #expect(try await refusedByTheServer(ZitadelJSONObject(), without: ["exp"]) == "token_invalid")
    }

    @Test func refusesATokenThatIsNotValidYet() async throws {
        let later = ZitadelJSONObject([("nbf", ZitadelJSON(4_000_000_000))])
        #expect(try await refusedByTheServer(later) == "token_invalid")
    }

    @Test func refusesARefreshTokenThatIntrospectionCallsActive() async throws {
        let refresh = ZitadelJSONObject([("token_type", "refresh_token")])
        #expect(try await refusedByTheServer(refresh) == "token_invalid")
    }

    @Test func refusesATokenWithoutAnIssuer() async throws {
        #expect(try await refusedByTheServer(ZitadelJSONObject(), without: ["iss"]) == "token_invalid")
    }
}

@Suite private struct IntrospectionRefusesInactive {
    @Test func keepsAPositiveAnswerForTheGivenTime() async throws {
        let issuer = ZitadelFakeIssuer()
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
        let body = Data(
            ZitadelJSON.object(
                ZitadelJSONObject([
                    ("active", true), ("iss", .string(issuer.issuer)), ("aud", ZitadelJSON([issuer.clientId])),
                    ("sub", "u"), ("amr", ZitadelJSON(["pwd"])),
                    ("exp", ZitadelJSON(Int(issuer.clock.now().timeIntervalSince1970) + 600)),
                ])
            ).text().utf8)
        issuer.answer("/introspect") { ZitadelHttpResponse(status: 200, body: body) }
        let verifier = ZitadelRemoteVerifier(auth.tokenClient, services: issuer.services, cacheForSeconds: 30)
        let want = ZitadelExpectation(
            issuer: try ZitadelIssuer(issuer.issuer), audiences: [try ZitadelAudience(issuer.clientId)])
        _ = try await verifier.verify(try ZitadelAccessToken("opaque"), expecting: want)
        _ = try await verifier.verify(try ZitadelAccessToken("opaque"), expecting: want)
        #expect(issuer.requests.filter { $0.url.path == "/introspect" }.count == 1)
    }

    @Test func refusesAnInactiveToken() async throws {
        let inactive = ZitadelJSONObject([("active", false)])
        #expect(try await refusedByTheServer(inactive) == "token_invalid")
    }
}
