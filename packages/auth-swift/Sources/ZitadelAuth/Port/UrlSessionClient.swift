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
