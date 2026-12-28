import CZitadelCurl
import Foundation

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
