import Foundation

private let maxBody = 1 << 20
private let serverCookie = "zitadel_session"

private let dropped = [
    "proxy-authorization", "accept-encoding", "cookie", "forwarded", "host", "connection", "content-length",
    "keep-alive", "transfer-encoding", "te", "upgrade",
]

private func bare(_ name: String) -> String { name.hasPrefix("__Host-") ? String(name.dropFirst(7)) : name }

private func isSessionCookie(_ name: String) -> Bool {
    bare(name) == serverCookie || bare(name).hasPrefix("\(serverCookie)_")
}

private func cookieNameOf(_ cookie: String) -> String {
    String(cookie.prefix { $0 != "=" }).trimmingCharacters(in: .whitespaces)
}

// A location of ZITADEL becomes a path of the application.
private func movedLocation(_ value: String, _ request: ZitadelURL) -> String? {
    guard !value.isEmpty, !value.unicodeScalars.contains(where: { $0 == "\\" || $0 == "\r" || $0 == "\n" }) else {
        return nil
    }
    let lower = value.lowercased()
    let absolute = lower.hasPrefix("http:") || lower.hasPrefix("https:")
    if !absolute, let colon = lower.firstIndex(of: ":") {
        let scheme = lower[..<colon]
        if scheme.first?.isLetter == true,
            scheme.allSatisfy({ $0.isLetter || $0.isNumber || "+.-".contains($0) })
        {
            return nil
        }
    }
    let resolved: String
    if absolute {
        resolved = value
    } else if value.hasPrefix("//") {
        resolved = "\(request.scheme):\(value)"
    } else if value.hasPrefix("/") {
        resolved = request.origin + value
    } else if value.hasPrefix("?") || value.hasPrefix("#") {
        resolved = request.origin + request.path + value
    } else {
        let directory = request.path[...(request.path.lastIndex(of: "/") ?? request.path.startIndex)]
        resolved = request.origin + directory + value
    }
    guard let target = ZitadelURL(resolved) else { return nil }
    let path = String(target.path.drop { $0 == "/" })
    let local = ZitadelReturnTo.resolve(
        "/" + path, redirectURL: request.origin + "/", fallback: "/")
    let query = target.query.map { "?\($0)" } ?? ""
    let fragment = target.fragment.map { "#\($0)" } ?? ""
    return local + query + fragment
}

/// The headers that go to ZITADEL and those that come back.
public struct ZitadelProxyHeaders: Sendable {
    public let appCookie: String
    /// The origin of the application.
    public let app: String
    private let loginPath: String?
    private let peer: String?
    private let trusted: Bool
    private let sharedCookie: String?

    public init(
        appCookie: String, app: String, loginPath: String? = nil, peer: String? = nil, trusted: Bool = false,
        sharedCookie: String? = nil
    ) {
        self.appCookie = appCookie
        self.app = app
        self.loginPath = loginPath
        self.peer = peer
        self.trusted = trusted
        self.sharedCookie = sharedCookie
    }

    public func request(_ incoming: ZitadelHeaders) -> ZitadelHeaders {
        var out = incoming
        let hops = (incoming["connection"] ?? "").split(separator: ",").map {
            $0.trimmingCharacters(in: .whitespaces)
        }
        for name in dropped + hops { out.remove(name) }
        for (name, _) in incoming {
            let lower = name.lowercased()
            if (lower.hasPrefix("x-zitadel-") && lower != "x-zitadel-csrf") || lower.hasPrefix("x-forwarded-") {
                out.remove(name)
            }
        }
        var cookies: [String] = []
        var own = sharedCookie
        for part in (incoming.values("cookie").joined(separator: ";")).split(separator: ";") {
            guard let at = part.firstIndex(of: "="), at != part.startIndex else { continue }
            let name = part[..<at].trimmingCharacters(in: .whitespaces)
            let value = part[part.index(after: at)...].trimmingCharacters(in: .whitespaces)
            if name == appCookie {
                own = value
                // Only the cookies of ZITADEL go up: those of the application stay with it.
            } else if bare(name).hasPrefix("_z") {
                cookies.append("\(name)=\(value)")
            }
        }
        if let own, !own.isEmpty { cookies.append("__Host-\(serverCookie)=\(own)") }
        if !cookies.isEmpty { out.set("cookie", cookies.joined(separator: "; ")) }
        let url = ZitadelURL(app)
        out.set("x-forwarded-prefix", ZitadelHostedProxy.path)
        out.set("x-forwarded-host", url?.hostWithPort ?? "")
        out.set("x-forwarded-proto", url?.scheme ?? "https")
        if let loginPath, !loginPath.isEmpty {
            // The server accepts a path only, without a query.
            out.set("x-zitadel-login-path", String(loginPath.prefix { $0 != "?" && $0 != "#" }))
        }
        let chain = [trusted ? incoming["x-forwarded-for"] : nil, peer].compactMap { $0 }.filter { !$0.isEmpty }
        if !chain.isEmpty { out.set("x-forwarded-for", chain.joined(separator: ", ")) }
        return out
    }

