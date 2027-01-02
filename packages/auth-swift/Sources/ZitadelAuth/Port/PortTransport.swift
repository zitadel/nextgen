import CZitadelCurl
import Foundation

#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif

struct ZitadelTransportError: Error, CustomStringConvertible {
    let description: String
}

/// The default client, on `URLSession`. It follows no redirect, keeps no cookie and no
/// cache, and reads at most `maxBytes` of an answer. A request with a `pinnedAddress` goes
/// there with the system libcurl, because `URLSession` cannot choose the address.
public struct ZitadelURLSessionClient: ZitadelHttpClient {
    private let maxBytes: Int

    public init(maxBytes: Int = 16 * 1024 * 1024) { self.maxBytes = maxBytes }

    public func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        if let address = request.pinnedAddress {
            return try await sendPinned(request, to: address, maxBytes: maxBytes)
        }
        guard let url = URL(string: request.url) else { throw ZitadelTransportError(description: "address") }
        var wire = URLRequest(url: url)
        wire.httpMethod = request.method
        wire.timeoutInterval = request.timeout
        wire.httpShouldHandleCookies = false
        for (name, value) in request.headers { wire.addValue(value, forHTTPHeaderField: name) }
        if !request.body.isEmpty { wire.httpBody = request.body }

        let collector = Collector(maxBytes: maxBytes)
        let configuration = URLSessionConfiguration.ephemeral
        configuration.httpCookieStorage = nil
        configuration.urlCache = nil
        configuration.timeoutIntervalForResource = request.timeout
        let session = URLSession(configuration: configuration, delegate: collector, delegateQueue: nil)
        defer { session.finishTasksAndInvalidate() }
        let task = session.dataTask(with: wire)
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                collector.continuation = continuation
                task.resume()
            }
        } onCancel: {
            task.cancel()
        }
    }

    private final class Collector: NSObject, URLSessionDataDelegate, @unchecked Sendable {
        let maxBytes: Int
        var body = Data()
        var tooLarge = false
        var redirect: HTTPURLResponse?
        var continuation: CheckedContinuation<ZitadelHttpResponse, any Error>?

        init(maxBytes: Int) { self.maxBytes = maxBytes }

        func urlSession(
            _ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
            newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void
        ) {
            redirect = response
            completionHandler(nil)
        }

        func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
            if body.count + data.count > maxBytes {
                tooLarge = true
                dataTask.cancel()
                return
            }
            body.append(data)
        }

        func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
            guard let continuation else { return }
            self.continuation = nil
            if tooLarge {
                continuation.resume(throwing: ZitadelTransportError(description: "the answer is too large"))
                return
            }
            guard let response = (task.response as? HTTPURLResponse) ?? redirect else {
                // The error of URLSession can name the address, never a header or a body.
                continuation.resume(throwing: error ?? ZitadelTransportError(description: "no answer"))
                return
            }
            if let error, redirect == nil {
                continuation.resume(throwing: error)
                return
            }
            var headers = ZitadelHeaders()
            for (name, value) in response.allHeaderFields {
                guard let name = name as? String, let value = value as? String else { continue }
                if name.lowercased() == "set-cookie" {
                    for one in Self.splitCookies(value) { headers.add(name, one) }
                } else {
                    headers.add(name, value)
                }
            }
            continuation.resume(
                returning: ZitadelHttpResponse(status: response.statusCode, headers: headers, body: body))
        }

        /// Foundation joins repeated `Set-Cookie` fields with a comma. A comma also appears
        /// in `Expires`, so split only before something that looks like `name=`.
        static func splitCookies(_ value: String) -> [String] {
            var out: [String] = []
            var current = ""
            let parts = value.split(separator: ",", omittingEmptySubsequences: false)
            for part in parts {
                let text = part.drop(while: { $0 == " " })
                let name = text.prefix(while: { $0 != "=" && $0 != ";" })
                let starts = name.count < text.count && text.dropFirst(name.count).first == "=" && !name.contains(" ")
                if starts, !current.isEmpty {
                    out.append(current)
                    current = String(text)
                } else {
                    current += current.isEmpty ? String(text) : "," + part
                }
            }
            if !current.isEmpty { out.append(current) }
            return out
        }
    }
}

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

/// Sends a request to `pinnedAddress`, while TLS still checks the name of the address in the
/// request. `URLSession` cannot do this, so it uses the system libcurl.
func sendPinned(_ request: ZitadelHttpRequest, to address: String, maxBytes: Int) async throws
    -> ZitadelHttpResponse
{
    var lines: [String] = []
    for (name, value) in request.headers {
        let line = value.isEmpty ? "\(name);" : "\(name): \(value)"
        guard !line.unicodeScalars.contains(where: { $0 == "\r" || $0 == "\n" || $0 == "\0" }) else {
            throw ZitadelTransportError(description: "header")
        }
        lines.append(line)
    }
    guard let handle = zitadel_curl_cancel_new() else { throw ZitadelTransportError(description: "no memory") }
    let cancel = Cancel(handle)
    // Every host and port of this one request goes to the checked address.
    let target = address.contains(":") ? "::[\(address)]:" : "::\(address):"
    let headers = lines
    return try await withTaskCancellationHandler {
        try await withCheckedThrowingContinuation { continuation in
            // libcurl blocks, so it must not run on a thread of the Swift pool.
            DispatchQueue.global().async {
                continuation.resume(
                    with: Result {
                        try perform(request, headers, target: target, maxBytes: maxBytes, cancel: cancel)
                    })
            }
        }
    } onCancel: {
        zitadel_curl_cancel_set(cancel.handle)
    }
}

private final class Cancel: @unchecked Sendable {
    let handle: OpaquePointer
    init(_ handle: OpaquePointer) { self.handle = handle }
    deinit { zitadel_curl_cancel_free(handle) }
}

private func perform(
    _ request: ZitadelHttpRequest, _ lines: [String], target: String, maxBytes: Int, cancel: Cancel
) throws -> ZitadelHttpResponse {
    let owned = lines.map { strdup($0) }
    defer { for one in owned { free(one) } }
    let pointers: [UnsafePointer<CChar>?] = owned.map { $0.map { UnsafePointer($0) } }
    var answer = zitadel_curl_answer()
    defer { zitadel_curl_answer_free(&answer) }
    let code = pointers.withUnsafeBufferPointer { headers in
        request.body.withUnsafeBytes { body in
            zitadel_curl_send(
                request.method, request.url, headers.baseAddress, headers.count, body.baseAddress, body.count,
                target, max(1, Int(request.timeout * 1000)), maxBytes, cancel.handle, &answer)
        }
    }
    if answer.too_large != 0 { throw ZitadelTransportError(description: "the answer is too large") }
    guard code == 0 else {
        // The message of libcurl names neither the address nor a header.
        throw ZitadelTransportError(description: String(cString: zitadel_curl_message(code)))
    }
    var headers = ZitadelHeaders()
    let text = String(
        decoding: UnsafeRawBufferPointer(start: answer.headers, count: answer.headers_length), as: UTF8.self)
    for line in text.split(whereSeparator: \.isNewline) {
        guard let colon = line.firstIndex(of: ":") else { continue }
        headers.add(
            String(line[..<colon]), line[line.index(after: colon)...].trimmingCharacters(in: .whitespaces))
    }
    return ZitadelHttpResponse(
        status: answer.status, headers: headers,
        body: answer.body.map { Data(bytes: $0, count: answer.body_length) } ?? Data())
}
