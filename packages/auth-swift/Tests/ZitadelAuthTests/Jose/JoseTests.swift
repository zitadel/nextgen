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
    _ token: String, _ keys: [ZitadelPublicKey], _ want: ZitadelJwtExpectation = ZitadelJwtExpectation()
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

    var want: ZitadelJwtExpectation {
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

private let audiences: [ZitadelJSON] = [ZitadelJSON.string("a"), ["b", "a"]]

@Suite private struct Claims {
    @Test func acceptsAValidToken() async throws {
        let made = try await signed(
            [("iss", "i"), ("aud", "a"), ("exp", ZitadelJSON(now() + 10))], [("typ", "at+jwt")])
        let claims = try await jwt.verify(
            made.token, keys: { _ in made.keys },
            expecting: .init(issuer: "i", audiences: ["a"], types: ["application/at+jwt"]))
        #expect(claims["iss"]?.string == "i")
    }

    @Test(arguments: audiences)
    func readsAnAudienceThatIsTextOrAList(_ audience: ZitadelJSON) async throws {
        let made = try await signed([("aud", audience), ("sub", "x"), ("exp", ZitadelJSON(now() + 10))])
        let claims = try await jwt.verify(made.token, keys: { _ in made.keys }, expecting: .init(audiences: ["a"]))
        #expect(claims["sub"]?.string == "x")
        #expect(claims["aud"] == audience)
    }
}

private let jweWeakPrivateKeyPem = try! _RSA.Signing.PrivateKey(unsafeKeySize: .init(bitCount: 1024))
    .pemRepresentation

@Sendable private func flipped(_ part: String) -> String {
    var raw = Base64URL.decode(part) ?? Data()
    raw[raw.startIndex] ^= 1
    return Base64URL.encode(raw)
}

@Sendable private func unusedBit(_ part: String) -> String {
    let alphabet = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_")
    let index = part.last.flatMap { alphabet.firstIndex(of: $0) } ?? 0
    return part.dropLast() + String(alphabet[index + 1])
}

private let jweCases: [JweCase] = [
    JweCase(
        id: "RSA-OAEP-256 with A256GCM",
        plaintext: "hello"),
    JweCase(
        id: "RSA-OAEP-256 with A128CBC-HS256",
        header: ["alg": "RSA-OAEP-256", "enc": "A128CBC-HS256"],
        ivSize: 16),
    JweCase(
        id: "changed",
        damage: { [$0[0], $0[1], $0[2], flipped($0[3]), $0[4]] }),
    JweCase(
        id: "RSA1_5",
        header: ["alg": "RSA1_5", "enc": "A256GCM"]),
    JweCase(
        id: "not encrypted",
        literal: "a.b.c"),
    JweCase(
        id: "ECDH-ES+A256KW with A256GCM",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        plaintext: "hello"),
    JweCase(
        id: "ECDH-ES without key wrap",
        header: ["alg": "ECDH-ES", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true),
    JweCase(
        id: "ECDH-ES+A256KW with A128GCM",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A128GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        size: 16),
    JweCase(
        id: "apu and apv",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null, "apu": "c2VuZGVy", "apv": "cmVjZWl2ZXI"],
        ec: true,
        sealedToEc: true,
        plaintext: "hello"),
    JweCase(
        id: "white space around the token",
        plaintext: "hello",
        damage: { ["\n " + $0[0], $0[1], $0[2], $0[3], $0[4] + " \r\n"] }),
    JweCase(
        id: "crit that is null",
        header: ["alg": "RSA-OAEP-256", "enc": "A256GCM", "crit": .null]),
    JweCase(
        id: "crit that names a header",
        header: ["alg": "RSA-OAEP-256", "enc": "A256GCM", "crit": ["x"], "x": 1]),
    JweCase(
        id: "zip",
        header: ["alg": "RSA-OAEP-256", "enc": "A256GCM", "zip": "DEF"]),
    JweCase(
        id: "zip that is null",
        header: ["alg": "RSA-OAEP-256", "enc": "A256GCM", "zip": .null]),
    JweCase(
        id: "tag of 12 bytes",
        damage: { [$0[0], $0[1], $0[2], $0[3], Base64URL.encode((Base64URL.decode($0[4]) ?? Data()).prefix(12))] }),
    JweCase(
        id: "initial value of 16 bytes",
        ivSize: 16),
    JweCase(
        id: "content key of 16 bytes",
        size: 16),
    JweCase(
        id: "alg in lower case",
        header: ["alg": "rsa-oaep-256", "enc": "A256GCM"]),
    JweCase(
        id: "enc in upper case",
        header: ["alg": "RSA-OAEP-256", "ENC": "A256GCM"]),
    JweCase(
        id: "four parts",
        damage: { Array($0.prefix(4)) }),
    JweCase(
        id: "six parts",
        damage: { $0 + ["AAAA"] }),
    JweCase(
        id: "header that is a list",
        header: []),
    JweCase(
        id: "padding",
        damage: { [$0[0], $0[1], $0[2], $0[3], $0[4] + "=="] }),
    JweCase(
        id: "line break in a part",
        damage: { [$0[0], $0[1], $0[2], $0[3].prefix(2) + "\n" + $0[3].dropFirst(2), $0[4]] }),
    JweCase(
        id: "unused bits set",
        damage: { [$0[0], $0[1], $0[2], $0[3], unusedBit($0[4])] }),
    JweCase(
        id: "RSA algorithm for an EC key",
        ec: true),
    JweCase(
        id: "EC algorithm for an RSA key",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        sealedToEc: true),
    JweCase(
        id: "epk that is missing",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM"],
        ec: true,
        sealedToEc: true),
    JweCase(
        id: "epk of another key type",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        epk: {
            var jwk = $0
            jwk["kty"] = "RSA"
            return jwk
        }),
    JweCase(
        id: "epk that names another curve",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        epk: {
            var jwk = $0
            jwk["crv"] = "P-384"
            return jwk
        }),
    JweCase(
        id: "epk on P-384",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        epk: {
            var jwk = $0
            jwk["crv"] = "P-384"
            for (name, value) in coordinates(sealingP384.publicKey.rawRepresentation) { jwk[name] = value }
            return jwk
        }),
    JweCase(
        id: "epk with a private member",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        epk: {
            var jwk = $0
            jwk["d"] = .string(Base64URL.encode(Data([UInt8.random(in: 0...255)])))
            return jwk
        }),
    JweCase(
        id: "epk with a coordinate that is a list",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        epk: {
            var jwk = $0
            jwk["x"] = .array([jwk["x"] ?? .null])
            return jwk
        }),
    JweCase(
        id: "epk that is not on the curve",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        epk: {
            var jwk = $0
            jwk["y"] = .string(Base64URL.encode(Data(repeating: 1, count: 32)))
            return jwk
        }),
    JweCase(
        id: "wrapped key changed",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null],
        ec: true,
        sealedToEc: true,
        damage: { [$0[0], flipped($0[1]), $0[2], $0[3], $0[4]] }),
    JweCase(
        id: "apu that is a number",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null, "apu": 1],
        ec: true,
        sealedToEc: true),
    JweCase(
        id: "apu that is not base64url",
        header: ["alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": .null, "apu": "!"],
        ec: true,
        sealedToEc: true),
]

