import Foundation

/// Adds the proof that the caller holds a key.
public protocol ZitadelProofSender: Sendable {
    func prove(_ request: ZitadelHttpRequest, token: ZitadelAccessToken?, nonce: String?) async throws
        -> ZitadelHttpRequest
}

/// Checks that the caller of a request holds the key of its token.
public protocol ZitadelProofChecker: Sendable {
    /// Whether the check binds a token to a key.
    var bindsKey: Bool { get }
    /// Returns headers for the answer.
    func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders
}

/// A checker of the `DPoP` scheme.
public protocol ZitadelSchemeChecker: ZitadelProofChecker {
    /// The accepted algorithms of proofs.
    var algorithms: [String] { get }
    /// Whether tokens that are bound to no key pass with `Bearer`.
    var allowBearer: Bool { get }
}

private let proofType = "dpop+jwt"
private let noncePurpose = "dpop-nonce"
/// The most that the MCP DPoP profile allows.
private let maxWindow = 300.0
/// A proof with an RSA key of 4096 bits fits.
private let maxProof = 4096
private let defaultProofsPerUser = 5000
private let publicMembers = ["RSA": ["kty", "n", "e"], "EC": ["kty", "crv", "x", "y"], "OKP": ["kty", "crv", "x"]]
private let privateJwkMembers = ["d", "p", "q", "dp", "dq", "qi", "oth", "k"]

private func refused(
    _ name: String, _ code: ZitadelErrorCode = .proofInvalid, headers: ZitadelHeaders = ZitadelHeaders()
) -> ZitadelAuthError {
    var error = ZitadelAuthError(code, standard: "RFC 9449", serverError: name)
    error.responseHeaders = headers
    return error
}

