import Foundation

public struct ZitadelLogoutStartOptions: Sendable {
    public var returnTo: String?
    public var revokeTokens: Bool
    public init(returnTo: String? = nil, revokeTokens: Bool = false) {
        self.returnTo = returnTo
        self.revokeTokens = revokeTokens
    }
}

public protocol ZitadelLogoutReceiver: Sendable {
    func receive(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse
}

public struct ZitadelLogoutTarget: Sendable {
    public var userId: ZitadelUserId?
    public var serverSessionId: ZitadelServerSessionId?
}

private let logoutEvent = "http://schemas.openid.net/event/backchannel-logout"
private let stateName = "zitadel-logout"

// A browser reads "//" and "/\" as the start of another site, so this is the last check
// before a value is redirected to.
private func localReturn(_ value: String?, _ redirectURL: String, _ fallback: String) -> String {
    let path = ZitadelReturnTo.resolve(value, redirectURL: redirectURL, fallback: fallback)
    return path.hasPrefix("/") && !path.hasPrefix("//") && !path.hasPrefix("/\\") ? path : fallback
}

public struct ZitadelLogoutParts: Sendable {
    public var config: ZitadelAuthConfig
    public var services: ZitadelServices
    public var metadata: ZitadelTokenClient.Metadata
    public var keys: @Sendable () async throws -> ZitadelKeySet
    public var algorithms: [any ZitadelAlgorithm]
    public var sessions: ZitadelSessions
    public var sealer: ZitadelSealer?
    public var tokenClient: ZitadelTokenClient
    public var index: (any ZitadelSessionIndex)?

    public init(
        config: ZitadelAuthConfig, services: ZitadelServices, metadata: @escaping ZitadelTokenClient.Metadata,
        keys: @escaping @Sendable () async throws -> ZitadelKeySet, sessions: ZitadelSessions,
        tokenClient: ZitadelTokenClient, sealer: ZitadelSealer? = nil, index: (any ZitadelSessionIndex)? = nil,
        algorithms: [any ZitadelAlgorithm] = ZitadelStandardAlgorithms.all
    ) {
        self.config = config
        self.services = services
        self.metadata = metadata
        self.keys = keys
        self.sessions = sessions
        self.tokenClient = tokenClient
        self.sealer = sealer
        self.index = index
        self.algorithms = algorithms
    }
}

private func noStore(_ status: Int) -> ZitadelHttpResponse {
    var headers = ZitadelHeaders()
    headers.set("cache-control", "no-store")
    return ZitadelHttpResponse(status: status, headers: headers)
}

private struct BackChannelReceiver: ZitadelLogoutReceiver {
    let parts: ZitadelLogoutParts
    let index: any ZitadelSessionIndex

    func receive(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse {
        guard request.method == "POST" else { return noStore(405) }
        do {
            let (target, mark, lifeSeconds) = try await read(request)
            if let id = target.serverSessionId {
                try await index.deleteByServerSession(id)
            } else if let id = target.userId {
                try await index.deleteByUser(id)
            }
            // Marked after the delete, so that a failed delete can be sent again.
            guard try await parts.services.cache.addIfAbsent(mark, lifeSeconds: lifeSeconds) else {
                throw ZitadelAuthError(.proofRepeated)
            }
            return noStore(200)
        } catch {
            // 400 tells the server that the message is wrong, 503 that it can try again.
            return noStore((error as? ZitadelAuthError)?.code.isTemporary == false ? 400 : 503)
        }
    }

    private func read(_ request: ZitadelHttpRequest) async throws -> (ZitadelLogoutTarget, String, Int) {
        let invalid = ZitadelAuthError(.tokenInvalid)
        let body = request.body
        // Anybody can call the back-channel address, so its body is limited.
        guard body.count <= 1024 * 1024,
            let token = ZitadelForm.decode(String(decoding: body, as: UTF8.self))
                .first(where: { $0.0 == "logout_token" })?.1, !token.isEmpty
        else { throw invalid }
        let metadata = try await parts.metadata()
        let keys = try await parts.keys()
        let claims = try await ZitadelJwt(
            algorithms: parts.algorithms, clock: parts.services.clock, leewaySeconds: parts.config.leewaySeconds
        ).verify(
            token, keys: { try await keys.keys($0) },
            expecting: ZitadelJwt.Expectation(
                issuer: metadata.issuer, audiences: [parts.config.clientId?.value ?? ""]))
        let sub = claims["sub"]?.string
        let sid = claims["sid"]?.string
        // The type is optional. ZITADEL v4 sends `JWT`, the standard says `logout+jwt`.
        guard hasTypeOrNone(token, ["logout+jwt", "jwt"]), claims["events"]?.object?[logoutEvent]?.object != nil,
            claims["nonce"] == nil,
            claims["iat"]?.number != nil,
            let jti = claims["jti"]?.string, sub != nil || sid != nil
        else { throw invalid }
        let mark = "zitadel:replay:logout:\(sha256URL(metadata.issuer + "\0" + jti))"
        let left =
            (claims["exp"]?.number ?? 0) - parts.services.clock.now().timeIntervalSince1970
            + Double(parts.config.leewaySeconds)
        if try await parts.services.cache.get(mark) != nil { throw ZitadelAuthError(.proofRepeated) }
        let target = ZitadelLogoutTarget(
            userId: try sub.map(ZitadelUserId.init), serverSessionId: try sid.map(ZitadelServerSessionId.init))
        return (target, mark, max(Int(min(left, 86_400 * 365).rounded(.up)), 1))
    }
}

/// RP-initiated and back-channel logout.
public struct ZitadelLogout: Sendable {
    private let parts: ZitadelLogoutParts

