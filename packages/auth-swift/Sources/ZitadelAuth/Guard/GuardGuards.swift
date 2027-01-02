import Foundation

/// Identifies the guards built from one set of parts, which is one instance of the library.
final class GuardOwner: Sendable {}

public struct ZitadelGuardParts: Sendable {
    let owner = GuardOwner()
    public var sessions: ZitadelSessions?
    public var dialect: any ZitadelDialect
    public var login: ZitadelLogin?
    public var verifier: any ZitadelTokenVerifier
    public var permissions: ZitadelPermissions
    public var clock: any ZitadelClock
    public var leewaySeconds: Int
    public var mfaAcrValues: [String]
    public var loginPath: String?
    public var signIn: ZitadelSignInOptions
    public var observer: (@Sendable (ZitadelEvent) -> Void)?

    public init(
        sessions: ZitadelSessions? = nil, dialect: any ZitadelDialect, login: ZitadelLogin? = nil,
        verifier: any ZitadelTokenVerifier, permissions: ZitadelPermissions = ZitadelPermissions(),
        clock: any ZitadelClock = ZitadelSystemClock(), leewaySeconds: Int = 60, mfaAcrValues: [String] = ["mfa"],
        loginPath: String? = nil, signIn: ZitadelSignInOptions = ZitadelSignInOptions(),
        observer: (@Sendable (ZitadelEvent) -> Void)? = nil
    ) {
        self.sessions = sessions
        self.dialect = dialect
        self.login = login
        self.verifier = verifier
        self.permissions = permissions
        self.clock = clock
        self.leewaySeconds = leewaySeconds
        self.mfaAcrValues = mfaAcrValues
        self.loginPath = loginPath
        self.signIn = signIn
        self.observer = observer
    }
}

// A browser page load: a GET or HEAD without an Authorization header that accepts text/html.
// A `*/*` accept does not count.
private func isBrowserPage(_ request: ZitadelHttpRequest) -> Bool {
    guard request.method == "GET" || request.method == "HEAD", !request.headers.contains("authorization") else {
        return false
    }
    return request.headers.values("accept").contains { list in
        list.split(separator: ",").contains { range in
            let media = range.prefix { $0 != ";" }
            return String(media).trimmingCharacters(in: .whitespaces).lowercased() == "text/html"
        }
    }
}

// The refusal of a caller that the login guard cannot send to the login page.
private func unauthenticated() -> ZitadelRefuse {
    ZitadelRefuse(
        status: 401, code: .loginRequired,
        challenges: bindingChallenges(ZitadelChallenge(), scheme: "", checkers: []))
}

private func samePath(_ one: String, _ other: String) -> Bool {
    func trimmed(_ path: String) -> Substring {
        var out = path[...]
        while out.hasSuffix("/") { out = out.dropLast() }
        return out
    }
    return trimmed(one) == trimmed(other)
}

private func loop(_ field: String) -> ZitadelGuardResult {
    .refuse(ZitadelRefuse(status: 500, code: .configInvalid, cause: ZitadelAuthError.config(field)))
}

private func gone(_ error: any Error) -> Bool {
    let code = (error as? ZitadelAuthError)?.code
    return code == .loginRequired || code == .renewalRefused
}

private func denied(_ code: ZitadelErrorCode = .permissionMissing) -> ZitadelGuardResult {
    .refuse(ZitadelRefuse(status: 403, code: code))
}

// The guard that finds the caller for this one.
private protocol WrappingGuard: ZitadelGuardInterface { var inner: any ZitadelGuardInterface { get } }

private func authenticating(_ found: any ZitadelGuardInterface) -> ObjectIdentifier {
    (found as? any WrappingGuard).map { authenticating($0.inner) } ?? ObjectIdentifier(found)
}

// The instance whose guard is `found`, or nil for a guard of another kind.
func guardOwner(_ found: any ZitadelGuardInterface) -> ObjectIdentifier? {
    if let wrapping = found as? any WrappingGuard { return guardOwner(wrapping.inner) }
    if let login = found as? ZitadelLoginGuard { return login.owner }
    if let signedOut = found as? ZitadelSignedOutGuard { return signedOut.owner }
    if let reject = found as? ZitadelRejectGuard { return reject.owner }
    if let resource = found as? ZitadelProtectedResource { return resource.owner.map(ObjectIdentifier.init) }
    return nil
}