    public func response(_ incoming: ZitadelHeaders, request: ZitadelURL) -> ZitadelHeaders {
        var out = incoming
        for name in ["set-cookie", "content-encoding", "content-length", "location"] { out.remove(name) }
        for cookie in incoming.values("set-cookie") {
            let parts = cookie.split(separator: ";", omittingEmptySubsequences: false).map {
                $0.trimmingCharacters(in: .whitespaces)
            }
            let pair = parts.first ?? ""
            let name = cookieNameOf(pair)
            if bare(name) == serverCookie {
                let kept = parts.dropFirst().filter {
                    !["path", "domain", "httponly", "samesite", "secure"].contains(cookieNameOf($0).lowercased())
                }
                let secure = appCookie.hasPrefix("__Host-") ? ["Secure"] : []
                let value = pair.firstIndex(of: "=").map { String(pair[pair.index(after: $0)...]) } ?? ""
                out.add(
                    "set-cookie",
                    (["\(appCookie)=\(value)", "Path=/"] + kept + ["HttpOnly", "SameSite=Lax"] + secure)
                        .joined(separator: "; "))
                out.set("cache-control", "private, no-store")
            } else if !isSessionCookie(name) {
                out.add("set-cookie", cookie)
            }
        }
        if let kept = incoming["location"].flatMap({ movedLocation($0, request) }) { out.set("location", kept) }
        return out
    }
}

private func jsonAnswer(_ status: Int, _ type: String, _ body: ZitadelJSON) -> ZitadelHttpResponse {
    var headers = ZitadelHeaders()
    headers.set("content-type", type)
    headers.set("cache-control", "no-store")
    return ZitadelHttpResponse(status: status, headers: headers, body: Data(body.text().utf8))
}

/// Serves the API of the own ZITADEL project under the address of the application.
public struct ZitadelHostedProxy: Sendable {
    public static let path = "/__nextgen"
    public static let wellKnownPath = "/.well-known/oauth-authorization-server/__nextgen/oauth/"

    public enum Route: Equatable, Sendable {
        case forward(String)
        /// A path that names another issuer.
        case foreign
        case refused
    }

    private let hosted: ZitadelHostedSession
    private let server: String
    private let app: String?
    private let loginPath: String
    private let clientAddress: (@Sendable (ZitadelHttpRequest) -> String?)?

    public init(
        hosted: ZitadelHostedSession, server: String, app: String? = nil, loginPath: String = "/login",
        clientAddress: (@Sendable (ZitadelHttpRequest) -> String?)? = nil
    ) throws {
        guard let url = ZitadelURL(server), url.scheme == "https" || url.scheme == "http" else {
            throw ZitadelAuthError.config("issuer")
        }
        if let app, ZitadelURL(app)?.host.isEmpty != false { throw ZitadelAuthError.config("redirectUrl") }
        self.hosted = hosted
        self.server = server.hasSuffix("/") ? String(server.dropLast()) : server
        self.app = app.flatMap(ZitadelURL.init)?.origin
        self.loginPath = loginPath
        self.clientAddress = clientAddress
    }

