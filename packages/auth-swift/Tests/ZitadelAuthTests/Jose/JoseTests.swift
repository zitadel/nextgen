import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit
import _CryptoExtras

@testable import ZitadelAuth

private let clock = ZitadelFixedClock()
private let jwt = ZitadelJwt(clock: clock)

private func now() -> Int { Int(clock.now().timeIntervalSince1970) }

private struct Signed {
    let token: String
    let keys: [ZitadelPublicKey]
}

private func signed(_ claims: [(String, ZitadelJSON)], _ header: [(String, ZitadelJSON)] = []) async throws -> Signed {
    let signer = zitadelFakeSigner()
    let token = try await jwt.sign(
        .object(ZitadelJSONObject(claims)), signer: signer, header: ZitadelJSONObject(header))
    return Signed(token: token, keys: [try signer.publicKey()])
}

private func code(
    _ token: String, _ keys: [ZitadelPublicKey], _ want: ZitadelJwt.Expectation = ZitadelJwt.Expectation()
) async -> String? {
    await errorCode { _ = try await jwt.verify(token, keys: { _ in keys }, expecting: want) }
}

/// A new private key in PEM form.
private func newPem(_ algorithm: String) throws -> String {
    switch algorithm {
    case "ES256": return P256.Signing.PrivateKey().pemRepresentation
    case "ES384": return P384.Signing.PrivateKey().pemRepresentation
    case "EdDSA":
        // PKCS #8 of an Ed25519 key (RFC 8410).
        let der =
            Data([48, 46, 2, 1, 0, 48, 5, 6, 3, 43, 101, 112, 4, 34, 4, 32])
            + Curve25519.Signing.PrivateKey().rawRepresentation
        return "-----BEGIN PRIVATE KEY-----\n\(der.base64EncodedString())\n-----END PRIVATE KEY-----"
    default: return try _RSA.Signing.PrivateKey(keySize: .bits2048).pemRepresentation
    }
}

private let badPem = "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----"

private func field(_ work: () throws -> Void) -> String? {
    do {
        try work()
        return nil
    } catch let error as ZitadelAuthError {
        return "\(error.code.rawValue) \(error.field ?? "")"
    } catch {
        return "\(error)"
    }
}

private enum Times: Sendable {
    case expired, noExpiry, notYet, issuer, audience, type

    var claims: [(String, ZitadelJSON)] {
        switch self {
        case .expired: [("exp", ZitadelJSON(now() - 100))]
        case .noExpiry: []
        case .notYet: [("exp", ZitadelJSON(now() + 100)), ("nbf", ZitadelJSON(now() + 100))]
        case .issuer: [("exp", ZitadelJSON(now() + 100)), ("iss", "x")]
        case .audience: [("exp", ZitadelJSON(now() + 100)), ("aud", ["x"])]
        case .type: [("exp", ZitadelJSON(now() + 100))]
        }
    }

    var want: ZitadelJwt.Expectation {
        switch self {
        case .issuer: .init(issuer: "i")
        case .audience: .init(audiences: ["a"])
        case .type: .init(types: ["at+jwt"])
        default: .init()
        }
    }
}

// Swift keeps the Base64URL helpers internal, so no test has to look for them in the module.
@Suite private struct CheckTime {
    @Test(arguments: [
        (Times.expired, "token_expired"), (.noExpiry, "token_invalid"), (.notYet, "token_invalid"),
        (.issuer, "token_invalid"), (.audience, "token_invalid"), (.type, "token_invalid"),
    ])
    private func refusesAToken(_ one: Times, _ expected: String) async throws {
        let made = try await signed(one.claims)
        #expect(await code(made.token, made.keys, one.want) == expected)
    }

    @Test func refusesATokenOfTheFuture() async throws {
        let future = try await signed([("exp", ZitadelJSON(now() + 2000)), ("iat", ZitadelJSON(now() + 500))])
        #expect(await code(future.token, future.keys) == "token_invalid")
        let slightly = try await signed([("exp", ZitadelJSON(now() - 10)), ("iat", ZitadelJSON(now() + 10))])
        #expect(await code(slightly.token, slightly.keys) == nil)
    }
}

@Suite private struct Claims {
    @Test func acceptsAValidToken() async throws {
        let made = try await signed(
            [("iss", "i"), ("aud", "a"), ("exp", ZitadelJSON(now() + 10))], [("typ", "at+jwt")])
        let claims = try await jwt.verify(
            made.token, keys: { _ in made.keys },
            expecting: .init(issuer: "i", audiences: ["a"], types: ["application/at+jwt"]))
        #expect(claims["iss"]?.string == "i")
    }

