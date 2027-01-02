import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit
import _CryptoExtras

@testable import ZitadelAuth

/// One case of a table, for `@Test(arguments:)`. Its values are written in the test that uses it.
struct Vector: Sendable, CustomTestStringConvertible {
    let id: String
    let value: ZitadelJSON

    var testDescription: String { id }
    subscript(_ key: String) -> ZitadelJSON? { value[key] }
}

func canonical(_ value: ZitadelJSON?) -> String {
    switch value {
    case .object(let object):
        return "{"
            + object.keys.sorted().map { "\($0.debugDescription):\(canonical(object[$0]))" }.joined(separator: ",")
            + "}"
    case .array(let array): return "[" + array.map { canonical($0) }.joined(separator: ",") + "]"
    case .some(let other): return other.text()
    case .none: return "absent"
    }
}

func headers(_ value: ZitadelJSON?) -> ZitadelHeaders {
    var out = ZitadelHeaders()
    for (name, one) in value?.object ?? ZitadelJSONObject() { out.add(name, one.string ?? "") }
    return out
}

func errorCode(_ work: () async throws -> Void) async -> String? {
    do {
        try await work()
        return nil
    } catch let error as ZitadelAuthError {
        return error.code.rawValue
    } catch {
        return "other: \(error)"
    }
}

func clockAt(_ seconds: ZitadelJSON?) -> ZitadelFixedClock {
    ZitadelFixedClock(Date(timeIntervalSince1970: seconds?.number ?? 0))
}

func publicKeys(_ jwks: ZitadelJSON?) -> [ZitadelPublicKey] {
    ZitadelKeySet.publicKeys(jwks?.text() ?? "")
}

/// Answers every request with one JSON value.
func always(_ status: Int = 200, _ body: ZitadelJSON?) -> ZitadelClosureHttpClient {
    let text = body?.text() ?? ""
    return ZitadelClosureHttpClient { _ in
        var head = ZitadelHeaders()
        head.set("content-type", "application/json")
        return ZitadelHttpResponse(status: status, headers: head, body: Data(text.utf8))
    }
}

let sealingRsa = try! _RSA.Encryption.PrivateKey(keySize: .bits2048)
let sealingEc = P256.KeyAgreement.PrivateKey()
let sealingP384 = P384.KeyAgreement.PrivateKey()

/// The `x` and `y` members of an uncompressed point without its prefix.
func coordinates(_ raw: Data) -> [(String, ZitadelJSON)] {
    [
        ("x", .string(Base64URL.encode(raw.prefix(raw.count / 2)))),
        ("y", .string(Base64URL.encode(raw.suffix(raw.count / 2)))),
    ]
}

/// One compact JWE of `hello`, and what is wrong with it.
struct JweCase: Sendable, CustomTestStringConvertible {
    var id: String
    var header: ZitadelJSON = ["alg": "RSA-OAEP-256", "enc": "A256GCM"]
    var ec = false
    var sealedToEc = false
    var plaintext: String?
    var size = 32
    var ivSize = 12
    var literal: String?
    var epk: @Sendable (ZitadelJSONObject) -> ZitadelJSONObject = { $0 }
    var damage: @Sendable ([String]) -> [String] = { $0 }

    var testDescription: String { id }
}

private func number(_ value: Int) -> Data { Data([24, 16, 8, 0].map { UInt8((value >> $0) & 255) }) }

private func framed(_ value: Data) -> Data { number(value.count) + value }

private func derived(_ secret: SharedSecret, _ algorithm: String, _ header: ZitadelJSONObject, _ size: Int) -> Data {
    var input = number(1)
    secret.withUnsafeBytes { input.append(contentsOf: $0) }
    input += framed(Data(algorithm.utf8))
    for name in ["apu", "apv"] {
        input += framed(header[name]?.string.flatMap { Base64URL.decode($0) } ?? Data())
    }
    input += number(size * 8)
    return Data(SHA256.hash(data: input).prefix(size))
}

private func bytes(_ key: SymmetricKey) -> Data { key.withUnsafeBytes { Data($0) } }

func seal(_ one: JweCase) throws -> String {
    if let literal = one.literal { return literal }
    let header = one.header.object ?? ZitadelJSONObject()
    let algorithm = header["alg"]?.string ?? ""
    let encryption = header["enc"]?.string ?? ""
    var written = one.header
    var content = SymmetricKey(size: SymmetricKeySize(bitCount: one.size * 8))
    let wrapped: Data
    if one.sealedToEc {
        let ephemeral = P256.KeyAgreement.PrivateKey()
        let secret = try ephemeral.sharedSecretFromKeyAgreement(with: sealingEc.publicKey)
        if header["epk"] != nil {
            var changed = header
            let jwk = ZitadelJSONObject(
                [("kty", "EC"), ("crv", "P-256")] + coordinates(ephemeral.publicKey.rawRepresentation))
            changed["epk"] = .object(one.epk(jwk))
            written = .object(changed)
        }
        if algorithm == "ECDH-ES" {
            content = SymmetricKey(data: derived(secret, encryption, header, one.size))
            wrapped = Data()
        } else {
            let wrapping = SymmetricKey(data: derived(secret, algorithm, header, 32))
            wrapped = try AES.KeyWrap.wrap(content, using: wrapping)
        }
    } else {
        let padding: _RSA.Encryption.Padding =
            algorithm == "RSA1_5" ? ._WEAK_AND_INSECURE_PKCS_V1_5 : .PKCS1_OAEP_SHA256
        wrapped = try sealingRsa.publicKey.encrypt(bytes(content), padding: padding)
    }
    let first = Base64URL.encode(Data(written.text().utf8))
    let iv = Data((0..<one.ivSize).map { _ in UInt8.random(in: 0...255) })
    let plaintext = Data("hello".utf8)
    let extra = Data(first.utf8)
    let ciphertext: Data
    let tag: Data
    if encryption == "A128CBC-HS256" {
        let key = bytes(content)
        ciphertext = try AES._CBC.encrypt(
            plaintext, using: SymmetricKey(data: key.suffix(key.count / 2)), iv: AES._CBC.IV(ivBytes: iv))
        let covered = extra + iv + ciphertext + number(0) + number(extra.count * 8)
        let mac = HMAC<SHA256>.authenticationCode(
            for: covered, using: SymmetricKey(data: key.prefix(key.count / 2)))
        tag = Data(mac.prefix(key.count / 2))
    } else {
        let box = try AES.GCM.seal(
            plaintext, using: content, nonce: AES.GCM.Nonce(data: iv), authenticating: extra)
        ciphertext = box.ciphertext
        tag = box.tag
    }
    let parts = [first] + [wrapped, iv, ciphertext, tag].map { Base64URL.encode($0) }
    return one.damage(parts).joined(separator: ".")
}