@Test(arguments: jweCases)
private func JWEVectors(_ one: JweCase) async throws {
    let decrypter = try ZitadelPemDecrypter(
        pem: one.ec ? sealingEc.pemRepresentation : sealingRsa.pemRepresentation,
        algorithm: one.ec ? "ECDH-ES+A256KW" : "RSA-OAEP-256")
    let plain = try? await decrypter.decrypt(try seal(one))
    #expect(plain == one.plaintext)
}

@Suite private struct KeyFileSigner {
    @Test func readsAZitadelKeyFileWithAPkcs1Key() async throws {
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
        let decrypter = try ZitadelPemDecrypter(pem: sealingRsa.pemRepresentation)
        let token = try seal(jweCases[0])
        #expect(
            try await decrypter.decrypt(token) == "hello")
        #expect(await errorCode { _ = try await decrypter.decrypt("a.b.c.d.e") } == "token_invalid")
    }

    @Test func refusesAnRsaKeyOfFewerThan2048Bits() throws {
        #expect(field { _ = try ZitadelPemDecrypter(pem: jweWeakPrivateKeyPem) } == "config_invalid decrypter")
        #expect(field { _ = try ZitadelPemSigner(pem: jweWeakPrivateKeyPem) } == "config_invalid signer")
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

private let standardAlgorithms = ZitadelStandardAlgorithms.all.map(\.name)

@Suite private struct SignAndVerifyEveryAlgorithm {
    @Test func signsWithAPemKeyAndShowsOnlyThePublicKey() async throws {
        let signer = try ZitadelPemSigner(pem: try newPem("ES256"), algorithm: "ES256")
        #expect(signer.publicKey().jwk["d"] == nil)
        let token = try await jwt.sign(["exp": ZitadelJSON(now() + 10)], signer: signer)
        #expect(await code(token, [signer.publicKey()]) == nil)
    }

    @Test(arguments: standardAlgorithms)
    func signsAndVerifiesEveryAlgorithm(_ algorithm: String) async throws {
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

@Test private func MatchesTheExampleOfRFC7638() throws {
    let n =
        "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"
    let jwk = ZitadelJSONObject([("kty", "RSA"), ("n", .string(n)), ("e", "AQAB")])
    let key = ZitadelPublicKey(jwk: jwk, algorithm: "RS256")
    #expect(try ZitadelThumbprint.of(key) == "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs")
}

private let thumbprintCases: [Vector] = [
    Vector(
        id: "RSA key kid 2011-04-29",
        value: [
            "jwk": [
                "kty": "RSA",
                "n":
                    "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw",
                "e": "AQAB",
                "alg": "RS256",
                "kid": "2011-04-29",
            ],
            "thumbprint": "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
        ]
    )
]

@Test(arguments: thumbprintCases)
private func GivesTheThumbprint(_ one: Vector) throws {
    let jwk = try #require(one["jwk"]?.object)
    let key = ZitadelPublicKey(jwk: jwk, algorithm: jwk["alg"]?.string ?? "")
    #expect(try ZitadelThumbprint.of(key) == one["thumbprint"]?.string)
}

private let refusedKey = P256.Signing.PrivateKey()

private func refusedToken(_ content: String) -> String {
    let signature = try! refusedKey.signature(for: Data(content.utf8))
    return "\(content).\(Base64URL.encode(signature.rawRepresentation))"
}

private let refusedKeyCases: [Vector] = [
    Vector(
        id: "private member",
        value: [
            "jwk": .object(
                ZitadelJSONObject(
                    [("kty", "EC"), ("crv", "P-256")] + coordinates(refusedKey.publicKey.rawRepresentation)
                        + [("d", .string(Base64URL.encode(refusedKey.rawRepresentation)))])),
            "token":
                ZitadelJSON(
                    refusedToken(
                        "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0"
                    )),
        ]
    ),
    Vector(
        id: "coordinates of the wrong length",
        value: [
            "jwk": [
                "kty": "EC",
                "x": .string(Base64URL.encode(refusedKey.publicKey.rawRepresentation.prefix(31))),
                "y": .string(Base64URL.encode(refusedKey.publicKey.rawRepresentation.dropFirst(31))),
                "crv": "P-256",
            ],
            "token":
                ZitadelJSON(
                    refusedToken(
                        "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0"
                    )),
        ]
    ),
    Vector(
        id: "padded coordinate",
        value: [
            "jwk": [
                "kty": "EC",
                "x": .string(Base64URL.encode(refusedKey.publicKey.rawRepresentation.prefix(32)) + "="),
                "y": .string(Base64URL.encode(refusedKey.publicKey.rawRepresentation.suffix(32))),
                "crv": "P-256",
            ],
            "token":
                ZitadelJSON(
                    refusedToken(
                        "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0"
                    )),
        ]
    ),
    Vector(
        id: "RSA exponent of one",
        value: [
            "jwk": [
                "kty": "RSA",
                "n":
                    "prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw",
                "e": "AQ",
            ],
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg",
        ]
    ),
    Vector(
        id: "RSA exponent that is even",
        value: [
            "jwk": [
                "kty": "RSA",
                "n":
                    "prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw",
                "e": "BA",
            ],
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg",
        ]
    ),
]

@Test(arguments: refusedKeyCases)
private func RefusesAKeyWithName(_ one: Vector) async throws {
    let at = ZitadelJwt(clock: clockAt(ZitadelJSON(1800000000)))
    let jwk = try #require(one["jwk"]?.object)
    let key = ZitadelPublicKey(jwk: jwk, algorithm: jwk["kty"]?.string == "RSA" ? "RS256" : "ES256")
    let token = try #require(one["token"]?.string)
    #expect(await errorCode { _ = try await at.verify(token, keys: { _ in [key] }) } == "token_invalid")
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

private struct Anything: ZitadelAlgorithm {
    let name: String

    func verify(_ key: ZitadelPublicKey, _ data: Data, _ signature: Data) -> Bool { true }
}

@Suite private struct RefusesWhatTheOtherLibrariesRefuse {
    @Test(arguments: ["none", "None", "HS256", "hs512"])
    func refusesACustomAlgorithmNamed(_ name: String) async {
        let header = Base64URL.encode("{\"alg\":\"\(name)\"}")
        let claims = Base64URL.encode("{\"exp\":\(now() + 60)}")
        let other = ZitadelJwt(algorithms: [Anything(name: name)], clock: clock)
        let key = ZitadelPublicKey(jwk: ZitadelJSONObject(), algorithm: name)
        #expect(
            await errorCode { _ = try await other.verify("\(header).\(claims).c2ln", keys: { _ in [key] }) }
                == "token_invalid")
    }

    @Test(arguments: ["\\u-000", "\\u+000", "\\u00g0"])
    func refusesAnEscapeThatIsNotFourHexDigits(_ escape: String) {
        #expect(throws: (any Error).self) { _ = try ZitadelJSON.parse("\"\(escape)\"") }
    }

    @Test func refusesAnAudienceThatIsOnlyCanonicallyEquivalent() async throws {
        let made = try await signed([("exp", ZitadelJSON(now() + 10)), ("aud", "\u{212A}")])
        #expect(await code(made.token, made.keys, .init(audiences: ["K"])) == "token_invalid")
    }

    @Test func refusesASec1EcKeyForASignerAndADecrypter() {
        let der =
            Data([48, 49, 2, 1, 1, 4, 32]) + P256.Signing.PrivateKey().rawRepresentation
            + Data([160, 10, 6, 8, 42, 134, 72, 206, 61, 3, 1, 7])
        let pem = "-----BEGIN EC PRIVATE KEY-----\n\(der.base64EncodedString())\n-----END EC PRIVATE KEY-----"
        #expect(field { _ = try ZitadelPemSigner(pem: pem, algorithm: "ES256") } == "config_invalid signer")
        #expect(
            field { _ = try ZitadelPemDecrypter(pem: pem, algorithm: "ECDH-ES+A256KW") }
                == "config_invalid decrypter")
    }

    @Test func readsAnRsaExponentWithLeadingZeros() async throws {
        let signer = try ZitadelPemSigner(pem: try newPem("RS256"))
        let key = signer.publicKey()
        var jwk = key.jwk
        jwk["e"] = .string(Base64URL.encode(Data([0, 0, 1, 0, 1])))
        let token = try await jwt.sign(["exp": ZitadelJSON(now() + 10)], signer: signer)
        #expect(await code(token, [ZitadelPublicKey(jwk: jwk, algorithm: "RS256")]) == nil)
    }

    @Test func takesTheClientOfAKeyFileWhoseUserIsNull() throws {
        let file = ZitadelJSON.object(
            ZitadelJSONObject([
                ("key", .string(try newPem("RS256"))), ("keyId", "7"), ("userId", .null), ("clientId", "c"),
            ]))
        #expect(try ZitadelKeyFileSigner(file.text()).subject == "c")
    }
}
