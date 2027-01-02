import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func request(_ url: String = "https://a.example/token") -> ZitadelTokenRequest {
    var out = ZitadelTokenRequest(url: url)
    out.set("a", "1")
    return out
}

private func claims(_ jwt: String, _ part: Int) throws -> ZitadelJSON {
    var text = String(jwt.split(separator: ".")[part]).replacingOccurrences(of: "-", with: "+")
        .replacingOccurrences(of: "_", with: "/")
    while text.count % 4 != 0 { text += "=" }
    return try ZitadelJSON.parse(try #require(Data(base64Encoded: text)))
}

@Test private func AddsOnlyTheClientIdWithoutASecret() async throws {
    let out = try await ZitadelPublicCredential(ZitadelClientId("my client")).authenticate(request())
    #expect(out.value("client_id") == "my client" && out.value("a") == "1")
    #expect(out.headers["authorization"] == nil)
}

@Test private func FormEncodesTheBasicHeader() async throws {
    let id = try ZitadelClientId("my client")
    let header = try await ZitadelSecretCredential(id, ZitadelSecret("p:w")).authenticate(request())
    let basic = try #require(header.headers["authorization"]).dropFirst(6)
    #expect(String(decoding: try #require(Data(base64Encoded: String(basic))), as: UTF8.self) == "my+client:p%3Aw")
}

@Test private func PutsTheSecretIntoTheBodyOnRequest() async throws {
    let id = try ZitadelClientId("my client")
    let body = try await ZitadelSecretCredential(id, ZitadelSecret("pw"), placement: .body).authenticate(request())
    #expect(body.value("client_secret") == "pw")
}

@Test private func SendsNoSecretInTheBodyByDefault() async throws {
    let id = try ZitadelClientId("my client")
    let header = try await ZitadelSecretCredential(id, ZitadelSecret("pw")).authenticate(request())
    #expect(header.value("client_secret") == nil)
}

@Test private func SignsAnAssertionForTheServer() async throws {
    let signer = zitadelFakeSigner()
    let id = try ZitadelClientId("app")
    let out = try await ZitadelSignedCredential(signer, clientId: id).authenticate(request())
    let assertion = try #require(out.value("client_assertion"))
    let body = try claims(assertion, 1)
    #expect(body["iss"]?.string == "app" && body["sub"]?.string == "app")
    #expect(body["aud"]?.string == "https://a.example")
    #expect(try claims(assertion, 0)["typ"]?.string == "client-authentication+jwt")
    #expect(body["jti"]?.string?.isEmpty == false)
}

@Test private func UsesTheClientIdAndTheIssuerOfTheRequest() async throws {
    let id = try ZitadelClientId("app")
    var other = ZitadelTokenRequest(url: "https://issuer.example.com/oauth/token")
    other.clientId = id
    other.issuer = "https://issuer.example.com/tenant"
    let second = try await ZitadelSignedCredential(zitadelFakeSigner()).authenticate(other)
    let secondBody = try claims(try #require(second.value("client_assertion")), 1)
    #expect(secondBody["aud"]?.string == "https://issuer.example.com/tenant" && secondBody["sub"]?.string == "app")
    #expect(try claims(try #require(second.value("client_assertion")), 0)["typ"]?.string == "client-authentication+jwt")
}

@Test private func IsRefusedWithoutAnyClientId() async throws {
    let refused = await errorCode {
        _ = try await ZitadelSignedCredential(zitadelFakeSigner()).authenticate(ZitadelTokenRequest(url: "https://a.example"))
    }
    #expect(refused == "config_invalid")
}

@Test private func TheAssertionVerifies() async throws {
    let signer = zitadelFakeSigner()
    let id = try ZitadelClientId("app")
    let out = try await ZitadelSignedCredential(signer, clientId: id).authenticate(request())
    let assertion = try #require(out.value("client_assertion"))
    _ = try await ZitadelJwt().verify(
        assertion, keys: { _ in [try signer.publicKey()] },
        expecting: ZitadelJwtExpectation(issuer: "app", audiences: ["https://a.example"]))
}