/// Whether every check of one caller gives the same answer for the other.
func sameCaller(_ one: ZitadelPrincipal, _ other: ZitadelPrincipal) -> Bool {
    one.kind == other.kind && one.id == other.id && one.team == other.team && one.clientId == other.clientId
        && one.scopes == other.scopes && one.acr == other.acr && one.amr == other.amr
        && one.authTime == other.authTime && one.actor == other.actor && one.claims == other.claims
        && (one.team == nil || one.roles(in: one.team) == other.roles(in: one.team))
}

/// A guard that found another caller than the chain returns refuses the chain.
func onCaller(_ principal: ZitadelPrincipal?, _ result: ZitadelGuardResult) -> ZitadelGuardResult {
    guard let principal, case .proceed(let proceed) = result, let found = proceed.principal,
        !sameCaller(principal, found)
    else { return result }
    return denied()
}

private func current(
    _ first: any ZitadelGuardInterface, _ request: ZitadelHttpRequest, _ context: ZitadelGuardContext
) async -> ZitadelGuardResult {
    onCaller(context.checked?.principal, await find(first, request, context))
}

// Inside `ZitadelAllGuards` a guard that already passed does not run again, because a
// proof works once. A caller found by another instance is never reused.
private func find(
    _ first: any ZitadelGuardInterface, _ request: ZitadelHttpRequest, _ context: ZitadelGuardContext
) async -> ZitadelGuardResult {
    if let checked = context.checked {
        if let passed = checked.passed.first(where: { $0.0 == ObjectIdentifier(first) }) {
            return .proceed(passed.1)
        }
        if let mine = guardOwner(first), checked.owner == mine {
            // A login guard only reads the session, which an earlier one did.
            if first is ZitadelLoginGuard, checked.principal.kind == .user {
                return .proceed(ZitadelProceed(principal: checked.principal, session: checked.session))
            }
            if let reject = first as? ZitadelRejectGuard, reject.repeats(checked.session) {
                return await reject.again(request, checked.principal, checked.session)
            }
        }
    }
    return await first.decide(request, context: context)
}

public final class ZitadelLoginGuard: ZitadelGuardInterface {
    private let parts: ZitadelGuardParts
    var owner: ObjectIdentifier { ObjectIdentifier(parts.owner) }

    public init(_ parts: ZitadelGuardParts, signIn: ZitadelSignInOptions? = nil) {
        var parts = parts
        if let signIn { parts.signIn = signIn }
        self.parts = parts
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        await context.state.observe(with: parts.observer)
        do {
            guard let sessions = parts.sessions, let session = try await context.state.open(sessions, request).session
            else { return await login(request) }
            _ = try session.accessToken()
            if let refused = crossSite(request, sessions) { return .refuse(refused) }
            return .proceed(ZitadelProceed(principal: try session.principal(parts.dialect), session: session))
        } catch {
            if gone(error) { return await login(request) }
            return .refuse(refusal(error))
        }
    }

    private func login(_ request: ZitadelHttpRequest) async -> ZitadelGuardResult {
        if let loginPath = parts.loginPath { return page(request, loginPath) }
        guard let login = parts.login, isBrowserPage(request), let url = request.address else {
            return .refuse(unauthenticated())
        }
        do {
            return .redirect(
                try await login.start(ZitadelLoginStartOptions(returnTo: url.pathAndQuery), request: request))
        } catch {
            return .refuse(refusal(error))
        }
    }

    // The login page of the hosted mode, which the application serves.
    private func page(_ request: ZitadelHttpRequest, _ loginPath: String) -> ZitadelGuardResult {
        guard isBrowserPage(request), let url = request.address else {
            return .refuse(unauthenticated())
        }
        do { try parts.signIn.check() } catch {
            return .refuse(ZitadelRefuse(status: 500, code: .configInvalid, cause: error))
        }
        let location = loginPageURL(loginPath, url, parts.signIn)
        // The login page itself is behind this guard.
        if samePath(ZitadelURL(url.origin + location)?.path ?? "", url.path) { return loop("loginPath") }
        return .redirect(ZitadelRedirect(location: location))
    }
}

