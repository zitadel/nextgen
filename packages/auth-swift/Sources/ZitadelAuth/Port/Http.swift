import Foundation

/// Header fields. Names compare without letter case, and a name can have several values.
public struct ZitadelHeaders: Sendable, Sequence, ExpressibleByDictionaryLiteral {
    private var fields: [(String, String)] = []

    public init() {}
    public init(_ pairs: [(String, String)]) { fields = pairs }
    public init(dictionaryLiteral elements: (String, String)...) { fields = elements }

    /// All values of a name, joined with `, `.
    public subscript(_ name: String) -> String? {
        let found = values(name)
        return found.isEmpty ? nil : found.joined(separator: ", ")
    }

    public func values(_ name: String) -> [String] {
        let wanted = name.lowercased()
        return fields.filter { $0.0.lowercased() == wanted }.map(\.1)
    }

    public func contains(_ name: String) -> Bool { !values(name).isEmpty }

    public mutating func add(_ name: String, _ value: String) { fields.append((name, value)) }

    public mutating func set(_ name: String, _ value: String) {
        remove(name)
        fields.append((name, value))
    }

    public mutating func remove(_ name: String) {
        let wanted = name.lowercased()
        fields.removeAll { $0.0.lowercased() == wanted }
    }

    public mutating func append(contentsOf other: ZitadelHeaders) { fields += other.fields }

    public var isEmpty: Bool { fields.isEmpty }

    public func makeIterator() -> IndexingIterator<[(String, String)]> { fields.makeIterator() }
}

/// An HTTP request: one that comes in to the application, or one that the library sends.
public struct ZitadelHttpRequest: Sendable {
    public var method: String
    /// An absolute address.
    public var url: String
    public var headers: ZitadelHeaders
    public var body: Data
    /// The IP address to connect to instead of looking up the host again.
    public var pinnedAddress: String?
    public var timeout: TimeInterval
    /// The address that the server saw the request come from, when it knows it.
    public var peerAddress: String?

    public init(
        method: String = "GET", url: String, headers: ZitadelHeaders = ZitadelHeaders(), body: Data = Data(),
        pinnedAddress: String? = nil, timeout: TimeInterval = 10, peerAddress: String? = nil
    ) {
        self.method = method
        self.url = url
        self.headers = headers
        self.body = body
        self.pinnedAddress = pinnedAddress
        self.timeout = timeout
        self.peerAddress = peerAddress
    }

    public var address: ZitadelURL? { ZitadelURL(url) }

    /// The value of the first cookie with this name.
    public func cookie(_ name: String) -> String? {
        for header in headers.values("cookie") {
            for part in header.split(separator: ";") {
                let trimmed = part.drop(while: { $0 == " " || $0 == "\t" })
                guard let equals = trimmed.firstIndex(of: "="), trimmed[..<equals] == name[...] else { continue }
                return String(trimmed[trimmed.index(after: equals)...])
            }
        }
        return nil
    }
}

public struct ZitadelHttpResponse: Sendable {
    public var status: Int
    public var headers: ZitadelHeaders
    public var body: Data

    /// Why the library refused the request, for the event of a tool call.
    var refusal: ZitadelErrorCode?

    public init(status: Int, headers: ZitadelHeaders = ZitadelHeaders(), body: Data = Data()) {
        self.status = status
        self.headers = headers
        self.body = body
    }

    public var ok: Bool { (200..<300).contains(status) }
    public var text: String { String(decoding: body, as: UTF8.self) }

    public static func json(_ value: ZitadelJSON, status: Int = 200) -> ZitadelHttpResponse {
        ZitadelHttpResponse(status: status, headers: ["content-type": "application/json"], body: value.data())
    }

    public static func redirect(_ location: String, status: Int = 302) -> ZitadelHttpResponse {
        ZitadelHttpResponse(status: status, headers: ["location": location])
    }
}

/// Sends a request. An implementation never follows a redirect.
public protocol ZitadelHttpClient: Sendable {
    func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse
}

/// A client from a closure.
public struct ZitadelClosureHttpClient: ZitadelHttpClient {
    private let run: @Sendable (ZitadelHttpRequest) async throws -> ZitadelHttpResponse

    public init(_ run: @escaping @Sendable (ZitadelHttpRequest) async throws -> ZitadelHttpResponse) { self.run = run }

    public func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse { try await run(request) }
}

/// A `Host` with a path, a query or a user in it would change the path that guards check.
func badHost(_ host: String) -> Bool {
    host.isEmpty || host.contains { $0.isWhitespace || "/?#\\@".contains($0) }
}
