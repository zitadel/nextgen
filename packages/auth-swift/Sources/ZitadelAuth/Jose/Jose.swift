import Crypto
import Foundation
import _CryptoExtras

/// A public key as a JSON Web Key, with the algorithm it verifies.
public struct ZitadelPublicKey: Sendable {
    public let jwk: ZitadelJSONObject
    public let algorithm: String
    public let keyId: ZitadelKeyId?

    public init(jwk: ZitadelJSONObject, algorithm: String, keyId: ZitadelKeyId? = nil) {
        self.jwk = jwk
        self.algorithm = algorithm
        self.keyId = keyId
    }
}

/// Signs with a private key. An implementation can keep the key in a key service.
public protocol ZitadelSigner: Sendable {
    func sign(_ data: Data) async throws -> Data
    func publicKey() throws -> ZitadelPublicKey
}

/// Verifies the signatures of one JOSE algorithm.
public protocol ZitadelAlgorithm: Sendable {
    var name: String { get }
    func verify(_ key: ZitadelPublicKey, _ data: Data, _ signature: Data) -> Bool
}

public protocol ZitadelDecrypter: Sendable {
    func decrypt(_ token: String) async throws -> String
}

private let privateMembers = ["d", "p", "q", "dp", "dq", "qi", "oth", "k"]

private func bytes(_ jwk: ZitadelJSONObject, _ name: String) -> Data? { jwk[name]?.string.flatMap(Base64URL.decode) }

private func unsignedInteger(_ jwk: ZitadelJSONObject, _ name: String) -> Data? {
    bytes(jwk, name).map { Data($0.drop(while: { $0 == 0 })) }
}

private func isUnsigned(_ name: String) -> Bool {
    let lower = name.lowercased()
    return lower == "none" || lower.hasPrefix("hs")
}

private func mediaType(_ value: String) -> String {
    let lower = value.lowercased()
    return lower.hasPrefix("application/") ? String(lower.dropFirst(12)) : lower
}

private func isPrivateKeyPem(_ pem: String) -> Bool {
    let text = pem.trimmingCharacters(in: .whitespacesAndNewlines)
    return text.hasPrefix("-----BEGIN PRIVATE KEY-----") || text.hasPrefix("-----BEGIN RSA PRIVATE KEY-----")
}

/// Whether the header of a token names one of these types, in any case, or none.
/// Use it only after the token was verified.
func hasTypeOrNone(_ token: String, _ types: [String]) -> Bool {
    let head = token.split(separator: ".", omittingEmptySubsequences: false).first.map(String.init) ?? ""
    guard let header = try? jwtRecord(head) else { return false }
    guard let typ = header["typ"] else { return true }
    return typ.string.map { types.contains(mediaType($0)) } ?? false
}

/// Whether a key is a public key of a kind and size that can be trusted.
func usableJwk(_ jwk: ZitadelJSONObject) -> Bool {
    if privateMembers.contains(where: { jwk[$0] != nil }) { return false }
    switch jwk["kty"]?.string {
    case "RSA":
        guard let n = bytes(jwk, "n"), let e = unsignedInteger(jwk, "e"), !n.isEmpty, !e.isEmpty, e.count <= 4 else {
            return false
        }
        let exponent = e.reduce(0) { $0 * 256 + Int($1) }
        return exponent >= 3 && exponent <= 0x7fff_ffff && exponent % 2 == 1
    case "EC":
        let lengths = ["P-256": 32, "P-384": 48, "P-521": 66]
        guard let length = lengths[jwk["crv"]?.string ?? ""] else { return false }
        return bytes(jwk, "x")?.count == length && bytes(jwk, "y")?.count == length
    case "OKP": return bytes(jwk, "x")?.count == 32
    default: return false
    }
}

private struct StandardAlgorithm: ZitadelAlgorithm {
    let name: String

