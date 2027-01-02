import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func post(_ issuer: ZitadelFakeIssuer, _ path: String, _ form: [(String, String)]) async throws
    -> ZitadelHttpResponse
{
    try await issuer.send(
        ZitadelHttpRequest(
            method: "POST", url: issuer.issuer + path,
            headers: ["content-type": "application/x-www-form-urlencoded"],
            body: Data(ZitadelForm.encode(form).utf8)))
}

private func json(_ response: ZitadelHttpResponse) throws -> ZitadelJSON { try ZitadelJSON.parse(response.body) }

@Suite private struct FakeIssuerSignsTokens {
    @Test func signsTokensThatItsOwnKeysVerify() async throws {
        let issuer = ZitadelFakeIssuer()
        let key = try issuer.publicKey()
        let claims = try await ZitadelJwt(clock: issuer.clock).verify(try await issuer.token(), keys: { _ in [key] })
        #expect(claims["iss"]?.string == issuer.issuer)
        #expect(try await issuer.send(ZitadelHttpRequest(url: "\(issuer.issuer)/nothing")).status == 404)
    }

    @Test func givesAServiceTokenForTheClientCredentialsGrant() async throws {
        let answer = try await post(
            ZitadelFakeIssuer(), "/token",
            [("grant_type", "client_credentials"), ("resource", "https://api.example.com")])
        #expect(try json(answer)["expires_in"]?.int == 300)
    }

    @Test func buildsALogoutTokenForAUserThatLoggedIn() async throws {
        let issuer = ZitadelFakeIssuer()
        issuer.logIn(ZitadelFakeUser.named("grace").withMfa())
        #expect(issuer.claims["sub"]?.string == "grace")
        #expect(issuer.claims["amr"] == ["mfa"])
        let logout = try await issuer.logoutToken(userId: "grace")
        #expect(try ZitadelJwt.peek(logout)["sub"]?.string == "grace")
    }

    @Test func signsUserServiceAndLogoutTokens() async throws {
        let issuer = ZitadelFakeIssuer()
        let tokens = [
            (try await issuer.token(ZitadelFakeUser.named("ada"), audience: "a"), "sub", "ada"),
            (try await issuer.serviceToken(clientId: "job", audience: "https://api.example.com"), "sub", "job"),
            (try await issuer.logoutToken(userId: "ada", sessionId: "sid"), "sid", "sid"),
        ]
        for (token, claim, want) in tokens {
            let claims = try ZitadelJwt.peek(token)
            #expect(claims[claim]?.string == want)
            #expect(claims["iss"]?.string == issuer.issuer)
        }
    }
}

@Suite private struct TransportAndIssuer {
    @Test func recordsRevokedTokens() async throws {
        let issuer = ZitadelFakeIssuer()
        _ = try await post(issuer, "/revoke", [("token", "one")])
        #expect(issuer.revoked == ["one"])
    }

    @Test func sendsABrowserBackWithACode() async throws {
        let issuer = ZitadelFakeIssuer()
        let address = "\(issuer.issuer)/authorize?redirect_uri=https://app.example.com/cb&state=s"
        let answer = try await issuer.send(ZitadelHttpRequest(url: address))
        let back = try #require(answer.headers["location"].flatMap(ZitadelURL.init))
        #expect(back.queryValue("state") == "s")
        #expect(back.queryValue("code")?.isEmpty == false)
    }

    @Test func doesNotAcceptATokenThatItDidNotSign() async throws {
        let answer = try await post(ZitadelFakeIssuer(), "/introspect", [("token", "nonsense")])
        #expect(try json(answer) == ["active": false])
    }

    @Test func answersThroughABrokenTransport() async throws {
        let issuer = ZitadelFakeIssuer()
        let transport = ZitadelScriptedTransport(issuer)
        transport.failNext(1)
        let request = ZitadelHttpRequest(url: "\(issuer.issuer)/.well-known/openid-configuration")
        await #expect(throws: (any Error).self) { _ = try await transport.send(request) }
        #expect(try await transport.send(request).status == 200)
    }
}

@Test(arguments: [
    ("https://app.example.com/auth/callback", 302), ("http://localhost:3000/auth/callback", 302),
    ("http://evil.example.com/", 400), ("//evil.example.com", 400), ("javascript:alert(1)", 400),
    ("https://a@app.example.com/", 400), ("https://app.example.com/#x", 400), ("/relative", 400),
])
private func TheFakeLoginRedirectsOnlyToSafeAddresses(_ redirect: String, _ status: Int) async throws {
    let issuer = ZitadelFakeIssuer()
    let query = ZitadelForm.encode([("client_id", issuer.clientId), ("redirect_uri", redirect)])
    let response = try await issuer.send(ZitadelHttpRequest(url: "\(issuer.issuer)/authorize?\(query)"))
    #expect(response.status == status)
}

@Test("answers %s with %d") private func answersARedirectWithItsStatus() async throws {
    let cases: [(String, Int)] = [
        ("https://app.example.com/auth/callback", 302), ("http://localhost:3000/auth/callback", 302),
        ("http://evil.example.com/", 400), ("//evil.example.com", 400), ("javascript:alert(1)", 400),
        ("https://a@app.example.com/", 400), ("https://app.example.com/#x", 400), ("/relative", 400),
    ]
    for (redirect, status) in cases {
        let issuer = ZitadelFakeIssuer()
        let query = ZitadelForm.encode([("client_id", issuer.clientId), ("redirect_uri", redirect)])
        let answer = try await issuer.send(ZitadelHttpRequest(url: "\(issuer.issuer)/authorize?\(query)"))
        #expect(answer.status == status)
    }
}