    public init(_ parts: ZitadelLogoutParts) { self.parts = parts }

    public func start(
        _ request: ZitadelHttpRequest, _ options: ZitadelLogoutStartOptions = ZitadelLogoutStartOptions()
    ) async throws -> ZitadelRedirect {
        parts.services.observe("logout.start")
        let config = parts.config
        let sessions = parts.sessions
        // The hosted session ends at ZITADEL, also when its check fails.
        if let hosted = sessions.hosted {
            let origin = config.redirectURL ?? "\(hosted.origin(request))/"
            return ZitadelRedirect(
                location: localReturn(options.returnTo, origin, config.defaultReturnTo),
                cookies: try await hosted.signOut(request))
        }
        let redirectURL = try redirectURL()
        let returnTo = localReturn(options.returnTo, redirectURL, config.defaultReturnTo)
        let session: ZitadelUserSession?
        do {
            session = try await sessions.load(request)
        } catch let error as ZitadelAuthError where error.code == .renewalRefused {
            session = nil
        }
        guard let session else { return ZitadelRedirect(location: returnTo) }
        if options.revokeTokens {
            for set in [session.tokens] + Array(session.resourceTokens.values) {
                // The local session ends also when the server refuses or cannot be reached.
                if let token = set.refreshToken { try? await parts.tokenClient.revoke(token) }
                try? await parts.tokenClient.revoke(set.accessToken)
            }
        }
        var cookies = try await sessions.end(session)
        // The cookies must be cleared also when the server cannot be asked.
        let endpoint = (try? await parts.metadata())?.endSessionEndpoint.flatMap(ZitadelURL.init)
        // A session without an ID token ends with `end`.
        guard let endpoint, let idToken = session.tokens.idToken else {
            return ZitadelRedirect(location: returnTo, cookies: cookies)
        }
        let secure = redirectURL.hasPrefix("https:")
        let state = randomValue(parts.services.random)
        cookies.append(
            setCookie(
                cookieName(stateName, secure: secure), try sealer().seal("logout", "\(state)\n\(returnTo)"),
                maxAge: 600, secure: secure))
        var values = [("id_token_hint", idToken.reveal())]
        if let clientId = config.clientId { values.insert(("client_id", clientId.value), at: 0) }
        // "logout/callback" beside the login callback.
        let base = ZitadelURL(redirectURL)
        let directory = base.map { String($0.path[...($0.path.lastIndex(of: "/") ?? $0.path.startIndex)]) } ?? "/"
        values.append(("post_logout_redirect_uri", "\(base?.origin ?? "")\(directory)logout/callback"))
        values.append(("state", state))
        return ZitadelRedirect(location: endpoint.addingQuery(values).description, cookies: cookies)
    }

    public func finish(_ request: ZitadelHttpRequest) async throws -> ZitadelRedirect {
        let redirectURL = try redirectURL()
        let secure = redirectURL.hasPrefix("https:")
        let name = cookieName(stateName, secure: secure)
        let sealer = try sealer()
        let fields = readCookies(request)[name].flatMap { sealer.open("logout", $0) }?
            .split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        guard let state = fields?.first, !state.isEmpty, let returned = request.address?.queryValue("state"),
            constantTimeEqual(returned, state)
        else { throw ZitadelAuthError(.callbackInvalid) }
        return ZitadelRedirect(
            location: localReturn(
                fields?.count ?? 0 > 1 ? fields![1] : "", redirectURL, parts.config.defaultReturnTo),
            cookies: [setCookie(name, "", maxAge: 0, secure: secure)])
    }

    public func backChannel() throws -> any ZitadelLogoutReceiver {
        guard let index = parts.index else { throw ZitadelAuthError.config("sessionSource") }
        return BackChannelReceiver(parts: parts, index: index)
    }

    private func sealer() throws -> ZitadelSealer {
        guard let sealer = parts.sealer else { throw ZitadelAuthError.config("secrets") }
        return sealer
    }

    private func redirectURL() throws -> String {
        guard let url = parts.config.redirectURL else { throw ZitadelAuthError.config("redirectUrl") }
        return url
    }
}