public final class ZitadelSignedOutGuard: ZitadelGuardInterface {
    private let parts: ZitadelGuardParts
    private let redirectTo: String
    var owner: ObjectIdentifier { ObjectIdentifier(parts.owner) }

    public init(_ parts: ZitadelGuardParts, redirectTo: String = "/") throws {
        guard parseLocalPath(redirectTo) != nil else { throw ZitadelAuthError.config("redirectTo") }
        guard parts.sessions != nil else { throw ZitadelAuthError.config("sessionSource") }
        self.parts = parts
        self.redirectTo = redirectTo
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        await context.state.observe(with: parts.observer)
        guard let sessions = parts.sessions else { return .proceed(ZitadelProceed()) }
        do {
            guard let session = try await context.state.open(sessions, request).session else {
                return .proceed(ZitadelProceed())
            }
            _ = try session.accessToken()
            guard let url = request.address else { return .proceed(ZitadelProceed()) }
            if pendingSignIn(url) {
                return .proceed(ZitadelProceed(principal: try session.principal(parts.dialect), session: session))
            }
            if samePath(ZitadelURL(url.origin + redirectTo)?.path ?? "", url.path) { return loop("redirectTo") }
            return .redirect(ZitadelRedirect(location: redirectTo))
        } catch {
            let unchecked = sessions.hosted != nil && (error as? ZitadelAuthError)?.code == .serverUnavailable
            return gone(error) || unchecked ? .proceed(ZitadelProceed()) : .refuse(refusal(error))
        }
    }
}

public struct ZitadelRejectOptions: Sendable {
    public var callers: [ZitadelPrincipalKind]
    public var expectation: ZitadelExpectation?
    /// The public address of the API and the checks of its proofs.
    public var address: ZitadelResourceUrl?
    public var checkers: [any ZitadelProofChecker]
    public var problemDetails: Bool

    public init(
        callers: [ZitadelPrincipalKind]? = nil, expectation: ZitadelExpectation? = nil,
        address: ZitadelResourceUrl? = nil, checkers: [any ZitadelProofChecker] = [], problemDetails: Bool = false
    ) {
        self.callers = callers ?? [.user]
        self.expectation = expectation
        self.address = address
        self.checkers = checkers
        self.problemDetails = problemDetails
        explicitCallers = callers != nil
    }

    var explicitCallers = false
}

/// Refuses a request and never redirects it. For API routes.
public final class ZitadelRejectGuard: ZitadelGuardInterface {
    private let parts: ZitadelGuardParts
    private let options: ZitadelRejectOptions
    var owner: ObjectIdentifier { ObjectIdentifier(parts.owner) }

    public init(_ parts: ZitadelGuardParts, _ options: ZitadelRejectOptions = ZitadelRejectOptions()) throws {
        guard !options.callers.isEmpty else { throw ZitadelAuthError.config("callers") }
        if let expectation = options.expectation {
            try expectation.check()
        } else if options.callers.contains(.service) {
            throw ZitadelAuthError.config("expectation")
        }
        if options.address != nil || !options.checkers.isEmpty {
            guard let address = options.address, isSecureURL(address.value), options.expectation != nil,
                !options.checkers.isEmpty
            else { throw ZitadelAuthError.config("proofs") }
        }
        self.parts = parts
        self.options = options
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        await context.state.observe(with: parts.observer)
        let details = options.problemDetails
        if let expectation = options.expectation {
            let sent = readToken(request)
            if sent.invalid { return .refuse(invalid(sent)) }
            if !sent.scheme.isEmpty { return await token(request, sent, expectation) }
        }
        do {
            guard let sessions = parts.sessions else { return loginRequired() }
            let session = try await context.state.open(sessions, request).session
            _ = try session?.accessToken()
            guard let session else { return loginRequired() }
            let principal = try session.principal(parts.dialect)
            if let refused = crossSite(request, sessions, problemDetails: details) { return .refuse(refused) }
            return pass(ZitadelProceed(principal: principal, session: session))
        } catch {
            // The session ended, so the caller has to log in again.
            if gone(error) { return loginRequired() }
            return .refuse(refusal(error, problemDetails: details))
        }
    }

