import Foundation

private let maxBody = 1 << 20
// The most parts that one signature covers, and the most bytes that are signed.
private let maxComponents = 32
private let maxBase = 64 << 10
private let label = "sig1"
private let standard = "RFC 9421"
private let httpAlgorithms = [
    "RS256": "rsa-v1_5-sha256", "ES256": "ecdsa-p256-sha256", "ES384": "ecdsa-p384-sha384", "EdDSA": "ed25519",
]
// The methods whose body is signed also when it is empty.
private let methodsWithBody: Set<String> = ["POST", "PUT", "PATCH"]

private func invalid() -> ZitadelAuthError { ZitadelAuthError(.proofInvalid, standard: standard) }

private func contentDigest(_ data: Data) -> String { "sha-256=:\(sha256(data).base64EncodedString()):" }

private func component(_ request: ZitadelHttpRequest, _ url: ZitadelURL, _ name: String) -> String? {
    switch name {
    case "@method": request.method
    case "@authority": url.hostWithPort.lowercased()
    case "@path": url.path
    case "@query": "?\(url.query ?? "")"
    default: name.hasPrefix("@") ? nil : request.headers[name]?.trimmingCharacters(in: .whitespaces)
    }
}

private func quoted(_ value: String) -> String { ZitadelJSON.string(value).text() }

private func signatureBase(_ request: ZitadelHttpRequest, _ names: [String], _ params: String) -> Data? {
    guard let url = request.address else { return nil }
    var text = ""
    for name in names {
        guard let value = component(request, url, name) else { return nil }
        text += "\(quoted(name)): \(value)\n"
        if text.utf8.count > maxBase { return nil }
    }
    let base = Data("\(text)\"@signature-params\": \(params)".utf8)
    return base.count > maxBase ? nil : base
}

/// Signs requests with HTTP message signatures (RFC 9421).
public struct ZitadelHttpSignatureSender: ZitadelProofSender {
    private let signer: any ZitadelSigner
    private let tag: String?
    private let clock: any ZitadelClock

    public init(_ signer: any ZitadelSigner, tag: String? = nil, clock: any ZitadelClock = ZitadelSystemClock()) {
        self.signer = signer
        self.tag = tag
        self.clock = clock
    }

    public func prove(_ request: ZitadelHttpRequest, token: ZitadelAccessToken?, nonce: String?) async throws
        -> ZitadelHttpRequest
    {
        guard request.body.count <= maxBody else { throw invalid() }
        var out = request
        var names = ["@method", "@authority", "@path", "@query"]
        if let token {
            out.headers.set("authorization", "Bearer \(token.reveal())")
            names.append("authorization")
        }
        if !request.body.isEmpty || methodsWithBody.contains(request.method) {
            out.headers.set("content-digest", contentDigest(request.body))
            names.append("content-digest")
        }
        let key = try signer.publicKey()
        guard let algorithm = httpAlgorithms[key.algorithm] else { throw ZitadelAuthError.config("signer") }
        let created = Int(clock.now().timeIntervalSince1970.rounded(.down))
        // Without it, two equal requests of one second look like a replay.
        let once = nonce.flatMap { $0.isEmpty ? nil : $0 } ?? Base64URL.encode(ZitadelSystemRandom().bytes(16))
        var params =
            "(\(names.map(quoted).joined(separator: " ")));created=\(created)"
            + ";keyid=\(quoted(key.keyId?.value ?? ""));alg=\(quoted(algorithm));nonce=\(quoted(once))"
        if let tag { params += ";tag=\(quoted(tag))" }
        guard let signed = signatureBase(out, names, params) else { throw ZitadelAuthError(.credentialFailed) }
        let signature: Data
        do {
            signature = try await signer.sign(signed)
        } catch {
            throw ZitadelAuthError(.credentialFailed, cause: error)
        }
        out.headers.set("signature-input", "\(label)=\(params)")
        out.headers.set("signature", "\(label)=:\(signature.base64EncodedString()):")
        return out
    }
}

// A time of a signature is written with digits only.
private func seconds(_ text: String) -> Double? {
    guard !text.isEmpty, text.utf8.count <= 15, text.utf8.allSatisfy({ $0 >= 48 && $0 <= 57 }) else { return nil }
    return Double(text)
}

// Standard base64, with or without its padding.
private func base64(_ text: String) -> Data? {
    let missing = text.contains("=") ? 0 : (4 - text.utf8.count % 4) % 4
    return Data(base64Encoded: text + String(repeating: "=", count: missing))
}

private func unquote(_ value: String) -> String? {
    guard value.hasPrefix("\"") else { return value }
    return (try? ZitadelJSON.parse(value))?.string
}

