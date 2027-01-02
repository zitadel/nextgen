import Foundation

/// Opens the session of every request.
public struct ZitadelSessionMiddleware: Sendable {
    private let sessions: ZitadelSessions
    private let dialect: (any ZitadelDialect)?
    private let owner: GuardOwner?

    public init(_ sessions: ZitadelSessions, dialect: (any ZitadelDialect)? = nil) {
        self.init(sessions, dialect: dialect, owner: nil)
    }

    init(_ sessions: ZitadelSessions, dialect: (any ZitadelDialect)?, owner: GuardOwner?) {
        self.sessions = sessions
        self.dialect = dialect
        self.owner = owner
    }

    public func handle(
        _ request: ZitadelHttpRequest,
        next: (ZitadelHttpRequest, ZitadelGuardContext) async throws -> ZitadelHttpResponse
    ) async rethrows -> ZitadelHttpResponse {
        let hosted = sessions.hosted != nil
        let state = ZitadelRequestState()
        // The routes of the hosted login handle their cookies themselves.
        if hosted, ownRoute(request.address?.path ?? "") {
            return try await next(request, ZitadelGuardContext(state: state))
        }
        if crossSite(request, sessions) != nil {
            return try await ZitadelApproved.$caller.withValue(nil) {
                try await next(request, ZitadelGuardContext(state: state))
            }
        }
        var session: ZitadelUserSession?
        do {
            session = try await state.open(sessions, request).session
        } catch {
            // A refused renewal means that the user is logged out. The handler decides.
            // A hosted session that could not be checked does not stop a public page.
            let code = (error as? ZitadelAuthError)?.code
            if !(hosted && code == .serverUnavailable), code != .renewalRefused {
                let refused = refusal(error)
                return ZitadelHttpResponse(status: refused.status, headers: refused.headers)
            }
        }
        var usable = true
        do {
            _ = try session?.accessToken()
        } catch {
            usable = false
            // In the minute after expiry another server can still be renewing.
            if (error as? ZitadelAuthError)?.code == .tryAgain {
                var headers = ZitadelHeaders()
                headers.set("retry-after", "5")
                return withSessionCookies(
                    ZitadelHttpResponse(status: 503, headers: headers), await state.cookies(request))
            }
        }
        // A guard decides about a session that names no caller.
        let principal = dialect.flatMap { dialect in
            usable ? session.flatMap { try? $0.principal(dialect) } : nil
        }
        let credentials = ZitadelApproval.credentials(of: request)
        let approved = ZitadelApproved.caller.flatMap { $0.credentials == credentials ? $0 : nil }
        if let earlier = approved?.proceed {
            var another = false
            if let first = earlier.principal {
                another =
                    principal.map { !sameCaller(first, $0) } ?? session.map { first.id != $0.userId } ?? false
            } else if let first = earlier.session {
                let found = principal?.id ?? session?.userId
                another = found.map { $0 != first.userId } ?? false
            }
            if another {
                let refused = ZitadelRefuse(status: 403, code: .permissionMissing)
                return withSessionCookies(refused.response, await state.cookies(request))
            }
        }
        let established =
            approved
            ?? session.map {
                ZitadelApproval(
                    proceed: ZitadelProceed(principal: principal, session: $0), owners: [], credentials: credentials)
            }
        let mine = owner.map { approved?.owners.contains(ObjectIdentifier($0)) == true } ?? false
        let shown = mine ? approved?.proceed : nil
        let context = ZitadelGuardContext(
            principal: principal ?? shown?.principal, session: session ?? shown?.session, state: state)
        let response = try await ZitadelApproved.$caller.withValue(established) {
            try await next(request, context)
        }
        return withSessionCookies(response, await state.cookies(request))
    }
}

private func ownRoute(_ path: String) -> Bool {
    path.hasPrefix("\(ZitadelHostedProxy.path)/") || path.hasPrefix(ZitadelHostedProxy.wellKnownPath)
        || path == "/auth/logout"
}

private func redirect(_ location: String, _ cookies: [String], _ status: Int) -> ZitadelHttpResponse {
    var headers = ZitadelHeaders()
    headers.set("location", location)
    headers.set("cache-control", "no-store")
    return withSessionCookies(ZitadelHttpResponse(status: status, headers: headers), cookies)
}

private let formLimit = 16 * 1024

// The fields of a small form body. A larger one counts as empty.
private func formFields(_ request: ZitadelHttpRequest) -> [(String, String)] {
    guard request.headers["content-type"]?.hasPrefix("application/x-www-form-urlencoded") == true,
        request.body.count <= formLimit
    else { return [] }
    return ZitadelForm.decode(String(decoding: request.body, as: UTF8.self))
}

func checkReceivers(_ receivers: [String: any ZitadelLogoutReceiver]) throws {
    for name in receivers.keys {
        guard !name.isEmpty, name.first != "/", !name.contains(where: { "{}?#".contains($0) }) else {
            throw ZitadelAuthError.config("logoutReceivers")
        }
    }
}