    @Test(arguments: [ZitadelJSON.string("a"), ["b", "a"]])
    func readsAnAudienceThatIsTextOrAList(_ audience: ZitadelJSON) async throws {
        let made = try await signed([("aud", audience), ("sub", "x"), ("exp", ZitadelJSON(now() + 10))])
        let claims = try await jwt.verify(made.token, keys: { _ in made.keys }, expecting: .init(audiences: ["a"]))
        #expect(claims["sub"]?.string == "x")
        #expect(claims["aud"] == audience)
    }
}

@Test(arguments: cases("jwe", "cases"))
private func JWEVectors(_ one: Vector) async throws {
    let file = try vectors("jwe")
    let ec = one["key"]?.string == "ec"
    let decrypter = try ZitadelPemDecrypter(
        pem: try #require(file[ec ? "ecPrivateKeyPem" : "privateKeyPem"]?.string),
        algorithm: ec ? "ECDH-ES+A256KW" : "RSA-OAEP-256")
    let plain = try? await decrypter.decrypt(try #require(one["token"]?.string))
    #expect(plain == one["plaintext"]?.string)
    try one.ran()
}

@Suite private struct KeyFileSigner {
    @Test func readsAZitadelKeyFile() async throws {
        let file = ZitadelJSON.object(
            ZitadelJSONObject([("key", .string(try newPem("RS256"))), ("keyId", "7"), ("userId", "svc")]))
        let signer = try ZitadelKeyFileSigner(file.text())
        #expect(signer.subject == "svc")
        let token = try await jwt.sign(["exp": ZitadelJSON(now() + 10)], signer: signer)
        #expect(await code(token, [signer.publicKey()]) == nil)
    }

    @Test(arguments: ["{}", "no json", "{\"key\":\"k\",\"keyId\":\"1\"}"])
    func refuses(_ content: String) {
        #expect(field { _ = try ZitadelKeyFileSigner(content) } == "config_invalid keyFile")
    }
}

@Suite private struct PEMDecrypter {
    @Test func opensAJweAndRefusesAForeignOne() async throws {
        let file = try vectors("jwe")
        let decrypter = try ZitadelPemDecrypter(pem: try #require(file["privateKeyPem"]?.string))
        #expect(try await decrypter.decrypt(try #require(file["cases"]?[0]?["token"]?.string)) == "hello")
        #expect(await errorCode { _ = try await decrypter.decrypt("a.b.c.d.e") } == "token_invalid")
    }

    @Test func refusesAnRsaKeyOfFewerThan2048Bits() throws {
        let weak = try #require(try vectors("jwe")["weakPrivateKeyPem"]?.string)
        #expect(field { _ = try ZitadelPemDecrypter(pem: weak) } == "config_invalid decrypter")
        #expect(field { _ = try ZitadelPemSigner(pem: weak) } == "config_invalid signer")
    }

    @Test func givesASignerAndADecrypterWithTheirKeysRead() throws {
        let pem = try newPem("RS256")
        #expect(try ZitadelPemSigner(pem: pem).publicKey().algorithm == "RS256")
        _ = try ZitadelPemDecrypter(pem: pem)
    }
}

@Suite private struct ParseRefusesBadTokens {
    @Test func roundTripsAndRefusesOtherText() {
        let bytes = Data([251, 255, 254])
        #expect(Base64URL.encode(bytes) == "-__-")
        #expect(Base64URL.decode("-__-") == bytes)
        #expect(Base64URL.decode("a+b=") == nil)
    }

    @Test func tellsAJwtFromAnOpaqueToken() {
        #expect(ZitadelJwt.looksLike("a.b.c"))
        #expect(!ZitadelJwt.looksLike("abc"))
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelJwt.peek("abc") }
    }

    @Test(arguments: ["", "a.b", "a.b.c", "e30.bnVsbA.x"])
    func refusesBadTokens(_ token: String) async throws {
        let keys = try await signed([("exp", ZitadelJSON(now() + 10))]).keys
        #expect(await code(token, keys) == "token_invalid")
    }
}

@Suite private struct SignAndVerifyEveryAlgorithm {
    @Test func signsWithAPemKeyAndShowsOnlyThePublicKey() async throws {
        let signer = try ZitadelPemSigner(pem: try newPem("ES256"), algorithm: "ES256")
        #expect(signer.publicKey().jwk["d"] == nil)
        let token = try await jwt.sign(["exp": ZitadelJSON(now() + 10)], signer: signer)
        #expect(await code(token, [signer.publicKey()]) == nil)
    }

    @Test(arguments: ZitadelStandardAlgorithms.all.map(\.name))
    func signsAndVerifies(_ algorithm: String) async throws {
        let signer = try ZitadelPemSigner(pem: try newPem(algorithm), algorithm: algorithm)
        let token = try await jwt.sign(["sub": "ada", "exp": ZitadelJSON(now() + 10)], signer: signer)
        let claims = try await jwt.verify(token, keys: { _ in [signer.publicKey()] })
        #expect(claims["sub"]?.string == "ada")
        #expect(await code(token, [try zitadelFakeSigner().publicKey()]) == "token_invalid")
    }
}

@Suite private struct SignerRefusesWrongAlgorithm {
    @Test func refusesWhatIsNotAPrivateKey() {
        #expect(field { _ = try ZitadelPemSigner(pem: "hello") } == "config_invalid signer")
    }

    @Test func refusesASignerKeyThatCannotBeRead() {
        #expect(field { _ = try ZitadelPemSigner(pem: badPem) } == "config_invalid signer")
    }

    @Test func refusesADecrypterKeyThatCannotBeRead() {
        #expect(field { _ = try ZitadelPemDecrypter(pem: badPem) } == "config_invalid decrypter")
    }

    @Test func refusesAKeyOfAnotherAlgorithm() throws {
        let pem = try newPem("ES256")
        #expect(field { _ = try ZitadelPemSigner(pem: pem, algorithm: "RS256") } == "config_invalid signer")
    }
}

@Test private func ThumbprintRFC7638Vector() throws {
    let n =
        "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"
    let jwk = ZitadelJSONObject([("kty", "RSA"), ("n", .string(n)), ("e", "AQAB")])
    let key = ZitadelPublicKey(jwk: jwk, algorithm: "RS256")
    #expect(try ZitadelThumbprint.of(key) == "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs")
}

@Test(arguments: cases("thumbprint", "cases"))
private func ThumbprintVectors(_ one: Vector) throws {
    let jwk = try #require(one["jwk"]?.object)
    let key = ZitadelPublicKey(jwk: jwk, algorithm: jwk["alg"]?.string ?? "")
    #expect(try ZitadelThumbprint.of(key) == one["thumbprint"]?.string)
    try one.ran()
}

@Test(arguments: cases("jwt", "refusedKeys"))
private func RefusedKeys(_ one: Vector) async throws {
    let at = ZitadelJwt(clock: clockAt(try vectors("jwt")["now"]))
    let jwk = try #require(one["jwk"]?.object)
    let key = ZitadelPublicKey(jwk: jwk, algorithm: jwk["kty"]?.string == "RSA" ? "RS256" : "ES256")
    let token = try #require(one["token"]?.string)
    #expect(await errorCode { _ = try await at.verify(token, keys: { _ in [key] }) } == "token_invalid")
    try one.ran()
}

@Suite private struct VerifyRefusesNoneAndCritical {
    @Test func refusesAChangedTokenAnotherKeyNoneAndCrit() async throws {
        let made = try await signed([("exp", ZitadelJSON(now() + 10))])
        let parts = made.token.split(separator: ".")
        let body = Base64URL.encode(Data("{\"exp\":\(now() + 99)}".utf8))
        let none = "\(Base64URL.encode(Data("{\"alg\":\"none\"}".utf8))).\(Base64URL.encode(Data("{}".utf8)))."
        let other = try await signed([("exp", ZitadelJSON(now() + 10))]).token
        for bad in ["\(parts[0]).\(body).\(parts[2])", none, other, "a.b", "!.!.!"] {
            #expect(await code(bad, made.keys) == "token_invalid", "\(bad)")
        }
        let crit = try await signed([("exp", ZitadelJSON(now() + 10))], [("crit", ["x"])])
        #expect(await code(crit.token, crit.keys) == "token_invalid")
    }

    @Test func listsOnlyAsymmetricAlgorithms() {
        #expect(ZitadelStandardAlgorithms.all.map(\.name) == ["RS256", "PS256", "ES256", "ES384", "EdDSA"])
    }
}
