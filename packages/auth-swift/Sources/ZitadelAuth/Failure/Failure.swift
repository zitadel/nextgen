import Foundation

/// The stable code of a `ZitadelAuthError`, the same in every ZITADEL auth library.
public enum ZitadelErrorCode: String, Sendable, CaseIterable {
    case assuranceRequired = "assurance_required"
    case callbackInvalid = "callback_invalid"
    case configInvalid = "config_invalid"
    case credentialFailed = "credential_failed"
    case issuerMismatch = "issuer_mismatch"
    case issuerNotAllowed = "issuer_not_allowed"
    case loginRefused = "login_refused"
    case loginRequired = "login_required"
    case permissionMissing = "permission_missing"
    case proofInvalid = "proof_invalid"
    case proofLimitReached = "proof_limit_reached"
    case proofRepeated = "proof_repeated"
    case renewalRefused = "renewal_refused"
    case serverRefused = "server_refused"
    case serverUnavailable = "server_unavailable"
    case sessionTooLarge = "session_too_large"
    case storeUnavailable = "store_unavailable"
    case tokenExpired = "token_expired"
    case tokenInvalid = "token_invalid"
    case tryAgain = "try_again"
    case webhookInvalid = "webhook_invalid"

    /// The HTTP status of an answer for this code.
    public var httpStatus: Int {
        switch self {
        case .assuranceRequired, .loginRequired, .proofInvalid, .proofRepeated, .tokenExpired, .tokenInvalid,
            .webhookInvalid:
            401
        case .callbackInvalid, .issuerMismatch: 400
        case .loginRefused, .permissionMissing: 403
        case .proofLimitReached: 429
        case .serverRefused: 502
        case .credentialFailed, .serverUnavailable, .storeUnavailable, .tryAgain: 503
        case .configInvalid, .issuerNotAllowed, .renewalRefused, .sessionTooLarge: 500
        }
    }

    /// Whether the same call can work later.
    public var isTemporary: Bool {
        switch self {
        case .credentialFailed, .proofLimitReached, .serverUnavailable, .storeUnavailable, .tryAgain: true
        default: false
        }
    }
}

/// The one error of this library. Its message never holds a token, a secret or the
/// description that the server sent.
public struct ZitadelAuthError: Error, Sendable, CustomStringConvertible, LocalizedError {
    public let code: ZitadelErrorCode
    /// The setting that is wrong, for `configInvalid`.
    public let field: String?
    /// Where to sign in, for `loginRequired`.
    public let loginURL: String?
    /// The error of an OAuth challenge that belongs to this error.
    public let standard: String?
    public let serverError: String?
    public let serverDescription: String?
    public let cause: (any Error)?
    /// The link where the user gives consent, from a `consent_required` answer. It is never fetched.
    public var consentURL: String?
    /// The cause that the server gave with a `consent_required` answer.
    public var consentCause: String?
    /// Headers that belong on the answer, such as a new `DPoP-Nonce`.
    public var responseHeaders = ZitadelHeaders()

    public init(
        _ code: ZitadelErrorCode, field: String? = nil, loginURL: String? = nil, standard: String? = nil,
        serverError: String? = nil, serverDescription: String? = nil, cause: (any Error)? = nil
    ) {
        self.code = code
        self.field = field
        self.loginURL = loginURL
        self.standard = standard
        self.serverError = serverError
        self.serverDescription = serverDescription
        self.cause = cause
    }

    public static func config(_ field: String, cause: (any Error)? = nil) -> ZitadelAuthError {
        ZitadelAuthError(.configInvalid, field: field, cause: cause)
    }

    public var httpStatus: Int { code.httpStatus }
    public var temporary: Bool { code.isTemporary }
    public var description: String { field.map { "\(code.rawValue) (\($0))" } ?? code.rawValue }
    public var errorDescription: String? { description }

    /// Whether `error` is an error of this library, with `code` when one is given.
    public static func matches(_ error: (any Error)?, _ code: ZitadelErrorCode? = nil) -> Bool {
        guard let found = error as? ZitadelAuthError else { return false }
        return code == nil || found.code == code
    }
}

/// A `WWW-Authenticate` challenge of the Bearer or DPoP scheme.
public struct ZitadelChallenge: Sendable, Equatable, CustomStringConvertible {
    public var scheme: String
    public var realm: String?
    public var error: String?
    public var errorDescription: String?
    public var scope: [String]?
    public var acrValues: [String]?
    public var maxAgeSeconds: Int?
    public var resourceMetadata: String?
    public var algs: [String]?

    public init(
        scheme: String = "Bearer", realm: String? = nil, error: String? = nil, errorDescription: String? = nil,
        scope: [String]? = nil, acrValues: [String]? = nil, maxAgeSeconds: Int? = nil,
        resourceMetadata: String? = nil, algs: [String]? = nil
    ) {
        self.scheme = scheme
        self.realm = realm
        self.error = error
        self.errorDescription = errorDescription
        self.scope = scope
        self.acrValues = acrValues
        self.maxAgeSeconds = maxAgeSeconds
        self.resourceMetadata = resourceMetadata
        self.algs = algs
    }

