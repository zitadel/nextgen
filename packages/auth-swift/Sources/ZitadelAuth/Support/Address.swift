import Foundation

/// A parsed http or https address. The parser is strict: it refuses backslashes, spaces,
/// control characters and non-ASCII hosts instead of repairing them.
public struct ZitadelURL: Sendable, Equatable, CustomStringConvertible {
    public let scheme: String
    public let userInfo: String?
    /// Lower case. An IPv6 address keeps its brackets.
    public let host: String
    /// `nil` for the default port of the scheme.
    public let port: Int?
    /// Starts with `/`.
    public let path: String
    public let query: String?
    public let fragment: String?

    public var hostWithPort: String { port.map { "\(host):\($0)" } ?? host }
    public var origin: String { "\(scheme)://\(hostWithPort)" }
    public var effectivePort: Int { port ?? (scheme == "https" ? 443 : 80) }
    public var pathAndQuery: String { query.map { "\(path)?\($0)" } ?? path }

    public var description: String {
        var out = "\(scheme)://"
        if let userInfo { out += "\(userInfo)@" }
        out += hostWithPort + pathAndQuery
        if let fragment { out += "#\(fragment)" }
        return out
    }

    public var isLoopback: Bool { host == "localhost" || host == "127.0.0.1" || host == "[::1]" }
    public var isSecure: Bool { scheme == "https" || (scheme == "http" && isLoopback) }

    public var queryItems: [(String, String)] { query.map(ZitadelForm.decode) ?? [] }
    public func queryValue(_ name: String) -> String? { queryItems.first { $0.0 == name }?.1 }
    public func queryValues(_ name: String) -> [String] { queryItems.filter { $0.0 == name }.map(\.1) }

    public func withQuery(_ pairs: [(String, String)]) -> ZitadelURL {
        ZitadelURL(
            scheme: scheme, userInfo: userInfo, host: host, port: port, path: path,
            query: pairs.isEmpty ? nil : ZitadelForm.encode(pairs), fragment: fragment)
    }

    public func addingQuery(_ pairs: [(String, String)]) -> ZitadelURL {
        guard !pairs.isEmpty else { return self }
        let added = ZitadelForm.encode(pairs)
        return ZitadelURL(
            scheme: scheme, userInfo: userInfo, host: host, port: port, path: path,
            query: query.map { $0.isEmpty ? added : "\($0)&\(added)" } ?? added, fragment: fragment)
    }

    public func withPath(_ newPath: String) -> ZitadelURL {
        ZitadelURL(
            scheme: scheme, userInfo: userInfo, host: host, port: port,
            path: newPath.hasPrefix("/") ? newPath : "/" + newPath, query: nil, fragment: nil)
    }

    private init(
        scheme: String, userInfo: String?, host: String, port: Int?, path: String, query: String?, fragment: String?
    ) {
        self.scheme = scheme
        self.userInfo = userInfo
        self.host = host
        self.port = port
        self.path = path
        self.query = query
        self.fragment = fragment
    }

    public init?(_ text: String) {
        guard text.utf8.allSatisfy({ $0 > 0x20 && $0 != 0x7f && $0 != UInt8(ascii: "\\") }) else { return nil }
        guard let separator = text.range(of: "://") else { return nil }
        let scheme = text[..<separator.lowerBound].lowercased()
        guard scheme == "http" || scheme == "https" else { return nil }
        var rest = text[separator.upperBound...]
        let end = rest.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? rest.endIndex
        var authority = rest[..<end]
        rest = rest[end...]
        var userInfo: String?
        if let at = authority.lastIndex(of: "@") {
            userInfo = String(authority[..<at])
            authority = authority[authority.index(after: at)...]
        }
        var host: Substring
        var portText: Substring?
        if authority.hasPrefix("[") {
            guard let close = authority.firstIndex(of: "]") else { return nil }
            host = authority[...close]
            let after = authority[authority.index(after: close)...]
            if !after.isEmpty {
                guard after.hasPrefix(":") else { return nil }
                portText = after.dropFirst()
            }
            guard host.dropFirst().dropLast().allSatisfy({ $0.isHexDigit || $0 == ":" || $0 == "." }) else {
                return nil
            }
        } else {
            let pieces = authority.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false)
            host = pieces.first ?? ""
            if pieces.count > 1 { portText = pieces[1] }
            guard
                host.utf8.allSatisfy({ c in
                    Base64URL.isAlphabet(c) || c == UInt8(ascii: ".")
                })
            else { return nil }
        }
        guard !host.isEmpty else { return nil }
        var port: Int?
        if let portText, !portText.isEmpty {
            guard portText.allSatisfy(\.isASCII), portText.allSatisfy(\.isNumber), let value = Int(portText),
                value <= 65535
            else { return nil }
            if value != (scheme == "https" ? 443 : 80) { port = value }
        }
        var fragment: String?
        if let hash = rest.firstIndex(of: "#") {
            fragment = String(rest[rest.index(after: hash)...])
            rest = rest[..<hash]
        }
        var query: String?
        if let mark = rest.firstIndex(of: "?") {
            query = String(rest[rest.index(after: mark)...])
            rest = rest[..<mark]
        }
        self.init(
            scheme: scheme, userInfo: userInfo, host: host.lowercased(), port: port,
            path: rest.isEmpty ? "/" : String(rest), query: query, fragment: fragment)
    }
}

func isSecureURL(_ value: String) -> Bool { ZitadelURL(value)?.isSecure ?? false }
