import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func ThumbprintVectors() async throws {
    try await each("thumbprint", "cases") { one in
        let key = ZitadelPublicKey(jwk: try #require(one["jwk"]?.object), algorithm: "RS256")
        #expect(try ZitadelThumbprint.of(key) == one["thumbprint"]?.string)
    }
}

@Test private func JWEVectors() async throws {
    let file = try vectors("jwe")
    try await each("jwe", "cases") { one in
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

@Test private func RefusedKeys() async throws {
    let file = try vectors("jwt")
    let jwt = ZitadelJwt(clock: clockAt(file["now"]))
    try await each("jwt", "refusedKeys") { one in
        let jwk = try #require(one["jwk"]?.object)
        let key = ZitadelPublicKey(jwk: jwk, algorithm: jwk["kty"]?.string == "RSA" ? "RS256" : "ES256")
        let code = await errorCode { _ = try await jwt.verify(one["token"]!.string!, keys: { _ in [key] }) }
        #expect(code == "token_invalid", "\(one["name"]!.text())")
    }
}
