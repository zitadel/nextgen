import Foundation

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

#if canImport(Darwin)
    private let sendFlags: Int32 = 0
#else
    private let sendFlags = Int32(MSG_NOSIGNAL)
#endif

private let maxWaiting = 16
private let maxRequest = 16 * 1024

/// A port of the loopback address that waits for one callback.
private struct LoopbackListener: Sendable {
    let socketNumber: Int32
    let port: UInt16

    init() throws {
        let failed = ZitadelAuthError(.loginRefused)
        let found = socket(AF_INET, streamType, 0)
        guard found >= 0 else { throw failed }
        var address = sockaddr_in()
        address.sin_family = sa_family_t(AF_INET)
        address.sin_addr.s_addr = inet_addr("127.0.0.1")
        var length = socklen_t(MemoryLayout<sockaddr_in>.size)
        let ready = withUnsafeMutablePointer(to: &address) { pointer in
            pointer.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                bind(found, $0, length) == 0 && listen(found, Int32(maxWaiting)) == 0
                    && getsockname(found, $0, &length) == 0
            }
        }
        guard ready, fcntl(found, F_SETFL, O_NONBLOCK) == 0 else {
            _ = close(found)
            throw failed
        }
        socketNumber = found
        port = UInt16(bigEndian: address.sin_port)
    }

    func stop() { _ = close(socketNumber) }

    /// The query of the first callback with this state. Other requests get 404.
    func answer(state: String, seconds: Double) async throws -> [(String, String)] {
        let deadline = Date().addingTimeInterval(seconds)
        // A browser can open a connection and send nothing, so several wait at once.
        var clients: [(socket: Int32, received: [UInt8])] = []
        defer { for client in clients { _ = close(client.socket) } }
        while Date() < deadline {
            let next = accept(socketNumber, nil, nil)
            if next >= 0 {
                _ = fcntl(next, F_SETFL, O_NONBLOCK)
                #if canImport(Darwin)
                    var on: Int32 = 1
                    _ = setsockopt(next, SOL_SOCKET, SO_NOSIGPIPE, &on, socklen_t(MemoryLayout<Int32>.size))
                #endif
                if clients.count == maxWaiting { _ = close(clients.removeFirst().socket) }
                clients.append((next, []))
            }
            var index = 0
            while index < clients.count {
                var buffer = [UInt8](repeating: 0, count: 4096)
                let count = recv(clients[index].socket, &buffer, buffer.count, 0)
                if count < 0, errno == EAGAIN || errno == EWOULDBLOCK || errno == EINTR {
                    index += 1
                    continue
                }
                clients[index].received += buffer.prefix(max(count, 0))
                let text = String(decoding: clients[index].received, as: UTF8.self)
                let complete = text.contains("\r\n\r\n")
                if count > 0, !complete, clients[index].received.count < maxRequest {
                    index += 1
                    continue
                }
                let found = complete ? callback(text, state: state) : nil
                let body = "You can close this window and return to the terminal.\n"
                let response =
                    found == nil
                    ? "HTTP/1.1 404 Not Found\r\ncontent-length: 0\r\nconnection: close\r\n\r\n"
                    : "HTTP/1.1 200 OK\r\ncontent-type: text/plain\r\ncontent-length: \(body.utf8.count)\r\n"
                        + "connection: close\r\n\r\n\(body)"
                let bytes = Array(response.utf8)
                _ = send(clients[index].socket, bytes, bytes.count, sendFlags)
                _ = close(clients.remove(at: index).socket)
                if let found { return found }
            }
            try await Task.sleep(nanoseconds: 20_000_000)
        }
        throw ZitadelAuthError(.tryAgain)
    }

    private func callback(_ request: String, state: String) -> [(String, String)]? {
        let line = request.prefix { $0 != "\r\n" }.split(separator: " ")
        guard line.count == 3, line[1].hasPrefix("/"),
            let url = ZitadelURL("http://127.0.0.1\(line[1])"), url.path == "/callback",
            url.queryValue("state") == state
        else { return nil }
        return url.queryItems
    }
}

/// The login of a tool on the own machine of the user: it waits on a loopback
/// port for the answer of the browser.
public struct ZitadelLoopbackLogin: Sendable {
    private let logins: ZitadelLogin

    public init(_ login: ZitadelLogin) { logins = login }

    /// `open` shows the address to the user, for example in the browser. It
    /// throws `try_again` when the wait ends and `login_refused` when `open` fails.
    public func login(
        request: ZitadelLoginStartOptions = ZitadelLoginStartOptions(), timeout: Double = 300,
        open: (String) async throws -> Void
    ) async throws -> ZitadelTokenSet {
        let listener = try LoopbackListener()
        defer { listener.stop() }
        let redirectURL = "http://127.0.0.1:\(listener.port)/callback"
        let (location, attempt) = try await logins.prepare(request, redirectURL: redirectURL)
        // It waits while `open` runs, which can itself wait for the browser.
        let waiting = Task { try await listener.answer(state: attempt.state, seconds: timeout) }
        let params: [(String, String)]
        do {
            params = try await withTaskCancellationHandler {
                do {
                    try await open(location)
                } catch {
                    // The listener must not be closed while it is read.
                    waiting.cancel()
                    _ = await waiting.result
                    throw ZitadelAuthError(.loginRefused, cause: error)
                }
                return try await waiting.value
            } onCancel: {
                waiting.cancel()
            }
        } catch is CancellationError {
            throw ZitadelAuthError(.tryAgain)
        }
        return try await logins.accept(params, attempt, redirectURL: redirectURL).tokens
    }
}