    func verify(_ key: ZitadelPublicKey, _ data: Data, _ signature: Data) -> Bool {
        guard key.algorithm == name else { return false }
        var jwk = key.jwk
        jwk["alg"] = nil
        jwk["use"] = nil
        jwk["key_ops"] = nil
        guard usableJwk(jwk) else { return false }
        let kty = jwk["kty"]?.string
        let crv = jwk["crv"]?.string
        do {
            switch name {
            case "RS256", "PS256":
                guard kty == "RSA", let n = unsignedInteger(jwk, "n"), let e = unsignedInteger(jwk, "e") else {
                    return false
                }
                let publicKey = try _RSA.Signing.PublicKey(n: n, e: e)
                // RFC 8725: at least 2048 bits.
                guard publicKey.keySizeInBits >= 2048 else { return false }
                return publicKey.isValidSignature(
                    _RSA.Signing.RSASignature(rawRepresentation: signature), for: SHA256.hash(data: data),
                    padding: name == "RS256" ? .insecurePKCS1v1_5 : .PSS)
            case "ES256":
                guard kty == "EC", crv == "P-256", let x = bytes(jwk, "x"), let y = bytes(jwk, "y") else {
                    return false
                }
                return try P256.Signing.PublicKey(rawRepresentation: x + y)
                    .isValidSignature(.init(rawRepresentation: signature), for: data)
            case "ES384":
                guard kty == "EC", crv == "P-384", let x = bytes(jwk, "x"), let y = bytes(jwk, "y") else {
                    return false
                }
                return try P384.Signing.PublicKey(rawRepresentation: x + y)
                    .isValidSignature(.init(rawRepresentation: signature), for: data)
            case "EdDSA":
                guard kty == "OKP", crv == "Ed25519", let x = bytes(jwk, "x") else { return false }
                return try Curve25519.Signing.PublicKey(rawRepresentation: x).isValidSignature(signature, for: data)
            default: return false
            }
        } catch {
            return false
        }
    }
}

/// RS256, PS256, ES256, ES384 and EdDSA.
public struct ZitadelStandardAlgorithms {
    public static let all: [any ZitadelAlgorithm] = ["RS256", "PS256", "ES256", "ES384", "EdDSA"].map {
        StandardAlgorithm(name: $0)
    }
}

/// A signer with a private key in PEM form.
public struct ZitadelPemSigner: ZitadelSigner {
    private enum Key {
        case rsa(_RSA.Signing.PrivateKey)
        case p256(P256.Signing.PrivateKey)
        case p384(P384.Signing.PrivateKey)
        case ed(Curve25519.Signing.PrivateKey)
    }

    private let key: Key
    private let published: ZitadelPublicKey

    public init(pem: String, algorithm: String = "RS256", keyId: ZitadelKeyId? = nil) throws {
        do {
            guard isPrivateKeyPem(pem) else { throw ZitadelAuthError.config("signer") }
            var jwk = ZitadelJSONObject()
            func point(_ crv: String, _ raw: Data) {
                jwk["kty"] = "EC"
                jwk["crv"] = .string(crv)
                jwk["x"] = .string(Base64URL.encode(raw.prefix(raw.count / 2)))
                jwk["y"] = .string(Base64URL.encode(raw.suffix(raw.count / 2)))
            }
            switch algorithm {
            case "RS256", "PS256":
                let found = try _RSA.Signing.PrivateKey(pemRepresentation: pem)
                guard found.keySizeInBits >= 2048 else { throw ZitadelAuthError.config("signer") }
                let parts = try found.publicKey.getKeyPrimitives()
                jwk["kty"] = "RSA"
                jwk["n"] = .string(Base64URL.encode(Self.minimal(parts.modulus)))
                jwk["e"] = .string(Base64URL.encode(Self.minimal(parts.publicExponent)))
                key = .rsa(found)
            case "ES256":
                let found = try P256.Signing.PrivateKey(pemRepresentation: pem)
                point("P-256", found.publicKey.rawRepresentation)
                key = .p256(found)
            case "ES384":
                let found = try P384.Signing.PrivateKey(pemRepresentation: pem)
                point("P-384", found.publicKey.rawRepresentation)
                key = .p384(found)
            case "EdDSA":
                // PKCS #8 of an Ed25519 key ends with the 32 bytes of the key (RFC 8410).
                let body = pem.split(whereSeparator: \.isNewline).filter { !$0.hasPrefix("-----") }.joined()
                guard pem.contains("-----BEGIN PRIVATE KEY-----"), let der = Data(base64Encoded: body), der.count == 48,
                    der.prefix(16).elementsEqual([48, 46, 2, 1, 0, 48, 5, 6, 3, 43, 101, 112, 4, 34, 4, 32])
                else { throw ZitadelAuthError.config("signer") }
                let found = try Curve25519.Signing.PrivateKey(rawRepresentation: Data(der.suffix(32)))
                jwk["kty"] = "OKP"
                jwk["crv"] = "Ed25519"
                jwk["x"] = .string(Base64URL.encode(found.publicKey.rawRepresentation))
                key = .ed(found)
            default: throw ZitadelAuthError.config("signer")
            }
            jwk["alg"] = .string(algorithm)
            published = ZitadelPublicKey(jwk: jwk, algorithm: algorithm, keyId: keyId)
        } catch {
            throw ZitadelAuthError.config("signer", cause: error)
        }
    }