    func repeats(_ session: ZitadelUserSession?) -> Bool {
        options.checkers.isEmpty && (parts.sessions != nil || session == nil)
    }

    func again(_ request: ZitadelHttpRequest, _ principal: ZitadelPrincipal, _ session: ZitadelUserSession?) async
        -> ZitadelGuardResult
    {
        if let expectation = options.expectation {
            let sent = readToken(request)
            if sent.invalid { return .refuse(invalid(sent)) }
            if !sent.scheme.isEmpty, case .failure(let refused) = await verify(request, sent, expectation) {
                return .refuse(refused.refuse)
            }
        }
        return pass(ZitadelProceed(principal: principal, session: session))
    }

    private struct Refused: Error { let refuse: ZitadelRefuse }

    private func challenges(_ scheme: String, _ error: String? = nil) -> [ZitadelChallenge] {
        bindingChallenges(ZitadelChallenge(error: error), scheme: scheme, checkers: options.checkers)
    }

    private func invalid(_ sent: SentToken) -> ZitadelRefuse {
        ZitadelRefuse(
            status: 400, code: .tokenInvalid, challenges: challenges(sent.scheme, "invalid_request"),
            problemDetails: options.problemDetails)
    }

    private func verify(_ request: ZitadelHttpRequest, _ sent: SentToken, _ expectation: ZitadelExpectation) async
        -> Result<ZitadelPrincipal, Refused>
    {
        do {
            let token = try ZitadelAccessToken(sent.token ?? "")
            return .success(try await parts.verifier.verify(token, expecting: expectation))
        } catch {
            let refused = refusal(error, problemDetails: options.problemDetails)
            guard refused.status == 401 else { return .failure(Refused(refuse: refused)) }
            return .failure(
                Refused(
                    refuse: ZitadelRefuse(
                        status: 401, code: refused.code, challenges: challenges(sent.scheme, "invalid_token"),
                        problemDetails: options.problemDetails, cause: error)))
        }
    }

    private func token(_ request: ZitadelHttpRequest, _ sent: SentToken, _ expectation: ZitadelExpectation) async
        -> ZitadelGuardResult
    {
        let details = options.problemDetails
        let principal: ZitadelPrincipal
        switch await verify(request, sent, expectation) {
        case .success(let found): principal = found
        case .failure(let refused): return .refuse(refused.refuse)
        }
        do {
            let binding = try await checkBinding(
                request, address: options.address?.value, scheme: sent.scheme, claims: principal.claims,
                checkers: options.checkers)
            if let refused = binding.refusal {
                if refused.status != 401 {
                    return .refuse(
                        refusal(refused.cause ?? ZitadelAuthError(.serverUnavailable), problemDetails: details))
                }
                return .refuse(
                    ZitadelRefuse(
                        status: 401, code: refused.code, challenges: challenges(sent.scheme, refused.name),
                        headers: binding.headers, problemDetails: details, cause: refused.cause))
            }
            return pass(ZitadelProceed(principal: principal, headers: binding.headers))
        } catch {
            return .refuse(refusal(error, problemDetails: details))
        }
    }

    private func loginRequired() -> ZitadelGuardResult {
        .refuse(
            ZitadelRefuse(
                status: 401, code: .loginRequired, challenges: challenges(""),
                problemDetails: options.problemDetails))
    }

    private func pass(_ result: ZitadelProceed) -> ZitadelGuardResult {
        guard let kind = result.principal?.kind, options.callers.contains(kind) else {
            return .refuse(
                ZitadelRefuse(status: 403, code: .permissionMissing, problemDetails: options.problemDetails))
        }
        return .proceed(result)
    }
}

public final class ZitadelPermissionGuard: ZitadelGuardInterface, WrappingGuard {
    let inner: any ZitadelGuardInterface
    private let permissions: ZitadelPermissions
    private let subject: ZitadelSubject
    private let object: ZitadelObjectRef?
    private let team: ZitadelTeamId?

