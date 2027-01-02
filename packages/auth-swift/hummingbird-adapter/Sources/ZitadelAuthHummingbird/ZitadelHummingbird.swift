import Foundation
import HTTPTypes
import Hummingbird
import NIOCore
import ZitadelAuth

// Only a context that is a `RemoteAddressRequestContext` knows the peer.
private func peer(_ context: some RequestContext) -> String? {
    guard let address = (context as? any RemoteAddressRequestContext)?.remoteAddress?.ipAddress else { return nil }
    // A dual-stack listener names an IPv4 peer in its IPv6 form.
    return address.hasPrefix("::ffff:") && address.contains(".") ? String(address.dropFirst(7)) : address
}

private func zitadelRequest(_ request: Request, bodyLimit: Int) async throws -> ZitadelHttpRequest {
    let authority = request.head.authority ?? "localhost"
    // A `Host` with a path, a query or a user in it would change the checked path.
    guard !authority.contains(where: { $0.isWhitespace || "/?#\\@".contains($0) }) else {
        throw HTTPError(.badRequest)
    }
    var headers = ZitadelHeaders()
    for field in request.headers { headers.add(field.name.rawName, field.value) }
    headers.set("host", authority)
    var copy = request
    let body = try await copy.collectBody(upTo: bodyLimit)
    return ZitadelHttpRequest(
        method: request.method.rawValue,
        url: "\(request.head.scheme ?? "http")://\(authority)\(request.head.path ?? "/")", headers: headers,
        body: Data(body.readableBytesView))
}

private func hummingbirdResponse(_ response: ZitadelHttpResponse) -> Response {
    var headers = HTTPFields()
    for (name, value) in response.headers {
        if let field = HTTPField.Name(name) { headers.append(HTTPField(name: field, value: value)) }
    }
    return Response(
        status: .init(code: response.status), headers: headers,
        body: .init(byteBuffer: ByteBuffer(bytes: response.body)))
}

/// Serves the login, logout and proxy routes of ZITADEL, and passes other requests on.
///
/// The proxy tells ZITADEL the peer address only when the context is a `RemoteAddressRequestContext`.
public struct ZitadelHummingbirdMiddleware<Context: RequestContext>: RouterMiddleware {
    private let routes: ZitadelRouteHandler
    private let bodyLimit: Int

    public init(_ auth: ZitadelAuth, bodyLimit: Int = 1024 * 1024) throws {
        routes = try auth.routes()
        self.bodyLimit = bodyLimit
    }

    public func handle(
        _ input: Request, context: Context, next: (Request, Context) async throws -> Response
    ) async throws -> Response {
        guard routes.owns(input.uri.path) else { return try await next(input, context) }
        var found = try await zitadelRequest(input, bodyLimit: bodyLimit)
        found.peerAddress = peer(context)
        return hummingbirdResponse(await routes.handle(found))
    }
}

private func collected(_ answer: Response) async throws -> ZitadelHttpResponse {
    let writer = Collected()
    try await answer.body.write(writer)
    var headers = ZitadelHeaders()
    for field in answer.headers { headers.add(field.name.rawName, field.value) }
    return ZitadelHttpResponse(status: answer.status.code, headers: headers, body: writer.data)
}

private final class Collected: ResponseBodyWriter, @unchecked Sendable {
    var data = Data()
    func write(_ buffer: ByteBuffer) async throws { data.append(contentsOf: buffer.readableBytesView) }
    consuming func finish(_ trailingHeaders: HTTPFields?) async throws {}
}

private func failure(_ error: any HTTPResponseError) -> ZitadelHttpResponse {
    ZitadelHttpResponse(
        status: error.status.code, headers: ZitadelHeaders(), body: Data(error.status.reasonPhrase.utf8))
}

/// Protects a route with a guard of ZITADEL.
public struct ZitadelHummingbirdGuard<Context: RequestContext>: RouterMiddleware {
    private let guardian: any ZitadelGuardInterface

    public init(_ guardian: any ZitadelGuardInterface) { self.guardian = guardian }

    public func handle(
        _ input: Request, context: Context, next: (Request, Context) async throws -> Response
    ) async throws -> Response {
        var request = input
        _ = try await request.collectBody(upTo: 1024 * 1024)
        let collectedRequest = request
        return try await protect(collectedRequest) { _ in try await next(collectedRequest, context) }
    }

    /// Runs `handler` only when the request may proceed, and tells it who calls.
    public func protect(_ request: Request, _ handler: (ZitadelGuardContext) async throws -> Response) async throws
        -> Response
    {
        let found = try await zitadelRequest(request, bodyLimit: 1024 * 1024)
        let response = try await guardian.wrap(found) { _, caller in
            do {
                return try await collected(handler(caller))
            } catch let error as any HTTPResponseError {
                return failure(error)
            }
        }
        return hummingbirdResponse(response)
    }
}