    private static func minimal(_ data: Data) -> Data { Data(data.drop(while: { $0 == 0 })) }

    public func publicKey() -> ZitadelPublicKey { published }

    public func sign(_ data: Data) async throws -> Data {
        switch key {
        case .rsa(let key):
            try key.signature(
                for: SHA256.hash(data: data), padding: published.algorithm == "PS256" ? .PSS : .insecurePKCS1v1_5
            ).rawRepresentation
        case .p256(let key): try key.signature(for: data).rawRepresentation
        case .p384(let key): try key.signature(for: data).rawRepresentation
        case .ed(let key): try key.signature(for: data)
        }
    }
}

/// The signer of a ZITADEL key file of a service account or an application.
public struct ZitadelKeyFileSigner: ZitadelSigner {
    /// The user ID or client ID that the file names.
    public let subject: String
    private let signer: ZitadelPemSigner

    public init(_ content: String) throws {
        let file = (try? ZitadelJSON.parse(content))?.object
        guard let key = file?["key"]?.string, let keyId = file?["keyId"]?.string,
            let subject = ((file?["userId"]).flatMap { $0 == .null ? nil : $0 } ?? file?["clientId"])?.string
        else { throw ZitadelAuthError.config("keyFile") }
        self.subject = subject
        signer = try ZitadelPemSigner(pem: key, algorithm: "RS256", keyId: ZitadelKeyId(keyId))
    }

    public func sign(_ data: Data) async throws -> Data { try await signer.sign(data) }
    public func publicKey() -> ZitadelPublicKey { signer.publicKey() }
}

/// Decrypts compact JWE with `RSA-OAEP-256` or `ECDH-ES+A256KW` and `A256GCM`.
public struct ZitadelPemDecrypter: ZitadelDecrypter {
    private enum Key: @unchecked Sendable {
        case rsa(_RSA.Encryption.PrivateKey)
        case ec(P256.KeyAgreement.PrivateKey)
    }

    private let key: Key

    public init(pem: String, algorithm: String = "RSA-OAEP-256") throws {
        do {
            guard isPrivateKeyPem(pem) else { throw ZitadelAuthError.config("decrypter") }
            switch algorithm {
            case "RSA-OAEP-256":
                let found = try _RSA.Encryption.PrivateKey(pemRepresentation: pem)
                guard found.keySizeInBits >= 2048 else { throw ZitadelAuthError.config("decrypter") }
                key = .rsa(found)
            case "ECDH-ES+A256KW": key = .ec(try P256.KeyAgreement.PrivateKey(pemRepresentation: pem))
            default: throw ZitadelAuthError.config("decrypter")
            }
        } catch {
            throw ZitadelAuthError.config("decrypter", cause: error)
        }
    }

    public func decrypt(_ token: String) async throws -> String {
        do {
            // Only these four characters are removed, as in each Zitadel library.
            let space: Set<Unicode.Scalar> = [" ", "\t", "\r", "\n"]
            var scalars = Substring(token).unicodeScalars
            while let first = scalars.first, space.contains(first) { scalars.removeFirst() }
            while let last = scalars.last, space.contains(last) { scalars.removeLast() }
            let parts = String(Substring(scalars)).split(separator: ".", omittingEmptySubsequences: false)
                .map(String.init)
            guard parts.count == 5 else { throw JSONError.invalid }
            let decoded = try parts.map { part -> Data in
                guard let data = Base64URL.decode(part) else { throw JSONError.invalid }
                return data
            }
            let header = try jwtRecord(parts[0])
            guard header["crit"] == nil, header["zip"] == nil, header["enc"]?.string == "A256GCM",
                decoded[2].count == 12, decoded[4].count == 16
            else { throw JSONError.invalid }
            let content = try contentKey(header, Data(decoded[1]))
            let box = try AES.GCM.SealedBox(
                nonce: AES.GCM.Nonce(data: decoded[2]), ciphertext: decoded[3], tag: decoded[4])
            let plain = try AES.GCM.open(box, using: content, authenticating: Data(parts[0].utf8))
            let text = String(decoding: plain, as: UTF8.self)
            guard text.utf8.elementsEqual(plain) else { throw JSONError.invalid }
            return text
        } catch {
            throw ZitadelAuthError(.tokenInvalid, cause: error)
        }
    }

