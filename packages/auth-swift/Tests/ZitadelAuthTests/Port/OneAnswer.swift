import Foundation
import Testing

@testable import ZitadelAuth

#if canImport(Darwin)
    import Darwin
#elseif canImport(Glibc)
    import Glibc
#elseif canImport(Musl)
    import Musl
#endif

#if canImport(Glibc)
    let streamType = Int32(SOCK_STREAM.rawValue)
#else
    let streamType = SOCK_STREAM
#endif

/// Answers one request on a loopback port, and keeps what it received.
final class OneAnswer: @unchecked Sendable {
    let port: UInt16
    private let done = DispatchSemaphore(value: 0)
    private var received = ""

    init(_ response: String?) throws {
        let listener = socket(AF_INET, streamType, 0)
        var address = sockaddr_in()
        address.sin_family = sa_family_t(AF_INET)
        address.sin_addr.s_addr = inet_addr("127.0.0.1")
        var length = socklen_t(MemoryLayout<sockaddr_in>.size)
        let ready = withUnsafeMutablePointer(to: &address) { pointer in
            pointer.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                bind(listener, $0, length) == 0 && listen(listener, 1) == 0 && getsockname(listener, $0, &length) == 0
            }
        }
        try #require(ready)
        port = UInt16(bigEndian: address.sin_port)
        Thread.detachNewThread { [self] in
            let client = accept(listener, nil, nil)
            var buffer = [UInt8](repeating: 0, count: 4096)
            var bytes: [UInt8] = []
            var needed = Int.max
            while bytes.count < needed {
                let count = recv(client, &buffer, buffer.count, 0)
                if count <= 0 { break }
                bytes += buffer.prefix(count)
                let text = String(decoding: bytes, as: UTF8.self)
                if let end = text.range(of: "\r\n\r\n") {
                    let head = text[..<end.lowerBound].lowercased()
                    let length = head.components(separatedBy: "\r\n")
                        .first { $0.hasPrefix("content-length:") }
                        .flatMap { Int($0.dropFirst("content-length:".count).trimmingCharacters(in: .whitespaces)) }
                    needed = text[..<end.upperBound].utf8.count + (length ?? 0)
                }
            }
            received = String(decoding: bytes, as: UTF8.self)
            if let response {
                let out = Array(response.utf8)
                _ = send(client, out, out.count, 0)
            } else {
                Thread.sleep(forTimeInterval: 2)
            }
            _ = close(client)
            _ = close(listener)
            done.signal()
        }
    }

    func request() -> String {
        done.wait()
        done.signal()
        return received
    }
}

/// A name that no lookup finds, so only the pinned address can reach the server.
func pinned(_ server: OneAnswer) -> ZitadelHttpRequest {
    ZitadelHttpRequest(url: "http://mcp.invalid:\(server.port)/mcp", pinnedAddress: "127.0.0.1", timeout: 5)
}