private func parseInput(_ header: String?) -> (raw: String, names: [String], params: [String: String])? {
    guard let header, header.hasPrefix("\(label)=(") else { return nil }
    let raw = String(header.dropFirst(label.count + 1))
    guard let end = raw.firstIndex(of: ")") else { return nil }
    var names: [String] = []
    for item in raw[raw.index(after: raw.startIndex)..<end].split(separator: " ") {
        guard item.hasPrefix("\""), let name = unquote(String(item)) else { return nil }
        names.append(name)
    }
    // A name that is covered twice makes a large text from a small request.
    guard names.count <= maxComponents, Set(names.map { $0.lowercased() }).count == names.count else { return nil }
    var rest = raw[raw.index(after: end)...]
    if rest.hasPrefix(";") { rest = rest.dropFirst() }
    var params: [String: String] = [:]
    for item in rest.split(separator: ";", omittingEmptySubsequences: false) {
        guard let at = item.firstIndex(of: "=") else { return nil }
        let value = String(item[item.index(after: at)...])
        params[String(item[..<at])] = unquote(value) ?? value
    }
    return (raw, names, params)
}

/// Checks HTTP message signatures of callers whose public keys are known.
public struct ZitadelHttpSignatureChecker: ZitadelProofChecker {
    public let bindsKey = true
    private let keys: [ZitadelPublicKey]
    private let clock: any ZitadelClock
    private let maxAge: Int
    private let replay: ZitadelReplayGuard?

    /// The replay guard is on by default, with a memory cache of its own.
    public init(
        keys: [ZitadelPublicKey], clock: any ZitadelClock = ZitadelSystemClock(), maxAgeSeconds: Int = 60,
        replay: ZitadelReplayGuard? = nil, replayProtection: Bool = true
    ) throws {
        guard !keys.isEmpty else { throw ZitadelAuthError.config("keys") }
        self.keys = keys
        self.clock = clock
        maxAge = maxAgeSeconds
        self.replay = replayProtection ? replay ?? ZitadelReplayGuard(ZitadelMemoryCache(clock: clock)) : nil
    }

    public func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders {
        guard let input = parseInput(request.headers["signature-input"]) else { throw invalid() }
        // The parts of a form are read by others than this check.
        let media = request.headers["content-type"]?.trimmingCharacters(in: .whitespaces).lowercased() ?? ""
        guard !media.hasPrefix("multipart/"), request.body.count <= maxBody else { throw invalid() }
        var required = ["@method", "@authority", "@path", "@query"]
        if request.headers.contains("authorization") { required.append("authorization") }
        // An empty body counts too, so that nobody can take a signed body away.
        if !request.body.isEmpty || methodsWithBody.contains(request.method) || input.names.contains("content-digest")
            || request.headers.contains("content-digest")
        {
            required.append("content-digest")
            guard request.headers["content-digest"] == contentDigest(request.body) else { throw invalid() }
        }
        guard required.allSatisfy(input.names.contains) else { throw invalid() }
        let now = clock.now().timeIntervalSince1970
        guard let created = seconds(input.params["created"] ?? ""), abs(now - created) <= Double(maxAge) else {
            throw invalid()
        }
        // The signer can end its signature earlier (RFC 9421 section 2.3).
        if let expires = input.params["expires"] {
            guard let end = seconds(expires), now <= end else { throw invalid() }
        }
        var header = Substring(request.headers["signature"] ?? "")
        guard header.hasPrefix("\(label)=:") else { throw invalid() }
        header = header.dropFirst(label.count + 2)
        if header.hasSuffix(":") { header = header.dropLast() }
        guard !header.isEmpty, let signature = base64(String(header)),
            let signed = signatureBase(request, input.names, input.raw)
        else { throw invalid() }
        let keyId = input.params["keyid"]
        for key in keys {
            if let keyId, !keyId.isEmpty, key.keyId?.value != keyId { continue }
            guard let algorithm = ZitadelStandardAlgorithms.all.first(where: { $0.name == key.algorithm }),
                algorithm.verify(key, signed, signature)
            else { continue }
            // A bound token counts only with the key that it names.
            if let bound = claims["cnf"], bound["jkt"]?.string != (try ZitadelThumbprint.of(key)) { continue }
            // The signed data, not the signature: an ECDSA signature has a second valid form.
            // One second more than the window, so that its last moment counts too.
            if let replay,
                try await !replay.first(
                    "signature", String(decoding: signed, as: UTF8.self), lifeSeconds: 2 * maxAge + 1)
            {
                throw ZitadelAuthError(.proofRepeated, standard: standard)
            }
            return ZitadelHeaders()
        }
        throw invalid()
    }
}