    public init(
        _ first: any ZitadelGuardInterface, _ permissions: ZitadelPermissions, _ subject: ZitadelSubject,
        object: ZitadelObjectRef? = nil, team: ZitadelTeamId? = nil
    ) throws {
        guard permissions.canAnswer(subject.kind) else { throw ZitadelAuthError.config("decider") }
        if object != nil, subject.kind != .action { throw ZitadelAuthError.config("object") }
        if team != nil, !permissions.readsTeam(subject.kind) { throw ZitadelAuthError.config("team") }
        inner = first
        self.permissions = permissions
        self.subject = subject
        self.object = object
        self.team = team
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        let result = await current(inner, request, context)
        guard case .proceed(let proceed) = result else { return result }
        guard let principal = proceed.principal else { return denied() }
        do {
            let answers = try await permissions.decide([
                ZitadelQuestion(principal: principal, subject: subject, object: object, team: team)
            ])
            return answers.first?.allowed == true ? result : denied()
        } catch {
            // A decider that cannot answer denies. Only an outage asks to try again.
            if (error as? ZitadelAuthError)?.code.isTemporary == true { return .refuse(refusal(error)) }
            return .refuse(ZitadelRefuse(status: 403, code: .permissionMissing, cause: error))
        }
    }
}

public final class ZitadelAssuranceGuard: ZitadelGuardInterface, WrappingGuard {
    let inner: any ZitadelGuardInterface
    private let parts: ZitadelGuardParts
    private let assurance: ZitadelAssurance

    public init(_ first: any ZitadelGuardInterface, _ parts: ZitadelGuardParts, _ assurance: ZitadelAssurance) throws {
        try assurance.check()
        inner = first
        self.parts = parts
        self.assurance = assurance
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        let result = await current(inner, request, context)
        guard case .proceed(let proceed) = result else { return result }
        if let principal = proceed.principal,
            assurance.isMet(
                acr: principal.acr, amr: principal.amr, authTime: principal.authTime, now: parts.clock.now(),
                leewaySeconds: parts.leewaySeconds, mfaAcrValues: parts.mfaAcrValues)
        {
            return result
        }
        // A browser with a session gets a new login, an API client gets the challenge.
        if let login = parts.login, isBrowserPage(request), proceed.session != nil, let url = request.address {
            do {
                return .redirect(
                    try await login.start(
                        ZitadelLoginStartOptions(returnTo: url.pathAndQuery, assurance: assurance), request: request))
            } catch {
                return .refuse(refusal(error))
            }
        }
        let values = !assurance.acr.isEmpty ? assurance.acr : assurance.mfa ? parts.mfaAcrValues : []
        let challenge = ZitadelChallenge(
            error: "insufficient_user_authentication", acrValues: values.isEmpty ? nil : values,
            maxAgeSeconds: assurance.maxAgeSeconds)
        return .refuse(ZitadelRefuse(status: 401, code: .assuranceRequired, challenges: [challenge]))
    }
}

/// Refuses requests where someone acts for the user.
public final class ZitadelActorGuard: ZitadelGuardInterface, WrappingGuard {
    let inner: any ZitadelGuardInterface
    private let allowed: [ZitadelUserId]

    public init(_ first: any ZitadelGuardInterface, allowed: [ZitadelUserId] = []) {
        inner = first
        self.allowed = allowed
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        let result = await current(inner, request, context)
        guard case .proceed(let proceed) = result else { return result }
        // Without a caller nothing shows that nobody acts for another person.
        guard let principal = proceed.principal, principal.actor.map(allowed.contains) ?? true else {
            return denied()
        }
        return result
    }
}

public final class ZitadelAllGuards: ZitadelGuardInterface, WrappingGuard {
    private let guards: [any ZitadelGuardInterface]
    let inner: any ZitadelGuardInterface