// A form of another site must not act for the user. Without a fixed address, the
// browser's own statement decides, else the host.
private func isCrossSite(_ request: ZitadelHttpRequest, _ redirectURL: String?, _ host: String?) -> Bool {
    let site = request.headers["sec-fetch-site"]
    if let site, site != "same-origin", site != "none" { return true }
    guard let origin = request.headers["origin"] else { return false }
    if let redirectURL { return origin != ZitadelURL(redirectURL)?.origin }
    return site == nil && ZitadelURL(origin)?.hostWithPort != host
}

/// The routes of the login and the logout.
public struct ZitadelRouteHandler: Sendable {
    private let redirectURL: String?
    private let login: ZitadelLogin?
    private let logout: ZitadelLogout
    private let receivers: [String: any ZitadelLogoutReceiver]
    private let proxy: ZitadelHostedProxy?
    private let hosted: ZitadelHostedSession?

    public init(
        redirectURL: String? = nil, login: ZitadelLogin? = nil, logout: ZitadelLogout,
        receivers: [String: any ZitadelLogoutReceiver] = [:], proxy: ZitadelHostedProxy? = nil,
        hosted: ZitadelHostedSession? = nil
    ) throws {
        try checkReceivers(receivers)
        guard proxy != nil || redirectURL != nil else { throw ZitadelAuthError.config("redirectUrl") }
        self.redirectURL = redirectURL
        self.login = login
        self.logout = logout
        self.receivers = receivers
        self.proxy = proxy
        self.hosted = hosted
    }

    // The routes of the hosted login have fixed paths.
    private var callback: String? { proxy != nil ? nil : redirectURL.flatMap(ZitadelURL.init)?.path }

    private var base: String {
        callback.map { String($0[...($0.lastIndex(of: "/") ?? $0.startIndex)]) } ?? "/auth/"
    }

    /// Whether a request for `path` belongs to these routes, so that an adapter passes it here.
    public func owns(_ path: String) -> Bool {
        if proxy != nil,
            path.hasPrefix("\(ZitadelHostedProxy.path)/") || path.hasPrefix(ZitadelHostedProxy.wellKnownPath)
        {
            return true
        }
        let names = ["login", "logout", "logout/callback"] + receivers.keys
        return path == callback || names.contains { path == base + $0 }
    }

    public func handle(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse {
        if let host = request.headers["host"], badHost(host) { return ZitadelHttpResponse(status: 400) }
        guard let url = request.address else { return ZitadelHttpResponse(status: 404) }
        let path = url.path
        func route(_ name: String, _ method: String) -> Bool { path == base + name && request.method == method }
        if let proxy,
            path.hasPrefix("\(ZitadelHostedProxy.path)/") || path.hasPrefix(ZitadelHostedProxy.wellKnownPath)
        {
            return await proxy.fetch(request)
        }
        do {
            // The logout callback can share the last segment, so it is matched first.
            if let login, path == callback, request.method == "GET", !route("logout/callback", "GET") {
                let result = try await login.finish(request)
                return redirect(result.returnTo, result.cookies, 303)
            }
            if let login, route("login", "GET") {
                var options = ZitadelLoginStartOptions(
                    returnTo: url.queryValue("return_to"), loginHint: url.queryValue("login_hint"))
                do {
                    options.team = try url.queryValue("team").flatMap { $0.isEmpty ? nil : try ZitadelTeamId($0) }
                    options.resources = try url.queryValue("resource").map { [try ZitadelResourceUrl($0)] } ?? []
                } catch {
                    // The browser sent it, so it is not a fault of the configuration.
                    var response = noStoreText(400, "config_invalid")
                    response.headers.set("cache-control", "no-store")
                    return response
                }
                let found = try await login.start(options, request: request)
                return redirect(found.location, found.cookies, 302)
            }
            if route("logout", "POST") {
                // A cross-site form must not log the user out.
                let host = hosted.flatMap { ZitadelURL($0.origin(request))?.hostWithPort } ?? url.hostWithPort
                if isCrossSite(request, redirectURL, host) { return ZitadelHttpResponse(status: 403) }
                let returnTo =
                    formFields(request).first { $0.0 == "return_to" }?.1 ?? url.queryValue("return_to")
                let found = try await logout.start(
                    request, ZitadelLogoutStartOptions(returnTo: returnTo, revokeTokens: true))
                return redirect(found.location, found.cookies, 303)
            }
            if proxy == nil, route("logout/callback", "GET") {
                let found = try await logout.finish(request)
                return redirect(found.location, found.cookies, 303)
            }
            for (name, receiver) in receivers where path == base + name {
                return await receiver.receive(request)
            }
            return ZitadelHttpResponse(status: 404)
        } catch {
            let code = (error as? ZitadelAuthError)?.code ?? .serverRefused
            return noStoreText(code.httpStatus, code.rawValue)
        }
    }

    private func noStoreText(_ status: Int, _ text: String) -> ZitadelHttpResponse {
        var headers = ZitadelHeaders()
        headers.set("cache-control", "no-store")
        return ZitadelHttpResponse(status: status, headers: headers, body: Data(text.utf8))
    }
}
