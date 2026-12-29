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
    private let streamType = Int32(SOCK_STREAM.rawValue)
#else
    private let streamType = SOCK_STREAM
#endif

/// Answers one request on a loopback port, and keeps what it received.
private final class OneAnswer: @unchecked Sendable {
    let port: UInt16
    private let done = DispatchSemaphore(value: 0)
    private var received = ""

    init(_ response: String) throws {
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
            while !String(decoding: bytes, as: UTF8.self).contains("\r\n\r\n") {
                let count = recv(client, &buffer, buffer.count, 0)
                if count <= 0 { break }
                bytes += buffer.prefix(count)
            }
            received = String(decoding: bytes, as: UTF8.self)
            let out = Array(response.utf8)
            _ = send(client, out, out.count, 0)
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
private func pinned(_ server: OneAnswer) -> ZitadelHttpRequest {
    ZitadelHttpRequest(url: "http://mcp.invalid:\(server.port)/mcp", pinnedAddress: "127.0.0.1", timeout: 5)
}

@Suite private struct PinnedTransport {
    @Test func connectsToThePinnedAddressWithTheNameOfTheURL() async throws {
        let server = try OneAnswer("HTTP/1.1 200 OK\r\ncontent-length: 2\r\nset-cookie: a=1\r\n\r\nok")
        let answer = try await ZitadelURLSessionClient().send(pinned(server))
        #expect(answer.status == 200)
        #expect(answer.body == Data("ok".utf8))
        #expect(answer.headers.values("set-cookie") == ["a=1"])
        #expect(server.request().contains("Host: mcp.invalid:\(server.port)\r\n"))
    }

    @Test func followsNoRedirect() async throws {
        let server = try OneAnswer("HTTP/1.1 302 Found\r\nlocation: http://127.0.0.1:1/\r\ncontent-length: 0\r\n\r\n")
        #expect(try await ZitadelURLSessionClient().send(pinned(server)).status == 302)
    }

    @Test func givesNoBodyWhereThereIsNone() async throws {
        let server = try OneAnswer("HTTP/1.1 204 No Content\r\ncontent-length: 0\r\n\r\n")
        #expect(try await ZitadelURLSessionClient().send(pinned(server)).body.isEmpty)
    }

    @Test func refusesAnAnswerThatIsTooLarge() async throws {
        let server = try OneAnswer(
            "HTTP/1.1 200 OK\r\ncontent-length: 100\r\n\r\n" + String(repeating: "x", count: 100))
        await #expect(throws: (any Error).self) {
            _ = try await ZitadelURLSessionClient(maxBytes: 50).send(pinned(server))
        }
    }
}
