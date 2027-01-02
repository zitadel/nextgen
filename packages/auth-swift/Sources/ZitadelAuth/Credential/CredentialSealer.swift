import Crypto
import Foundation

/// Encrypts the values that the browser keeps. The first secret seals, every secret opens.
public struct ZitadelSealer: Sendable {
    private let secrets: [ZitadelSecret]

    public init(_ secrets: [ZitadelSecret]) throws {
        guard !secrets.isEmpty, secrets.allSatisfy({ $0.reveal().utf8.count >= 32 }) else {
            throw ZitadelAuthError.config("secrets")
        }
        self.secrets = secrets
    }

    public func seal(_ purpose: String, _ plain: String) throws -> String {
        let box = try AES.GCM.seal(
            Data(plain.utf8), using: Self.derive(secrets[0], purpose), authenticating: Data(purpose.utf8))
        var out = Data([1])
        out.append(contentsOf: box.nonce)
        out.append(box.ciphertext)
        out.append(box.tag)
        return Base64URL.encode(out)
    }

    public func open(_ purpose: String, _ value: String) -> String? {
        guard let raw = Base64URL.decode(value), raw.count >= 29, raw.first == 1 else { return nil }
        let bytes = Data(raw)
        for secret in secrets {
            guard let nonce = try? AES.GCM.Nonce(data: bytes[1..<13]),
                let box = try? AES.GCM.SealedBox(
                    nonce: nonce, ciphertext: bytes[13..<(bytes.count - 16)], tag: bytes[(bytes.count - 16)...]),
                let plain = try? AES.GCM.open(
                    box, using: Self.derive(secret, purpose), authenticating: Data(purpose.utf8))
            else { continue }
            return String(decoding: plain, as: UTF8.self)
        }
        return nil
    }

    private static func derive(_ secret: ZitadelSecret, _ purpose: String) -> SymmetricKey {
        HKDF<SHA256>.deriveKey(
            inputKeyMaterial: SymmetricKey(data: Data(secret.reveal().utf8)), salt: Data(),
            info: Data("zitadel/v1/\(purpose)".utf8), outputByteCount: 32)
    }
}