    public init(_ guards: [any ZitadelGuardInterface]) throws {
        guard let first = guards.first else { throw ZitadelAuthError.config("guards") }
        inner = first
        self.guards = guards
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        var checked = context.checked
        // Only what the guards of this All found, never what a middleware put there.
        var principal: ZitadelPrincipal?
        var session: ZitadelUserSession?
        var owner = checked?.owner
        var headers = ZitadelHeaders()
        for found in guards {
            var next = context
            next.principal = checked?.principal ?? context.principal
            next.session = checked?.session ?? context.session
            next.checked = checked
            let result = onCaller(principal ?? checked?.principal, await found.decide(request, context: next))
            guard case .proceed(let proceed) = result else { return result }
            if principal == nil, proceed.principal != nil { owner = proceed.owner ?? guardOwner(found) }
            principal = principal ?? proceed.principal
            session = session ?? proceed.session
            var passed = checked?.passed ?? []
            if let caller = proceed.principal {
                // Without headers, which are added once.
                passed.append(
                    (authenticating(found), ZitadelProceed(principal: caller, session: proceed.session)))
            }
            if let principal {
                checked = Checked(principal: principal, session: session, passed: passed, owner: owner)
            }
            headers.append(contentsOf: proceed.headers)
        }
        var all = ZitadelProceed(principal: principal, session: session, headers: headers)
        all.owner = owner
        return .proceed(all)
    }
}

/// The guards of an application.
public struct ZitadelGuards: Sendable {
    let parts: ZitadelGuardParts

    public init(_ parts: ZitadelGuardParts) throws {
        if parts.loginPath == nil, parts.signIn != ZitadelSignInOptions() { throw ZitadelAuthError.config("signIn") }
        self.parts = parts
    }

    /// Only the login page of the hosted mode reads the sign-in options.
    public func login(signIn: ZitadelSignInOptions? = nil) throws -> ZitadelLoginGuard {
        if signIn != nil, parts.loginPath == nil { throw ZitadelAuthError.config("signIn") }
        return ZitadelLoginGuard(parts, signIn: signIn)
    }

    func plainLogin() -> ZitadelLoginGuard { ZitadelLoginGuard(parts) }

    public func signedOut(redirectTo: String = "/") throws -> ZitadelSignedOutGuard {
        try ZitadelSignedOutGuard(parts, redirectTo: redirectTo)
    }

    public func reject(_ options: ZitadelRejectOptions = ZitadelRejectOptions()) throws -> ZitadelRejectGuard {
        try ZitadelRejectGuard(parts, options)
    }

    public func role(
        _ role: ZitadelRole, _ options: ZitadelRejectOptions = ZitadelRejectOptions(),
        team: ZitadelTeamId? = nil
    ) throws -> ZitadelPermissionGuard {
        try permission(.role(role), options, object: nil, team: team)
    }

    public func scope(_ scope: ZitadelScope, _ options: ZitadelRejectOptions = ZitadelRejectOptions()) throws
        -> ZitadelPermissionGuard
    {
        try permission(.scope(scope), options, object: nil, team: nil)
    }

    public func permission(_ action: ZitadelAction, object: ZitadelObjectRef? = nil) throws -> ZitadelPermissionGuard {
        try permission(.action(action), ZitadelRejectOptions(), object: object, team: nil)
    }

    public func stepUp(_ assurance: ZitadelAssurance, first: (any ZitadelGuardInterface)? = nil) throws
        -> ZitadelAssuranceGuard
    {
        try ZitadelAssuranceGuard(first ?? ZitadelLoginGuard(parts), parts, assurance)
    }

    public func actor(allowed: [ZitadelUserId] = []) -> ZitadelActorGuard {
        ZitadelActorGuard(ZitadelLoginGuard(parts), allowed: allowed)
    }

    private func permission(
        _ subject: ZitadelSubject, _ options: ZitadelRejectOptions, object: ZitadelObjectRef?, team: ZitadelTeamId?
    ) throws -> ZitadelPermissionGuard {
        // With `callers` or an expectation it is an API route, which is refused and never redirected.
        let api = options.explicitCallers || options.expectation != nil || !options.checkers.isEmpty
        // A login guard sends no problem details.
        if !api, options.problemDetails { throw ZitadelAuthError.config("problemDetails") }
        let first: any ZitadelGuardInterface = api ? try reject(options) : ZitadelLoginGuard(parts)
        return try ZitadelPermissionGuard(first, parts.permissions, subject, object: object, team: team)
    }
}
