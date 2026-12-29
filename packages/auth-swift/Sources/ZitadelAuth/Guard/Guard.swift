import Foundation

/// What is known about one request. The guards and the middleware share it, so that a
/// session is opened once and a proof is checked once.
public actor ZitadelRequestState {
    private var opened: [UUID: ZitadelOpenedSession] = [:]
    private var undecided: [UUID: ZitadelAuthError] = [:]
    private var observer: (@Sendable (ZitadelEvent) -> Void)?

    public init() {}

    func observe(with observer: (@Sendable (ZitadelEvent) -> Void)?) { self.observer = observer }

    // Reports the outcome of a guard, as the event `guard.decide`.
    func record(_ result: ZitadelGuardResult) {
        guard let observer else { return }
        var attributes: [String: String] = [:]
        switch result {
        case .proceed: attributes["result"] = "proceed"
        case .redirect: attributes["result"] = "redirect"
        case .refuse(let refuse):
            attributes["result"] = "refuse"
            attributes["errorCode"] = refuse.code.rawValue
        }
        observer(ZitadelEvent("guard.decide", attributes))
    }

    public func open(_ sessions: ZitadelSessions, _ request: ZitadelHttpRequest) async throws -> ZitadelOpenedSession {
        // A request with a token is decided by the token alone, so no cookie is read or renewed.
        if carriesToken(request) { return ZitadelOpenedSession(session: nil) }
        if let found = opened[sessions.identity] { return found }
        if let failed = undecided[sessions.identity] { throw failed }
        do {
            let found = try await sessions.open(request)
            opened[sessions.identity] = found
            return found
        } catch let error as ZitadelAuthError where error.code == .serverUnavailable && sessions.hosted != nil {
            undecided[sessions.identity] = error
            throw error
        }
    }

    /// The cookies of the answer. A cookie only travels over https, except to the own machine.
    public func cookies(_ request: ZitadelHttpRequest) -> [String] {
        secured(request, opened.values.flatMap(\.cookies))
    }
}

/// The caller that was approved first, bound to the request, and the instances that approved it.
@_spi(ZitadelAdapters)
public struct ZitadelApproval: Sendable {
    let proceed: ZitadelProceed
    let owners: [ObjectIdentifier]
    let credentials: String

    static func credentials(of request: ZitadelHttpRequest) -> String {
        (["authorization", "cookie", "signature"].flatMap { request.headers.values($0) } + [request.method])
            .joined(separator: "\n")
    }
}

/// The approval that a guard around the current work gave.
@_spi(ZitadelAdapters)
public enum ZitadelApproved {
    /// Set while the handler of a guard runs.
    @TaskLocal public static var caller: ZitadelApproval?
}

public struct ZitadelProceed: Sendable {
    var owner: ObjectIdentifier?
    public var principal: ZitadelPrincipal?
    public var session: ZitadelUserSession?
    public var headers: ZitadelHeaders

    public init(
        principal: ZitadelPrincipal? = nil, session: ZitadelUserSession? = nil,
        headers: ZitadelHeaders = ZitadelHeaders()
    ) {
        self.principal = principal
        self.session = session
        self.headers = headers
    }
}

public struct ZitadelRefuse: Sendable {
    public var status: Int
    public var code: ZitadelErrorCode
    public var headers: ZitadelHeaders
    public var problem: ZitadelProblem?
    public var cause: (any Error)?

    public init(
        status: Int, code: ZitadelErrorCode, challenges: [ZitadelChallenge] = [],
        headers: ZitadelHeaders = ZitadelHeaders(), problemDetails: Bool = false, cause: (any Error)? = nil
    ) {
        var headers = headers
        for challenge in challenges { headers.add("www-authenticate", challenge.description) }
        self.status = status
        self.code = code
        self.headers = headers
        problem = problemDetails ? try? ZitadelProblem(title: code.rawValue, status: status) : nil
        self.cause = cause
    }

    public var response: ZitadelHttpResponse {
        problem?.response(headers: headers)
            ?? ZitadelHttpResponse(status: status < 400 ? 500 : status, headers: headers)
    }
}

public enum ZitadelGuardResult: Sendable {
    case proceed(ZitadelProceed)
    case redirect(ZitadelRedirect)
    case refuse(ZitadelRefuse)

    public var refusal: ZitadelRefuse? { if case .refuse(let refuse) = self { refuse } else { nil } }
}

public struct ZitadelGuardContext: Sendable {
    public var principal: ZitadelPrincipal?
    public var session: ZitadelUserSession?
    public var state: ZitadelRequestState
    // What the earlier guards of one `ZitadelAllGuards` found.
    var checked: Checked?

    public init(
        principal: ZitadelPrincipal? = nil, session: ZitadelUserSession? = nil,
        state: ZitadelRequestState = ZitadelRequestState()
    ) {
        self.principal = principal
        self.session = session
        self.state = state
    }
}

struct Checked: Sendable {
    var principal: ZitadelPrincipal
    var session: ZitadelUserSession?
    var passed: [(ObjectIdentifier, ZitadelProceed)]
    // The instance whose guard found the principal. Only its guards may reuse the record.
    var owner: ObjectIdentifier?
}

public protocol ZitadelGuardInterface: AnyObject, Sendable {
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult
}

extension ZitadelGuardInterface {
    public func decide(_ request: ZitadelHttpRequest) async -> ZitadelGuardResult {
        await decide(request, context: ZitadelGuardContext())
    }