private func unreserved(_ c: UInt8) -> Bool {
    (c >= 48 && c <= 57) || (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || "-_.~$&+=:@".utf8.contains(c)
}

private func canonicalSegment(_ value: Substring) -> String {
    let bytes = Array(value.utf8)
    var out = ""
    var at = 0
    while at < bytes.count {
        var byte = bytes[at]
        if byte == UInt8(ascii: "%") {
            guard at + 2 < bytes.count,
                let decoded = UInt8(String(decoding: bytes[(at + 1)...(at + 2)], as: UTF8.self), radix: 16),
                bytes[at + 1] != UInt8(ascii: "+"), bytes[at + 1] != UInt8(ascii: "-")
            else { return String(value) }
            byte = decoded
            at += 2
        }
        if unreserved(byte) {
            out.unicodeScalars.append(Unicode.Scalar(byte))
        } else {
            out += ZitadelForm.percent(byte)
        }
        at += 1
    }
    return out
}

func canonicalTarget(_ url: ZitadelURL) -> String {
    url.origin + "/" + resolvedSegments(url.path).map(canonicalSegment).joined(separator: "/")
}

/// The segments of a path without its dot segments, as a browser resolves them.
private func resolvedSegments(_ path: String) -> [Substring] {
    let segments = Array(path.split(separator: "/", omittingEmptySubsequences: false).dropFirst())
    var out: [Substring] = []
    for (index, segment) in segments.enumerated() {
        let read = segment.lowercased()
        let parent = ["..", ".%2e", "%2e.", "%2e%2e"].contains(read)
        if parent || read == "." || read == "%2e" {
            if parent { _ = out.popLast() }
            if index == segments.count - 1 { out.append("") }
        } else {
            out.append(segment)
        }
    }
    return out
}

private func publicJwk(_ value: ZitadelJSON?) -> ZitadelJSONObject? {
    guard let members = value?.object, let names = publicMembers[members["kty"]?.string ?? ""],
        !privateJwkMembers.contains(where: { members[$0] != nil })
    else { return nil }
    var jwk = ZitadelJSONObject()
    for name in names {
        guard let text = members[name]?.string else { return nil }
        jwk[name] = .string(text)
    }
    return usableJwk(jwk) ? jwk : nil
}

/// Sends DPoP proofs (RFC 9449). The key is ES256 or EdDSA.
public struct ZitadelDPoPSender: ZitadelProofSender {
    private let signer: any ZitadelSigner
    private let clock: any ZitadelClock
    private let jwk: ZitadelJSONObject
    public let algorithm: String

    public init(_ signer: any ZitadelSigner, clock: any ZitadelClock = ZitadelSystemClock()) throws {
        self.signer = signer
        self.clock = clock
        let key = try signer.publicKey()
        var rest = key.jwk
        for name in ["alg", "key_ops", "ext", "use", "kid"] { rest[name] = nil }
        let want = ["ES256": ("EC", "P-256"), "EdDSA": ("OKP", "Ed25519")][key.algorithm]
        guard let want, let jwk = publicJwk(.object(rest)), jwk["kty"]?.string == want.0,
            jwk["crv"]?.string == want.1
        else { throw ZitadelAuthError.config("dpop") }
        self.jwk = jwk
        algorithm = key.algorithm
    }

    public func thumbprint() throws -> String {
        try ZitadelThumbprint.of(ZitadelPublicKey(jwk: jwk, algorithm: algorithm))
    }

    /// A copy of the request with a `DPoP` header, and with a token also the `Authorization` header of the
    /// DPoP scheme. Token, introspection and revocation requests pass no token.
    public func prove(_ request: ZitadelHttpRequest, token: ZitadelAccessToken?, nonce: String?) async throws
        -> ZitadelHttpRequest
    {
        guard let url = request.address else { throw ZitadelAuthError.config("url") }
        var claims = ZitadelJSONObject([
            ("htm", .string(request.method)), ("htu", .string(canonicalTarget(url))),
            ("iat", ZitadelJSON(Int(clock.now().timeIntervalSince1970.rounded(.down)))),
            ("jti", .string(Base64URL.encode(ZitadelSystemRandom().bytes(16)))),
        ])
        if let nonce, !nonce.isEmpty { claims["nonce"] = .string(nonce) }
        if let token { claims["ath"] = .string(sha256URL(token.reveal())) }
        let signed = try await ZitadelJwt(clock: clock).sign(
            .object(claims), signer: signer,
            header: ZitadelJSONObject([("typ", .string(proofType)), ("jwk", .object(jwk))]))
        var out = request
        out.headers.set("dpop", signed)
        if let token { out.headers.set("authorization", "DPoP \(token.reveal())") }
        return out
    }
}

private func openProof(_ proof: String, accepted: [String]) throws -> (ZitadelJSONObject, ZitadelPublicKey) {
    let parts = proof.split(separator: ".", omittingEmptySubsequences: false).map(String.init)
    func object(_ part: String) throws -> ZitadelJSONObject {
        guard let data = Base64URL.decode(part), let found = try ZitadelJSON.parse(data).object else {
            throw ZitadelReason("not an object")
        }
        return found
    }
    guard parts.count == 3 else { throw ZitadelReason("not a JWT") }
    let header = try object(parts[0])
    guard header["typ"]?.string == proofType, header["crit"] == nil, let jwk = publicJwk(header["jwk"]),
        let found = ZitadelStandardAlgorithms.all.first(where: { $0.name == header["alg"]?.string }),
        accepted.contains(found.name)
    else { throw ZitadelReason("header") }
    let key = ZitadelPublicKey(jwk: jwk, algorithm: found.name)
    guard let signature = Base64URL.decode(parts[2]),
        found.verify(key, Data("\(parts[0]).\(parts[1])".utf8), signature)
    else { throw ZitadelReason("signature") }
    return (try object(parts[1]), key)
}

private func boundThumbprint(_ claims: ZitadelClaims) -> String? {
    claims["cnf"]?["jkt"]?.string.flatMap { $0.isEmpty ? nil : $0 }
}

/// The owner of a proof: one user and client. A token without `sub` counts against its key, so that such tokens
/// do not share one limit.
private func proofOwner(_ claims: ZitadelClaims, _ thumbprint: String) -> String {
    let subject = claims["sub"]?.string ?? ""
    let kind: ZitadelJSON = subject.isEmpty ? "jkt" : "sub"
    let issuer = claims["iss"]?.string.map(ZitadelJSON.string) ?? .null
    let user = ZitadelJSON.string(subject.isEmpty ? thumbprint : subject)
    let client = claims["client_id"]?.string.map(ZitadelJSON.string) ?? .null
    return ZitadelJSON.array([kind, issuer, user, client]).text()
}

/// Checks DPoP proofs at an API or an MCP server.
public struct ZitadelDPoPChecker: ZitadelSchemeChecker {
    public let bindsKey = true
    public let algorithms: [String]
    public let allowBearer: Bool
    /// The most unexpired proofs that one user and client can hold.
    public let maxProofsPerUser: Int
    private let replay: ZitadelReplayGuard
    private let clock: any ZitadelClock
    private let window: Double
    private let nonce: ZitadelSealer?

    /// `maxProofsPerUser` is the most unexpired proofs that one user and client can hold, by the `sub` and
    /// `client_id` of the token. A token without `sub` counts against its key. The default is 5000.
    public init(
        replay: ZitadelReplayGuard, algorithms: [String] = ["RS256", "PS256", "ES256", "ES384", "EdDSA"],
        windowSeconds: Int = 300, nonce: ZitadelSealer? = nil, allowBearer: Bool = false,
        maxProofsPerUser: Int? = nil, clock: any ZitadelClock = ZitadelSystemClock()
    ) throws {
        guard windowSeconds > 0, Double(windowSeconds) <= maxWindow else { throw ZitadelAuthError.config("window") }
        let known = ZitadelStandardAlgorithms.all.map(\.name)
        guard !algorithms.isEmpty, algorithms.allSatisfy(known.contains) else {
            throw ZitadelAuthError.config("algorithms")
        }
        let limit = maxProofsPerUser ?? defaultProofsPerUser
        guard limit >= 1 else { throw ZitadelAuthError.config("maxProofsPerUser") }
        self.maxProofsPerUser = limit
        self.replay = replay
        window = Double(windowSeconds)
        self.nonce = nonce
        self.clock = clock
        self.algorithms = algorithms
        self.allowBearer = allowBearer
    }

    /// The URL of `request` is the public address of the API plus the path of the request.
    public func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders {
        let proofs = request.headers.values("dpop")
        let authorizations = request.headers.values("authorization")
        guard proofs.count == 1, proofs[0].utf8.count <= maxProof, !proofs[0].contains(","),
            authorizations.count == 1, !authorizations[0].contains(",")
        else { throw refused("invalid_dpop_proof") }
        let authorization = authorizations[0]
        guard let space = authorization.firstIndex(of: " "), authorization[..<space].lowercased() == "dpop" else {
            throw refused("invalid_token")
        }
        let token = authorization[authorization.index(after: space)...].trimmingCharacters(in: .whitespaces)
        guard !token.isEmpty else { throw refused("invalid_token") }

        // The key that the proof carries, and the signature made with it.
        guard let (body, key) = try? openProof(proofs[0], accepted: algorithms) else {
            throw refused("invalid_dpop_proof")
        }
        // The request that it was made for.
        guard body["htm"]?.string == request.method, let target = body["htu"]?.string.flatMap(ZitadelURL.init),
            target.userInfo == nil, let actual = request.address,
            canonicalTarget(target) == canonicalTarget(actual)
        else { throw refused("invalid_dpop_proof") }
        // Its time and its ID.
        let now = clock.now().timeIntervalSince1970
        guard let iat = body["iat"]?.number, abs(now - iat) <= window, let jti = body["jti"]?.string, !jti.isEmpty,
            constantTimeEqual(body["ath"]?.string ?? "", sha256URL(token))
        else { throw refused("invalid_dpop_proof") }
        // The binding of the token.
        let thumbprint = try ZitadelThumbprint.of(key)
        guard sameText(boundThumbprint(claims), thumbprint) else { throw refused("invalid_token") }

        let headers = try checkNonce(body["nonce"]?.string, now: now)

        // Last, so that only a proof that holds is used up. The entry must outlive
        // the last moment at which the proof is fresh.
        let first = try await replay.first(
            "dpop", "\(thumbprint).\(jti)", lifeSeconds: Int((iat - now + window + 1).rounded(.up)),
            quota: ZitadelQuota(owner: proofOwner(claims, thumbprint), limit: maxProofsPerUser))
        guard first else { throw refused("invalid_dpop_proof", .proofRepeated) }
        return headers
    }

    private func checkNonce(_ value: String?, now: Double) throws -> ZitadelHeaders {
        var headers = ZitadelHeaders()
        guard let nonce else { return headers }
        let plain = value.flatMap { nonce.open(noncePurpose, $0) }
        let age: Double? = plain.flatMap { text in
            !text.isEmpty && text.utf8.allSatisfy({ $0 >= 48 && $0 <= 57 }) ? Double(text).map { now - $0 } : nil
        }
        let valid = age.map { abs($0) <= window } ?? false
        if valid, age! <= window / 2 { return headers }
        headers.set("dpop-nonce", try nonce.seal(noncePurpose, String(Int(now.rounded(.down)))))
        if !valid { throw refused("use_dpop_nonce", headers: headers) }
        return headers
    }
}

// MARK: - Reading a token and checking its binding

struct SentToken: Equatable {
    var scheme: String  // "", "Bearer" or "DPoP"
    var token: String?
    var invalid = false
}

private func schemeOf(_ value: String) -> String {
    let name = value.trimmingCharacters(in: .whitespaces).split(separator: " ").first?.lowercased() ?? ""
    return name == "bearer" ? "Bearer" : name == "dpop" ? "DPoP" : ""
}

func readToken(_ request: ZitadelHttpRequest) -> SentToken {
    if request.address?.queryValue("access_token") != nil { return SentToken(scheme: "Bearer", invalid: true) }
    guard let header = request.headers["authorization"] else { return SentToken(scheme: "") }
    let scheme = schemeOf(header)
    if scheme.isEmpty {
        // A second header is joined to the first one.
        let second = header.split(separator: ",").dropFirst().contains { !schemeOf(String($0)).isEmpty }
        return second ? SentToken(scheme: "Bearer", invalid: true) : SentToken(scheme: "")
    }
    let space = header.firstIndex(of: " ")
    let token = space.map { header[header.index(after: $0)...].trimmingCharacters(in: .whitespaces) } ?? ""
    return token.isEmpty || token.contains(" ") || token.contains(",")
        ? SentToken(scheme: scheme, invalid: true) : SentToken(scheme: scheme, token: token)
}

func schemeChecker(_ checkers: [any ZitadelProofChecker]) -> (any ZitadelSchemeChecker)? {
    checkers.lazy.compactMap { $0 as? any ZitadelSchemeChecker }.first { $0.bindsKey }
}

func allowsBearer(_ checkers: [any ZitadelProofChecker]) -> Bool {
    !checkers.contains { one in
        (one as? any ZitadelSchemeChecker).map { $0.bindsKey && !$0.allowBearer } ?? false
    }
}

/// The request as the caller saw it: the public origin in the place of the one of the server.
func publicRequest(_ request: ZitadelHttpRequest, address: String?) -> ZitadelHttpRequest {
    guard let own = request.address else { return request }
    var out = request
    let origin = address.flatMap(ZitadelURL.init)?.origin ?? own.origin
    out.url = origin + own.pathAndQuery
    return out
}

struct BindingRefusal {
    var status = 401
    var name = "invalid_token"
    var code = ZitadelErrorCode.proofInvalid
    var cause: (any Error)?
}

func checkBinding(
    _ request: ZitadelHttpRequest, address: String?, scheme: String, claims: ZitadelClaims,
    checkers: [any ZitadelProofChecker]
) async throws -> (headers: ZitadelHeaders, refusal: BindingRefusal?) {
    var headers = ZitadelHeaders()
    let hasScheme = schemeChecker(checkers) != nil
    let bad =
        scheme == "DPoP"
        ? !hasScheme || boundThumbprint(claims) == nil
        // A token that is bound to a key is worthless without a check of that key.
        : (claims["cnf"] != nil && (hasScheme || !checkers.contains { $0.bindsKey }))
            || (hasScheme && !allowsBearer(checkers))
    if bad { return (headers, BindingRefusal()) }
    for checker in checkers {
        if checker is any ZitadelSchemeChecker, checker.bindsKey, scheme != "DPoP" { continue }
        do {
            headers.append(
                contentsOf: try await checker.check(publicRequest(request, address: address), claims: claims))
        } catch {
            try Task.checkCancellation()
            let known = error as? ZitadelAuthError
            if let known { headers.append(contentsOf: known.responseHeaders) }
            let code = known?.code ?? .proofInvalid
            let status =
                code == .proofLimitReached
                ? 429 : code == .storeUnavailable || code == .serverUnavailable ? 503 : 401
            let name = scheme == "DPoP" ? known?.serverError ?? "invalid_token" : "invalid_token"
            return (headers, BindingRefusal(status: status, name: name, code: code, cause: error))
        }
    }
    return (headers, nil)
}

func bindingChallenges(
    _ fields: ZitadelChallenge, scheme: String, checkers: [any ZitadelProofChecker]
) -> [ZitadelChallenge] {
    var bearer = fields
    bearer.scheme = "Bearer"
    guard let found = schemeChecker(checkers) else { return [bearer] }
    var clean = fields
    clean.error = nil
    clean.errorDescription = nil
    func dpop(_ of: ZitadelChallenge) -> ZitadelChallenge {
        var out = of
        out.scheme = "DPoP"
        out.algs = found.algorithms
        return out
    }
    if !allowsBearer(checkers) { return [dpop(fields)] }
    clean.scheme = "Bearer"
    return scheme == "DPoP" ? [dpop(fields), clean] : [bearer, dpop(clean)]
}
