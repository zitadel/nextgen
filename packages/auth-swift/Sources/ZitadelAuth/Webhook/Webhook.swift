import Crypto
import Foundation

/// Checks the calls that ZITADEL makes to the application.
public struct ZitadelWebhookVerifier: Sendable {
    public typealias Keys = @Sendable (String?) async throws -> [ZitadelPublicKey]

    private let key: ZitadelSecret
    private let clock: any ZitadelClock
    private let tolerance: Int
    private let bodyLimit: Int
    private let decrypter: (any ZitadelDecrypter)?
    private let keys: Keys?
    private let replay: ZitadelReplayGuard?

    /// The replay guard is on by default, with a memory cache of its own.
    public init(
        _ signingKey: ZitadelSecret, clock: any ZitadelClock = ZitadelSystemClock(), toleranceSeconds: Int = 300,
        bodyLimit: Int = 1024 * 1024, decrypter: (any ZitadelDecrypter)? = nil, keys: Keys? = nil,
        replay: ZitadelReplayGuard? = nil, replayProtection: Bool = true
    ) throws {
        guard !signingKey.reveal().isEmpty else { throw ZitadelAuthError.config("signingKey") }
        guard toleranceSeconds > 0 else { throw ZitadelAuthError.config("tolerance") }
        guard bodyLimit > 0 else { throw ZitadelAuthError.config("bodyLimit") }
        guard (decrypter == nil) == (keys == nil) else { throw ZitadelAuthError.config("decrypter") }
        key = signingKey
        self.clock = clock
        tolerance = toleranceSeconds
        self.bodyLimit = bodyLimit
        self.decrypter = decrypter
        self.keys = keys
        self.replay = replayProtection ? replay ?? ZitadelReplayGuard(ZitadelMemoryCache(clock: clock)) : nil
    }

    private static func hex(_ text: Substring) -> Data? {
        let bytes = Array(text.utf8)
        guard bytes.count == 64 else { return nil }
        var out = Data(capacity: 32)
        for index in stride(from: 0, to: 64, by: 2) {
            guard bytes[index] != 43, bytes[index + 1] != 43,
                let byte = UInt8(String(decoding: bytes[index...index + 1], as: UTF8.self), radix: 16)
            else { return nil }
            out.append(byte)
        }
        return out
    }

    public func verify(_ request: ZitadelHttpRequest) async throws -> Data {
        let invalid = ZitadelAuthError(.webhookInvalid)
        try Task.checkCancellation()
        let header = request.headers["zitadel-signature"] ?? ""
        let fields = header.split(separator: ",", omittingEmptySubsequences: false).map {
            $0.trimmingCharacters(in: .whitespaces).split(separator: "=", omittingEmptySubsequences: false)
        }
        let time = fields.first { $0.first == "t" && $0.count > 1 }.map { String($0[1]) } ?? ""
        guard !time.isEmpty, time.utf8.allSatisfy({ $0 >= 48 && $0 <= 57 }), let sent = Double(time),
            abs(clock.now().timeIntervalSince1970 - sent) <= Double(tolerance)
        else { throw invalid }
        let body = request.body
        guard body.count <= bodyLimit else { throw invalid }
        let signed = Data("\(time).".utf8) + body
        let secret = SymmetricKey(data: Data(key.reveal().utf8))
        var match = false
        for field in fields where field.first == "v1" && field.count > 1 {
            // `isValidAuthenticationCode` compares in constant time.
            if let signature = Self.hex(field[1]),
                HMAC<SHA256>.isValidAuthenticationCode(signature, authenticating: signed, using: secret)
            {
                match = true
            }
        }
        guard match else { throw invalid }
        // The signed data, not the header: a caller can add text to the header.
        if let replay,
            !(try await replay.first(
                "webhook", Base64URL.encode(sha256(signed)), lifeSeconds: tolerance * 2 + 1))
        {
            throw invalid
        }
        return try await decrypt(body)
    }

    private func decrypt(_ body: Data) async throws -> Data {
        let invalid = ZitadelAuthError(.webhookInvalid)
        let text = String(decoding: body, as: UTF8.self)
        let parts = text.split(separator: ".", omittingEmptySubsequences: false)
        let encrypted =
            parts.count == 5 && !parts[0].isEmpty
            && parts.allSatisfy { $0.utf8.allSatisfy(Base64URL.isAlphabet) }
        if !encrypted {
            // Whoever sends to an encrypted target encrypts.
            guard decrypter == nil, (try? ZitadelJSON.parse(body)) != nil else { throw invalid }
            return body
        }
        guard let decrypter, let keys else { throw invalid }
        do {
            let inner = try await decrypter.decrypt(text)
            let claims = try await ZitadelJwt(clock: clock).verify(
                inner, keys: keys, expecting: ZitadelJwt.Expectation(requireExpiry: false))
            return Data(ZitadelJSON.object(claims).text().utf8)
        } catch let error as ZitadelAuthError where error.code.isTemporary {
            // Keys that cannot be read now are not the fault of the caller.
            throw error
        } catch {
            throw ZitadelAuthError(.webhookInvalid, cause: error)
        }
    }
}
