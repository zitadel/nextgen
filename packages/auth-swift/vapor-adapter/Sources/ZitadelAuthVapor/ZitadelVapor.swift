import Foundation
import Vapor
import ZitadelAuth

private func zitadelRequest(_ request: Request, bodyLimit: Int) async throws -> ZitadelHttpRequest {
    let host = request.headers.first(name: .host) ?? "localhost"
    // A `Host` with a path, a query or a user in it would change the checked path.
    guard !host.contains(where: { $0.isWhitespace || "/?#\\@".contains($0) }) else { throw Abort(.badRequest) }
    var headers = ZitadelHeaders()
    for (name, value) in request.headers { headers.add(name, value) }
    headers.set("host", host)
    let body = try await request.body.collect(max: bodyLimit).get()
    let scheme = request.application.http.server.configuration.tlsConfiguration == nil ? "http" : "https"
    return ZitadelHttpRequest(
        method: request.method.rawValue, url: "\(scheme)://\(host)\(request.url.string)", headers: headers,
        body: body.map { Data($0.readableBytesView) } ?? Data(), peerAddress: peer(request))
}

// `remoteAddress` is the socket: `peerAddress` of Vapor believes forwarded headers.
private func peer(_ request: Request) -> String? {
    guard let address = request.remoteAddress?.ipAddress else { return nil }
    // A dual-stack listener names an IPv4 peer in its IPv6 form.
    return address.hasPrefix("::ffff:") && address.contains(".") ? String(address.dropFirst(7)) : address
}

private func vaporResponse(_ response: ZitadelHttpResponse) -> Response {
    var headers = HTTPHeaders()
    for (name, value) in response.headers { headers.add(name: name, value: value) }
    return Response(
        status: HTTPStatus(statusCode: response.status), headers: headers,
        body: .init(data: response.body))
}

private func collected(_ request: Request, _ next: any AsyncResponder) async throws -> ZitadelHttpResponse {
    let answer = try await next.respond(to: request)
    var headers = ZitadelHeaders()
    for (name, value) in answer.headers { headers.add(name, value) }
    let body = try await answer.body.collect(on: request.eventLoop).get()
    return ZitadelHttpResponse(
        status: Int(answer.status.code), headers: headers,
        body: body.map { Data($0.readableBytesView) } ?? Data())
}

/// Serves the login, logout and proxy routes of ZITADEL, and passes other requests on.
public struct ZitadelVaporMiddleware: AsyncMiddleware {
    private let auth: ZitadelAuth
    private let bodyLimit: Int

    public init(_ auth: ZitadelAuth, bodyLimit: Int = 1024 * 1024) {
        self.auth = auth
        self.bodyLimit = bodyLimit
    }

    public func respond(to request: Request, chainingTo next: any AsyncResponder) async throws -> Response {
        let found = try await zitadelRequest(request, bodyLimit: bodyLimit)
        let response = try await auth.middleware().handle(found) { _, _ in try await collected(request, next) }
        return vaporResponse(response)
    }
}

/// Protects a route with a guard of ZITADEL.
public struct ZitadelVaporGuard: AsyncMiddleware {
    private let guardian: any ZitadelGuardInterface

    public init(_ guardian: any ZitadelGuardInterface) { self.guardian = guardian }

    public func respond(to request: Request, chainingTo next: any AsyncResponder) async throws -> Response {
        let found = try await zitadelRequest(request, bodyLimit: 1024 * 1024)
        let response = try await guardian.wrap(found) { _, _ in try await collected(request, next) }
        return vaporResponse(response)
    }
}