    private func contentKey(_ header: ZitadelJSONObject, _ wrapped: Data) throws -> SymmetricKey {
        if header["alg"]?.string == "RSA-OAEP-256", case .rsa(let rsa) = key {
            let raw = try rsa.decrypt(wrapped, padding: .PKCS1_OAEP_SHA256)
            guard raw.count == 32 else { throw JSONError.invalid }
            return SymmetricKey(data: raw)
        }
        guard header["alg"]?.string == "ECDH-ES+A256KW", case .ec(let own) = key, let epk = header["epk"]?.object,
            epk["kty"]?.string == "EC", epk["crv"]?.string == "P-256", epk["d"] == nil, let x = bytes(epk, "x"),
            let y = bytes(epk, "y"), x.count == 32, y.count == 32, wrapped.count == 40
        else { throw JSONError.invalid }
        // The import refuses a point that is not on the curve.
        let peer = try P256.KeyAgreement.PublicKey(x963Representation: Data([4]) + x + y)
        let secret = try own.sharedSecretFromKeyAgreement(with: peer)
        func number(_ value: Int) -> Data { Data([24, 16, 8, 0].map { UInt8((value >> $0) & 255) }) }
        func sized(_ value: Data) -> Data { number(value.count) + value }
        func party(_ name: String) throws -> Data {
            guard let value = header[name] else { return Data() }
            guard let text = value.string, let data = Base64URL.decode(text) else { throw JSONError.invalid }
            return data
        }
        // The Concat KDF of RFC 7518 section 4.6, one round for a key of 256 bits.
        var input = number(1)
        secret.withUnsafeBytes { input.append(contentsOf: $0) }
        input += sized(Data("ECDH-ES+A256KW".utf8))
        input += sized(try party("apu"))
        input += sized(try party("apv"))
        input += number(256)
        return try AES.KeyWrap.unwrap(wrapped, using: SymmetricKey(data: sha256(input)))
    }
}

public typealias ZitadelClaims = ZitadelJSONObject

private func jwtRecord(_ part: String) throws -> ZitadelJSONObject {
    guard let data = Base64URL.decode(part), let object = try ZitadelJSON.parse(data).object else {
        throw JSONError.invalid
    }
    return object
}

private func jwtInvalid(_ reason: String) -> ZitadelAuthError {
    ZitadelAuthError(.tokenInvalid, cause: ZitadelReason(reason))
}

/// Why a token was refused. It never holds the token.
struct ZitadelReason: Error, CustomStringConvertible {
    let description: String
    init(_ description: String) { self.description = description }
}

/// Signs and verifies compact JWS.
public struct ZitadelJwt: Sendable {
    /// What a token must say.
    public struct Expectation: Sendable {
        public var issuer: String?
        public var audiences: [String]?
        public var types: [String]?
        public var requireExpiry: Bool

        public init(
            issuer: String? = nil, audiences: [String]? = nil, types: [String]? = nil, requireExpiry: Bool = true
        ) {
            self.issuer = issuer
            self.audiences = audiences
            self.types = types
            self.requireExpiry = requireExpiry
        }
    }

    private let algorithms: [any ZitadelAlgorithm]
    private let clock: any ZitadelClock
    private let leeway: Double

    public init(
        algorithms: [any ZitadelAlgorithm] = ZitadelStandardAlgorithms.all,
        clock: any ZitadelClock = ZitadelSystemClock(), leewaySeconds: Int = 60
    ) {
        self.algorithms = algorithms
        self.clock = clock
        leeway = Double(leewaySeconds)
    }

    public static func looksLike(_ token: String) -> Bool {
        let parts = token.utf8.split(separator: UInt8(ascii: "."), omittingEmptySubsequences: false)
        return parts.count == 3 && parts.allSatisfy { !$0.isEmpty && $0.allSatisfy(Base64URL.isAlphabet) }
    }