    public static func parse(_ header: String) -> ZitadelChallenge? { parse([header]) }

    /// The first Bearer or DPoP challenge of the headers.
    public static func parse(_ headers: [String]) -> ZitadelChallenge? {
        for header in headers {
            let chars = Array(header.unicodeScalars)
            var i = 0
            func isSpace(_ c: Unicode.Scalar) -> Bool { c.properties.isWhitespace }
            func skip() { while i < chars.count, isSpace(chars[i]) { i += 1 } }
            func isName(_ c: Unicode.Scalar) -> Bool {
                c.isASCII && (Base64URL.isAlphabet(UInt8(c.value)) || c == ".")
            }
            skip()
            var scheme = ""
            while i < chars.count, !isSpace(chars[i]) {
                scheme.unicodeScalars.append(chars[i])
                i += 1
            }
            guard scheme.lowercased() == "bearer" || scheme.lowercased() == "dpop" else { continue }
            var found: [String: String] = [:]
            // One pass over the text, so that a hostile header cannot make it slow.
            while i < chars.count {
                guard isName(chars[i]) else {
                    i += 1
                    continue
                }
                var name = ""
                while i < chars.count, isName(chars[i]) {
                    name.unicodeScalars.append(chars[i])
                    i += 1
                }
                skip()
                guard i < chars.count, chars[i] == "=" else { continue }
                i += 1
                skip()
                var value = String.UnicodeScalarView()
                if i < chars.count, chars[i] == "\"" {
                    i += 1
                    var closed = false
                    while i < chars.count {
                        if chars[i] == "\"" {
                            closed = true
                            i += 1
                            break
                        }
                        if chars[i] == "\\", i + 1 < chars.count { i += 1 }
                        value.append(chars[i])
                        i += 1
                    }
                    // A quoted value that never ends is no value.
                    if !closed { value = String.UnicodeScalarView() }
                } else {
                    while i < chars.count, !isSpace(chars[i]), chars[i] != ",", chars[i] != "\"" {
                        value.append(chars[i])
                        i += 1
                    }
                }
                found[name.lowercased()] = String(value)
            }
            func list(_ name: String) -> [String]? {
                found[name].map { $0.split(whereSeparator: \.isWhitespace).map(String.init) }
            }
            let age = found["max_age"].flatMap { text in
                !text.isEmpty && text.utf8.allSatisfy({ $0 >= 48 && $0 <= 57 }) ? Int(text) : nil
            }
            return ZitadelChallenge(
                scheme: scheme, realm: found["realm"], error: found["error"],
                errorDescription: found["error_description"], scope: list("scope"), acrValues: list("acr_values"),
                maxAgeSeconds: age, resourceMetadata: found["resource_metadata"], algs: list("algs"))
        }
        return nil
    }

    public var description: String {
        let pairs: [(String, String?)] = [
            ("realm", realm), ("error", error), ("error_description", errorDescription),
            ("scope", scope?.joined(separator: " ")), ("acr_values", acrValues?.joined(separator: " ")),
            ("max_age", maxAgeSeconds.map(String.init)), ("resource_metadata", resourceMetadata),
            ("algs", algs?.joined(separator: " ")),
        ]
        let list = pairs.compactMap { name, value -> String? in
            guard let value, !value.isEmpty else { return nil }
            // RFC 9470 writes `max_age` without quotes.
            if name == "max_age" { return "\(name)=\(value)" }
            var clean = ""
            // A line break would end the header.
            for c in value.unicodeScalars where c != "\r" && c != "\n" && c != "\0" {
                if c == "\"" || c == "\\" { clean += "\\" }
                clean.unicodeScalars.append(c)
            }
            return "\(name)=\"\(clean)\""
        }.joined(separator: ", ")
        return list.isEmpty ? scheme : "\(scheme) \(list)"
    }
}

/// A problem details body (RFC 9457).
public struct ZitadelProblem: Sendable {
    public let type: String?
    public let title: String
    public let status: Int
    public let detail: String?
    public let instance: String?
    public let extensions: ZitadelJSONObject

    public init(
        type: String? = nil, title: String, status: Int, detail: String? = nil, instance: String? = nil,
        extensions: ZitadelJSONObject = ZitadelJSONObject()
    ) throws {
        guard (400...599).contains(status) else { throw ZitadelAuthError.config("status") }
        self.type = type.flatMap { $0.isEmpty ? nil : $0 }
        self.title = title
        self.status = status
        self.detail = detail
        self.instance = instance
        self.extensions = extensions
    }

    public var json: ZitadelJSON {
        var out = extensions
        if let type { out["type"] = .string(type) }
        out["title"] = .string(title)
        out["status"] = ZitadelJSON(status)
        if let detail { out["detail"] = .string(detail) }
        if let instance { out["instance"] = .string(instance) }
        return .object(out)
    }

    public func response(headers: ZitadelHeaders = ZitadelHeaders()) -> ZitadelHttpResponse {
        var headers = headers
        headers.set("content-type", "application/problem+json")
        return ZitadelHttpResponse(status: status, headers: headers, body: json.data())
    }
}
