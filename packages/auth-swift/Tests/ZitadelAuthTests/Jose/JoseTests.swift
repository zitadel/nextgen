import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test func ThumbprintVectors() throws {
    for one in try list(vectors("thumbprint")["cases"]) {
        let key = ZitadelPublicKey(jwk: try #require(one["jwk"]?.object), algorithm: "RS256")
        #expect(try ZitadelThumbprint.of(key) == one["thumbprint"]?.string)
    }
}

@Test func JWEVectors() async throws {
    let file = try vectors("jwe")
    for one in try list(file["cases"]) {
        let token = one["token"]!.string!
        let ec = one["key"]?.string == "ec"
        let name = one["name"]!.string!
        var plain: String?
        do {
            let decrypter = try ZitadelPemDecrypter(
                pem: file[ec ? "ecPrivateKeyPem" : "privateKeyPem"]!.string!,
                algorithm: ec ? "ECDH-ES+A256KW" : "RSA-OAEP-256")
            plain = try await decrypter.decrypt(token)
        } catch {
            plain = nil
        }
        #expect(plain == one["plaintext"]?.string, "\(name)")
    }
    #expect(throws: (any Error).self) { _ = try ZitadelPemDecrypter(pem: file["weakPrivateKeyPem"]!.string!) }
}

@Test func RefusedKeys() async throws {
    let file = try vectors("jwt")
    let jwt = ZitadelJwt(clock: clockAt(file["now"]))
    for one in try list(file["refusedKeys"]) {
        let jwk = try #require(one["jwk"]?.object)
        let key = ZitadelPublicKey(jwk: jwk, algorithm: jwk["kty"]?.string == "RSA" ? "RS256" : "ES256")
        let code = await errorCode { _ = try await jwt.verify(one["token"]!.string!, keys: { _ in [key] }) }
        #expect(code == "token_invalid", "\(one["name"]!.text())")
    }
}
