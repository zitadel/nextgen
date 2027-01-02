import Foundation
import MCP
import ZitadelAuth

/// Serves an MCP server of the official Swift SDK behind `ZitadelMcpEndpoint`.
///
/// Each request gets a new server from `make`, with what the gate knows about the caller.
/// The server holds no state between requests.
public struct ZitadelMcpSDKHandler: ZitadelMcpHandler {
    private let make: @Sendable (ZitadelMcpAuthInfo?) async throws -> Server

    public init(_ make: @escaping @Sendable (ZitadelMcpAuthInfo?) async throws -> Server) {
        self.make = make
    }

    public func fetch(_ request: ZitadelHttpRequest, authInfo: ZitadelMcpAuthInfo?) async throws
        -> ZitadelHttpResponse
    {
        guard request.method == "POST" else {
            var headers = ZitadelHeaders()
            headers.set("allow", "POST")
            return ZitadelHttpResponse(status: 405, headers: headers)
        }
        // The gate has checked the host and the origin before this call.
        let transport = StatelessHTTPServerTransport(validators: [])
        let server = try await make(authInfo)
        try await server.start(transport: transport)
        var fields: [String: String] = [:]
        for name in ["content-type", "accept", "mcp-protocol-version", "mcp-method", "mcp-name"] {
            if let value = request.headers[name] { fields[name] = value }
        }
        let answer = await transport.handleRequest(
            HTTPRequest(method: request.method, headers: fields, body: request.body, path: request.address?.path))
        var headers = ZitadelHeaders()
        for (name, value) in answer.headers { headers.set(name, value) }
        var body = Data()
        switch answer.body {
        case .empty: break
        case .data(let data): body = data
        case .stream(let stream): for try await chunk in stream { body.append(chunk) }
        }
        await server.stop()
        return ZitadelHttpResponse(status: answer.statusCode, headers: headers, body: body)
    }
}

/// What `ZitadelPolicyMeta` returns, as the `_meta` of a tool, a resource or a prompt.
public func zitadelMetadata(_ policy: ZitadelJSONObject) throws -> Metadata {
    try JSONDecoder().decode(Metadata.self, from: ZitadelJSON.object(policy).data())
}