    /// Runs `handler` only when the request may proceed.
    public func wrap(
        _ request: ZitadelHttpRequest,
        _ handler: (ZitadelHttpRequest, ZitadelGuardContext) async throws -> ZitadelHttpResponse
    ) async rethrows -> ZitadelHttpResponse {
        let state = ZitadelRequestState()
        let credentials = ZitadelApproval.credentials(of: request)
        let approved = ZitadelApproved.caller.flatMap { $0.credentials == credentials ? $0 : nil }
        var result = onCaller(
            approved?.proceed.principal, await decide(request, context: ZitadelGuardContext(state: state)))
        if let first = approved?.proceed, first.principal == nil, let user = first.session?.userId,
            case .proceed(let proceed) = result, let found = proceed.principal?.id, found != user
        {
            result = .refuse(ZitadelRefuse(status: 403, code: .permissionMissing))
        }
        await state.record(result)
        switch result {
        case .redirect(let redirect):
            let cookies = await state.cookies(request) + secured(request, redirect.cookies)
            return withSessionCookies(ZitadelHttpResponse.redirect(redirect.location), cookies)
        case .refuse(let refuse):
            return withSessionCookies(refuse.response, await state.cookies(request))
        case .proceed(let proceed):
            let owner = proceed.owner ?? guardOwner(self)
            let owners = (approved?.owners ?? []) + [owner].compactMap { $0 }
            let next =
                proceed.principal == nil && proceed.session == nil
                ? approved
                : ZitadelApproval(proceed: approved?.proceed ?? proceed, owners: owners, credentials: credentials)
            var response = try await ZitadelApproved.$caller.withValue(next) {
                try await handler(
                    request, ZitadelGuardContext(principal: proceed.principal, session: proceed.session, state: state))
            }
            response.headers.append(contentsOf: proceed.headers)
            return withSessionCookies(response, await state.cookies(request))
        }
    }
}

func refusal(_ error: any Error, problemDetails: Bool = false) -> ZitadelRefuse {
    let error = error as? ZitadelAuthError ?? ZitadelAuthError(.serverRefused, cause: error)
    if error.code.isTemporary {
        var headers = ZitadelHeaders()
        headers.set("retry-after", "5")
        return ZitadelRefuse(
            status: error.code.httpStatus == 429 ? 429 : 503, code: error.code, headers: headers,
            problemDetails: problemDetails, cause: error)
    }
    return ZitadelRefuse(
        status: error.code.httpStatus, code: error.code, problemDetails: problemDetails, cause: error)
}

func secured(_ request: ZitadelHttpRequest, _ cookies: [String]) -> [String] {
    if request.address?.isLoopback == true { return cookies }
    return cookies.map { cookie in
        cookie.split(separator: ";").contains { $0.trimmingCharacters(in: .whitespaces).lowercased() == "secure" }
            ? cookie : "\(cookie); Secure"
    }
}

func withSessionCookies(_ response: ZitadelHttpResponse, _ cookies: [String]) -> ZitadelHttpResponse {
    if cookies.isEmpty { return response }
    // A cookie that the handler wrote wins.
    func name(_ cookie: String) -> Substring { cookie.prefix { $0 != "=" } }
    let set = Set(response.headers.values("set-cookie").map(name))
    var out = response.adding(cookies: cookies.filter { !set.contains(name($0)) })
    out.headers.set("cache-control", "private, no-store")
    return out
}

/// A change from another site, which a session cookie must not allow.
func crossSite(_ request: ZitadelHttpRequest, _ sessions: ZitadelSessions, problemDetails: Bool = false)
    -> ZitadelRefuse?
{
    if ["GET", "HEAD", "OPTIONS"].contains(request.method) { return nil }
    let site = request.headers["sec-fetch-site"]
    let origin = request.headers["origin"]
    let host =
        sessions.hosted.flatMap { ZitadelURL($0.origin(request))?.hostWithPort } ?? request.address?.hostWithPort
    let own =
        if let site {
            site == "same-origin" || site == "none"
        } else {
            origin == nil || ZitadelURL(origin!)?.hostWithPort == host
        }
    return own ? nil : ZitadelRefuse(status: 403, code: .permissionMissing, problemDetails: problemDetails)
}

/// Whether the request names a `Bearer` or `DPoP` scheme, also when the token is empty or malformed.
func carriesToken(_ request: ZitadelHttpRequest) -> Bool {
    request.headers.values("authorization").contains { value in
        let scheme = value.split(whereSeparator: \.isWhitespace).first?.lowercased()
        return scheme == "bearer" || scheme == "dpop"
    }
}

/// The bearer token of the request, or `nil` when none was sent.
public func bearerToken(_ request: ZitadelHttpRequest) throws -> ZitadelAccessToken? {
    let invalid = ZitadelAuthError(.tokenInvalid, serverError: "invalid_request")
    if request.address?.queryValue("access_token") != nil { throw invalid }
    guard let header = request.headers["authorization"] else { return nil }
    let parts = header.split(separator: " ", omittingEmptySubsequences: true)
    guard header.split(separator: " ", omittingEmptySubsequences: false).first?.lowercased() == "bearer" else {
        return nil
    }
    let allowed = "._~+/=-"
    guard parts.count == 2,
        parts[1].unicodeScalars.allSatisfy({
            $0.isASCII
                && ($0.properties.isAlphabetic || ("0"..."9").contains($0) || allowed.unicodeScalars.contains($0))
        })
    else { throw invalid }
    return try ZitadelAccessToken(String(parts[1]))
}
