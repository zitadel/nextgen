import Foundation
import Logging
import MCP
import ZitadelAuth

/// A transport for the `Client` of the MCP Swift SDK that sends each message through the
/// client of `ZitadelMcpClient.connect`, which adds and renews the token.
public actor ZitadelMcpTransport: Transport {
    public nonisolated let logger = Logger(label: "zitadel.mcp", factory: { _ in SwiftLogNoOpLogHandler() })
    private let server: ZitadelResourceUrl
    private let http: any ZitadelHttpClient
    private let stream: AsyncThrowingStream<Data, any Swift.Error>
    private let continuation: AsyncThrowingStream<Data, any Swift.Error>.Continuation
    private var sessionId: String?
    private var protocolVersion: String?

    public init(_ server: ZitadelResourceUrl, client: any ZitadelHttpClient) {
        self.server = server
        http = client
        (stream, continuation) = AsyncThrowingStream<Data, any Swift.Error>.makeStream()
    }

    public func connect() async throws {}

    public func disconnect() async { continuation.finish() }

    public func receive() async -> AsyncThrowingStream<Data, any Swift.Error> { stream }

    public func didNegotiate(protocolVersion version: String) async { protocolVersion = version }

    public func send(_ data: Data, options: TransportSendOptions) async throws {
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/json")
        headers.set("accept", "application/json, text/event-stream")
        for (name, value) in options.headers { headers.set(name, value) }
        if let sessionId { headers.set("mcp-session-id", sessionId) }
        // A message can name its own revision, such as `server/discover` before any is
        // negotiated, and the header must say the same.
        let named = (try? ZitadelJSON.parse(data))?["params"]?["_meta"]?["io.modelcontextprotocol/protocolVersion"]?
            .string
        if let version = named ?? protocolVersion { headers.set("mcp-protocol-version", version) }
        let response = try await http.send(
            ZitadelHttpRequest(method: "POST", url: server.value, headers: headers, body: data))
        guard response.ok else { throw MCPError.internalError("the server answered \(response.status)") }
        if let id = response.headers["mcp-session-id"] { sessionId = id }
        if response.headers["content-type"]?.hasPrefix("text/event-stream") == true {
            for event in response.text.replacingOccurrences(of: "\r\n", with: "\n").components(separatedBy: "\n\n") {
                let lines = event.split(separator: "\n").filter { $0.hasPrefix("data:") }
                let text = lines.map { String($0.dropFirst(5).drop { $0 == " " }) }.joined(separator: "\n")
                if !text.isEmpty { continuation.yield(Data(text.utf8)) }
            }
        } else if !response.body.isEmpty {
            continuation.yield(response.body)
        }
    }
}
