import Foundation

/// Calls an API with a token. It sends the token to one origin only, follows no redirect
/// and adds the proof of a bound token.
public actor ZitadelAuthorizedClient: ZitadelHttpClient {
    private let source: any ZitadelTokenSource
    private let origin: String
    private let services: ZitadelServices
    private var nonce: String?

    public init(_ source: any ZitadelTokenSource, origin: String, services: ZitadelServices = ZitadelServices()) throws
    {
        guard let url = ZitadelURL(origin), url.isSecure, url.userInfo == nil else {
            throw ZitadelAuthError.config("origin")
        }
        self.source = source
        self.origin = url.origin
        self.services = services
    }

    public func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        guard let url = request.address, url.userInfo == nil, url.origin == origin else {
            throw ZitadelAuthError.config("origin")
        }
        let token = try await source.token()
        var response = try await once(request, token)
        // A server that asks for its nonce gets the request once more.
        if source.proof != nil, response.status == 401,
            response.headers.values("www-authenticate").contains(where: { $0.contains("use_dpop_nonce") }),
            response.headers["dpop-nonce"] != nil
        {
            response = try await once(request, token)
        }
        return response
    }

    private func once(_ request: ZitadelHttpRequest, _ token: ZitadelAccessToken) async throws -> ZitadelHttpResponse {
        var out = request
        if let proof = source.proof {
            out = try await proof.prove(request, token: token, nonce: nonce)
        } else {
            out.headers.set("authorization", "Bearer \(token.reveal())")
        }
        let response = try await services.send(out)
        if let found = response.headers["dpop-nonce"] { nonce = found }
        return response
    }
}