    /// Reads the claims without a check. Never trust them.
    public static func peek(_ token: String) throws -> ZitadelClaims {
        let parts = token.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count > 1, let claims = try? jwtRecord(String(parts[1])) else { throw jwtInvalid("malformed") }
        return claims
    }

    public func sign(
        _ claims: ZitadelJSON, signer: any ZitadelSigner, header: ZitadelJSONObject = ZitadelJSONObject()
    ) async throws -> String {
        let key = try signer.publicKey()
        var head = ZitadelJSONObject([("typ", "JWT")])
        for (name, value) in header { head[name] = value }
        head["alg"] = .string(key.algorithm)
        if let id = key.keyId { head["kid"] = .string(id.value) }
        let input = "\(Base64URL.encode(ZitadelJSON.object(head).data())).\(Base64URL.encode(claims.data()))"
        return "\(input).\(Base64URL.encode(try await signer.sign(Data(input.utf8))))"
    }

    public func verify(
        _ token: String, keys: @Sendable (String?) async throws -> [ZitadelPublicKey],
        expecting want: Expectation = Expectation()
    ) async throws -> ZitadelClaims {
        let parts = token.split(separator: ".", omittingEmptySubsequences: false).map(String.init)
        guard parts.count == 3, let header = try? jwtRecord(parts[0]), let claims = try? jwtRecord(parts[1]),
            let signature = Base64URL.decode(parts[2])
        else { throw jwtInvalid("malformed") }
        guard let found = algorithms.first(where: { $0.name == header["alg"]?.string }), header["crit"] == nil,
            !isUnsigned(found.name)
        else {
            throw jwtInvalid("algorithm")
        }
        let kid = header["kid"]?.string
        let input = Data("\(parts[0]).\(parts[1])".utf8)
        var verified = false
        for key in try await keys(kid) {
            if kid == nil || key.keyId == nil || sameText(key.keyId?.value, kid), found.verify(key, input, signature) {
                verified = true
                break
            }
        }
        guard verified else { throw jwtInvalid("signature") }
        try check(header, claims, want)
        return claims
    }

    private func check(_ header: ZitadelJSONObject, _ claims: ZitadelJSONObject, _ want: Expectation) throws {
        let now = clock.now().timeIntervalSince1970
        // The largest time in seconds that is read, as in each Zitadel library.
        func time(_ value: ZitadelJSON) -> Double? { value.number.flatMap { abs($0) < 1e15 ? $0 : nil } }
        if let exp = claims["exp"] {
            guard let value = time(exp) else { throw jwtInvalid("exp") }
            if now >= value + leeway { throw ZitadelAuthError(.tokenExpired) }
        } else if want.requireExpiry {
            throw jwtInvalid("exp")
        }
        for name in ["nbf", "iat"] {
            guard let claim = claims[name] else { continue }
            guard let value = time(claim), now >= value - leeway else { throw jwtInvalid(name) }
        }
        if let types = want.types {
            let type = header["typ"]?.string.map(mediaType) ?? ""
            guard types.map(mediaType).contains(where: { sameText($0, type) }) else { throw jwtInvalid("typ") }
        }
        if let issuer = want.issuer, !sameText(claims["iss"]?.string, issuer) { throw jwtInvalid("iss") }
        if let audiences = want.audiences {
            let aud = claims["aud"]
            let list = aud?.array ?? (aud.map { [$0] } ?? [])
            guard audiences.contains(where: { wanted in list.contains { sameText($0.string, wanted) } }) else {
                throw jwtInvalid("aud")
            }
        }
    }
}

/// The RFC 7638 thumbprint of a key.
public enum ZitadelThumbprint {
    public static func of(_ key: ZitadelPublicKey) throws -> String {
        let members = ["RSA": ["e", "kty", "n"], "EC": ["crv", "kty", "x", "y"], "OKP": ["crv", "kty", "x"]]
        guard let names = members[key.jwk["kty"]?.string ?? ""] else { throw ZitadelAuthError.config("key") }
        var canonical = ZitadelJSONObject()
        for name in names { canonical[name] = key.jwk[name] }
        return Base64URL.encode(sha256(ZitadelJSON.object(canonical).data()))
    }
}
