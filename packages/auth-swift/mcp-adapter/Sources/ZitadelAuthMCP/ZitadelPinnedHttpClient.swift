import AsyncHTTPClient
import Foundation
import NIOCore
import NIOHTTP1
import ZitadelAuth

/// An HTTP client that connects to `pinnedAddress` while TLS still checks the name of the
/// URL. `ZitadelMcpClient` needs it. It never follows a redirect.
public struct ZitadelPinnedHttpClient: ZitadelHttpClient {
    private let responseLimit: Int

    public init(responseLimit: Int = 8 * 1024 * 1024) { self.responseLimit = responseLimit }

    public func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        var configuration = HTTPClient.Configuration()
        configuration.redirectConfiguration = .disallow
        if let address = request.pinnedAddress, let host = request.address?.host {
            configuration.dnsOverride = [host: address]
        }
        // One client for each call, so that no connection outlives its address check.
        let client = HTTPClient(eventLoopGroupProvider: .singleton, configuration: configuration)
        let seconds = request.timeout.rounded(.up)
        do {
            var wire = HTTPClientRequest(url: request.url)
            wire.method = HTTPMethod(rawValue: request.method)
            for (name, value) in request.headers { wire.headers.add(name: name, value: value) }
            if !request.body.isEmpty { wire.body = .bytes(ByteBuffer(bytes: request.body)) }
            let answer = try await exchange(client, wire, seconds: seconds)
            try await client.shutdown()
            return answer
        } catch {
            try? await client.shutdown()
            throw error
        }
    }

    // The timeout of `execute` ends at the head of the answer, so one deadline covers the
    // body too.
    private func exchange(_ client: HTTPClient, _ wire: HTTPClientRequest, seconds: Double) async throws
        -> ZitadelHttpResponse
    {
        try await withThrowingTaskGroup(of: ZitadelHttpResponse.self) { group in
            group.addTask {
                let response = try await client.execute(wire, timeout: .seconds(Int64(seconds)))
                var headers = ZitadelHeaders()
                for (name, value) in response.headers { headers.add(name, value) }
                let body = try await response.body.collect(upTo: responseLimit)
                return ZitadelHttpResponse(
                    status: Int(response.status.code), headers: headers, body: Data(body.readableBytesView))
            }
            group.addTask {
                try await Task.sleep(for: .seconds(seconds))
                throw HTTPClientError.deadlineExceeded
            }
            defer { group.cancelAll() }
            return try await group.next()!
        }
    }
}