    public func fetch(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse {
        guard let url = request.address else { return ZitadelHttpResponse(status: 404) }
        let found: String
        switch route(url.path) {
        case .foreign:
            // The answer of the server for an issuer that it does not serve.
            return jsonAnswer(
                404, "application/json",
                ["error": "invalid_request", "error_description": "no authorization server at this issuer"])
        case .refused: return ZitadelHttpResponse(status: 404)
        case .forward(let path): found = path
        }
        let jar = readCookies(request)
        let (own, shared) = hosted.cookies(request)
        let theirs = jar[shared]
        let probes = request.method == "GET" && jar[own] == nil && isSession(found, "/sessions/me")
        let app = self.app ?? hosted.origin(request)
        let headers = ZitadelProxyHeaders(
            appCookie: own, app: app, loginPath: loginPath, peer: clientAddress?(request) ?? request.peerAddress,
            trusted: hosted.trustsForwardedHeaders, sharedCookie: probes ? theirs : nil)
        var sent = headers.request(request.headers)
        // Only the exchange of a login that the application itself makes carries the
        // secret of the project.
        if sent["authorization"] == nil, needsSecret(request, found, app) {
            sent.set("authorization", "Bearer \(hosted.projectSecret.reveal())")
        }
        if request.body.count > maxBody { return ZitadelHttpResponse(status: 413) }
        var escaped = ""
        for byte in found.utf8 {
            escaped +=
                Base64URL.isAlphabet(byte) || "!$&'()*+,;=:@/.~".utf8.contains(byte)
                ? String(Unicode.Scalar(byte)) : ZitadelForm.percent(byte)
        }
        let query = url.query.map { "?\($0)" } ?? ""
        do {
            let response = try await hosted.http.send(
                ZitadelHttpRequest(
                    method: request.method, url: server + escaped + query, headers: sent, body: request.body,
                    timeout: hosted.timeout))
            if probes && response.body.count > maxBody { return ZitadelHttpResponse(status: 502) }
            return await answer(request, url, found, response, headers, probed: probes && !(theirs ?? "").isEmpty)
        } catch {
            return jsonAnswer(
                502, "application/problem+json",
                ["title": "ZITADEL is not reachable", "status": ZitadelJSON(502)])
        }
    }

    // Keeps the cookie of the server and the one of the application in step: a session
    // that only the server's cookie holds is copied when it is used, and retired when
    // the application signs in or out.
    private func answer(
        _ request: ZitadelHttpRequest, _ url: ZitadelURL, _ path: String, _ response: ZitadelHttpResponse,
        _ headers: ZitadelProxyHeaders, probed: Bool
    ) async -> ZitadelHttpResponse {
        let signedIn = response.headers.values("set-cookie").contains { bare(cookieNameOf($0)) == serverCookie }
        var out = headers.response(response.headers, request: url)
        let shared = hosted.cookies(request).shared
        func add(_ cookie: String) {
            out.add("set-cookie", cookie)
            out.set("cache-control", "private, no-store")
        }
        if let token = readCookies(request)[shared], !token.isEmpty {
            let signsOut = request.method == "DELETE" && isSession(path, "/sessions/me")
            let signsIn =
                request.method == "POST" && isSession(path, "/sessions/exchange") && response.status < 300 && signedIn
            if signsOut || signsIn {
                if await hosted.retire(token, signOut: signsOut) {
                    add(hosted.cookie(request, shared, "", maxAge: 0))
                }
            } else if probed, response.status == 200, !signedIn,
                let copied = await hosted.copy(request, token, status: response.status, body: response.text)
            {
                add(copied)
            }
        }
        return ZitadelHttpResponse(status: response.status, headers: out, body: response.body)
    }

    // Whether a path names an operation on the sessions of the project, with or
    // without the API prefix.
    private func isSession(_ path: String, _ operation: String) -> Bool {
        let short = path.hasPrefix("/api/v1") ? String(path.dropFirst(7)) : path
        return short == "/projects/\(hosted.projectId)\(operation)"
    }

    private func needsSecret(_ request: ZitadelHttpRequest, _ path: String, _ app: String) -> Bool {
        guard request.method == "POST", isSession(path, "/sessions/exchange") else { return false }
        if let site = request.headers["sec-fetch-site"] { return site == "same-origin" }
        guard let origin = request.headers["origin"] else { return true }
        return ZitadelURL(origin)?.hostWithPort.lowercased() == ZitadelURL(app)?.hostWithPort
    }

    // The path at ZITADEL, for the API, the login providers and the OAuth issuer of the
    // own project. `raw` is the path as sent.
    public func route(_ raw: String) -> Route {
        guard let path = raw.removingPercentEncoding else { return .refused }
        let segments = path.split(separator: "/", omittingEmptySubsequences: false)
        let clean =
            !raw.lowercased().contains("%2f") && !path.contains("//") && !path.unicodeScalars.contains("\\")
            && !segments.contains { $0 == "." || $0 == ".." }
        let own = "/oauth/\(hosted.projectId)"
        if path.hasPrefix(Self.wellKnownPath) {
            return clean && path.dropFirst(Self.wellKnownPath.count) == hosted.projectId.value
                ? .forward("/.well-known/oauth-authorization-server\(own)") : .foreign
        }
        guard path.hasPrefix("\(Self.path)/") else { return .refused }
        let rest = String(path.dropFirst(Self.path.count))
        // An escaped form of oauth or .well-known cannot be shown to be the issuer.
        let head = String(raw.dropFirst(Self.path.count + 1).prefix { $0 != "/" })
        if let read = head.removingPercentEncoding, read != head,
            ["oauth", ".well-known"].contains(read.lowercased())
        {
            return .foreign
        }
        var issuer = rest
        for name in ["/.well-known/oauth-authorization-server", "/.well-known/openid-configuration"]
        where issuer.hasPrefix(name) {
            issuer = String(issuer.dropFirst(name.count))
        }
        if issuer == "/oauth" || issuer.hasPrefix("/oauth/") {
            return clean && (issuer == own || issuer.hasPrefix("\(own)/")) ? .forward(rest) : .foreign
        }
        return clean && (rest.hasPrefix("/api/v1/") || rest.hasPrefix("/idp/")) ? .forward(rest) : .refused
    }
}
