import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let url = "https://app.example.com/orders?a=1"

private func object(_ value: ZitadelJSON) -> ZitadelJSONObject { value.object ?? ZitadelJSONObject() }

private final class Recorded<T>: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [T] = []
    var all: [T] { lock.withLock { found } }
    func add(_ value: T) { lock.withLock { found.append(value) } }
}

// A guard that answers what it was told, and counts its calls.
private final class Stub: ZitadelGuardInterface {
    private let result: ZitadelGuardResult
    let calls = Recorded<Int>()
    init(_ result: ZitadelGuardResult) { self.result = result }
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        calls.add(1)
        return result
    }
}

private func caller(_ id: String) -> ZitadelPrincipal {
    try! ZitadelV4Dialect().principal(
        object(["sub": .string(id), "sid": "s", "auth_time": ZitadelJSON(1_767_225_600), "amr": ["mfa"]]),
        token: try! ZitadelAccessToken("at"))
}

private struct Accepting: ZitadelTokenVerifier {
    let principal: ZitadelPrincipal
    func verify(_ token: ZitadelAccessToken, expecting: ZitadelExpectation) async throws -> ZitadelPrincipal {
        principal
    }
}

private func passing(_ id: String? = nil, headers: ZitadelHeaders = [:]) -> Stub {
    Stub(.proceed(ZitadelProceed(principal: id.map(caller), headers: headers)))
}

private struct Setup {
    let issuer = ZitadelFakeIssuer()
    let auth: ZitadelAuth
    let cookie: String
    let expectation: ZitadelExpectation

    init(
        team: String? = nil, claims: ZitadelJSONObject? = nil, amr: [String] = [], actor: String? = nil,
        decider: (any ZitadelDecider)? = nil, source: (any ZitadelUserSessionSource)? = nil,
        observer: (@Sendable (ZitadelEvent) -> Void)? = nil, secret: String? = nil
    ) async throws {
        var services = issuer.services
        services.observer = observer
        var config = try issuer.config()
        if let secret { config.secrets = [try ZitadelSecret(secret)] }
        auth = try ZitadelAuth(
            config,
            options: ZitadelAuthOptions(
                services: services, sessionSource: source, decider: decider, dialect: ZitadelV4Dialect()))
        var user = try zitadelFakeUserSession(team: team, claims: claims, clock: issuer.clock)
        user.amr = amr
        user.actor = try actor.map(ZitadelUserId.init)
        cookie = try await auth.sessions.save(user).map { String($0.prefix { $0 != ";" }) }
            .joined(separator: "; ")
        expectation = ZitadelExpectation(
            issuer: try ZitadelIssuer(issuer.issuer), audiences: [try ZitadelAudience(issuer.clientId)])
    }

    func call(
        _ guardian: any ZitadelGuardInterface, _ headers: ZitadelHeaders = [:], method: String = "GET",
        cookie withCookie: Bool = false
    ) async -> ZitadelHttpResponse {
        var headers = headers
        if withCookie { headers.set("cookie", cookie) }
        return await guardian.wrap(ZitadelHttpRequest(method: method, url: url, headers: headers)) { _, context in
            ZitadelHttpResponse(status: 200, body: Data((context.principal?.id.value ?? "").utf8))
        }
    }

    func apiToken() async throws -> String {
        "Bearer "
            + (try await issuer.token(
                object(["sub": "ada", "aud": .array([.string(issuer.clientId)]), "amr": ["pwd"]])))
    }

    func serviceToken() async throws -> String {
        issuer.claims = object(["sub": "svc", "client_id": "svc"])
        return "Bearer " + (try await issuer.token())
    }
}

private func admin() throws -> ZitadelRole { try ZitadelRole("admin") }
private let roles = object(["urn:zitadel:iam:org:project:roles": ["admin": ["t": "x"]]])

private func withRoles() async throws -> Setup {
    var claims = roles
    claims["scope"] = "orders:read"
    return try await Setup(team: "t", claims: claims)
}

private struct Refusing: ZitadelUserSessionSource {
    func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession? {
        throw ZitadelAuthError(.renewalRefused)
    }
    func save(_ session: ZitadelUserSession) async throws -> [String] { [] }
    func end(_ session: ZitadelUserSession) async throws -> [String] { [] }
}

@Suite private struct BuiltInGuards {
    @Test func letsASessionThrough() async throws {
        let setup = try await Setup()
        #expect(await setup.call(try setup.auth.guards.login(), cookie: true).text == "user-1")
    }

    @Test func sendsAUserWithoutASessionToTheLogin() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.login(), ZitadelHeaders([("accept", "text/html")]))
        #expect(response.status == 302 && response.headers["location"]?.contains("/authorize?") == true)
        #expect(response.headers.values("set-cookie").first?.contains("zitadel-attempt") == true)
    }

    @Test func answers401WithAChallengeToAGetWithoutAnAcceptHeader() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.login())
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
        #expect(response.headers["location"] == nil)
    }

    @Test(arguments: [
        ("*/*", "GET", [String: String]()),
        ("application/json", "GET", [:]),
        ("text/html", "POST", [:]),
        ("text/html", "GET", ["authorization": "Bearer x"]),
    ])
    func answers401WithAChallengeToANonBrowserRequest(_ accept: String, _ method: String, _ extra: [String: String])
        async throws
    {
        let setup = try await Setup()
        var headers = ZitadelHeaders([("accept", accept)])
        for (name, value) in extra { headers.set(name, value) }
        let response = await setup.call(try setup.auth.guards.login(), headers, method: method)
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
    }

    @Test func answers401WithAStepUpChallengeToAGetWithoutAnAcceptHeader() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true)), cookie: true)
        #expect(response.status == 401 && response.headers["location"] == nil)
        #expect(response.headers["www-authenticate"]?.contains("insufficient_user_authentication") == true)
    }

    @Test func answers401WithAChallengeToAnActorGuardWithoutASession() async throws {
        let setup = try await Setup()
        let response = await setup.call(setup.auth.guards.actor())
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
        #expect(response.headers["location"] == nil)
    }

    @Test func answers401WithAChallengeToAPermissionGuardWithoutASession() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.permission(ZitadelAction("edit")))
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
        #expect(response.headers["location"] == nil)
    }

    @Test func redirectsAHeadPageLoadThatAcceptsHtmlInAList() async throws {
        let setup = try await Setup()
        let headers = ZitadelHeaders([("accept", "application/json, text/html;q=0.9")])
        let response = await setup.call(try setup.auth.guards.login(), headers, method: "HEAD")
        #expect(response.status == 302 && response.headers["location"]?.contains("/authorize?") == true)
    }

    @Test func answers401ToAnAuthorizedPageLoadThatAcceptsHtml() async throws {
        let setup = try await Setup()
        let headers = ZitadelHeaders([("accept", "text/html"), ("authorization", "Bearer x")])
        let response = await setup.call(try setup.auth.guards.login(), headers)
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
    }

    @Test func answers401ToARoleGuardOfANonBrowserRequest() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.role(try admin()))
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
    }

    @Test func answers401ToAScopeGuardOfANonBrowserRequest() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.scope(try ZitadelScope("orders:read")))
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
    }

    @Test func answers401OnAnAPIRoute() async throws {
        let setup = try await Setup()
        let response = await setup.call(try setup.auth.guards.reject())
        #expect(response.status == 401 && response.headers["www-authenticate"] == "Bearer")
    }

    @Test func acceptsASessionOnAnAPIRoute() async throws {
        let setup = try await Setup()
        #expect(await setup.call(try setup.auth.guards.reject(), cookie: true).status == 200)
    }

    @Test func acceptsAServiceTokenOnlyWhereServicesAreCallers() async throws {
        let setup = try await Setup()
        let headers: ZitadelHeaders = ZitadelHeaders([("authorization", try await setup.serviceToken())])
        let open = try setup.auth.guards.reject(
            ZitadelRejectOptions(callers: [.user, .service], expectation: setup.expectation))
        #expect(await setup.call(open, headers).text == "svc")
        let users = try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation))
        #expect(await setup.call(users, headers).status == 403)
    }

    @Test func answersAnAPICallerWithAChallengeAfterTheGuardOfTheAPI() async throws {
        let setup = try await Setup()
        let api = try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation))
        let response = await setup.call(
            try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true), first: api),
            ZitadelHeaders([("authorization", try await setup.apiToken())]))
        #expect(response.headers["www-authenticate"]?.contains("insufficient_user_authentication") == true)
    }

    @Test func startsANewLoginForAWebSessionThatIsTooWeak() async throws {
        let setup = try await Setup()
        let response = await setup.call(
            try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true)), ZitadelHeaders([("accept", "text/html")]),
            cookie: true)
        #expect(response.headers["location"]?.contains("acr_values=mfa") == true)
    }

    @Test func letsAStrongEnoughLoginPass() async throws {
        let setup = try await Setup(amr: ["mfa"])
        let guardian = try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true))
        #expect(await setup.call(guardian, cookie: true).status == 200)
    }

    @Test func refusesToBuildAStepUpWithAMaximumAgeOf0() async throws {
        let setup = try await Setup()
        #expect(throws: ZitadelAuthError.self) {
            _ = try setup.auth.guards.stepUp(ZitadelAssurance(maxAgeSeconds: 0))
        }
    }

    @Test func passesARequestThatEveryGuardPasses() async throws {
        let setup = try await withRoles()
        let all = try ZitadelAllGuards([try setup.auth.guards.login(), try setup.auth.guards.role(admin())])
        #expect(await setup.call(all, cookie: true).status == 200)
    }

    @Test func stopsAtTheFirstGuardThatDoesNotProceed() async throws {
        let setup = try await Setup()
        let refusing = Stub(.refuse(ZitadelRefuse(status: 403, code: .permissionMissing)))
        let second = passing()
        #expect(await setup.call(try ZitadelAllGuards([refusing, second])).status == 403)
        #expect(second.calls.all.isEmpty)
    }

    @Test func refusesAnEmptyList() {
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelAllGuards([]) }
    }

    @Test func answersASessionThatCannotBeRenewedWith401() async throws {
        let setup = try await Setup(source: Refusing())
        #expect(await setup.call(try setup.auth.guards.reject()).status == 401)
    }

    @Test func namesABadBearerTokenInTheChallenge() async throws {
        let setup = try await Setup()
        let response = await setup.call(
            try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation)),
            ["authorization": "Bearer nonsense"])
        #expect(response.headers["www-authenticate"] == #"Bearer error="invalid_token""#)
    }

    @Test func answersAnAmbiguousBearerWith400() async throws {
        let setup = try await Setup()
        let response = await setup.call(
            try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation)),
            ["authorization": "Bearer a b"], cookie: true)
        #expect(response.status == 400)
        #expect(response.headers["www-authenticate"] == #"Bearer error="invalid_request""#)
    }

    @Test func checksTheCallerOfTheGuardBeforeIt() async throws {
        let setup = try await Setup()
        let all = try ZitadelAllGuards([
            try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation)),
            try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true)),
        ])
        let response = await setup.call(all, ZitadelHeaders([("authorization", try await setup.apiToken())]))
        #expect(response.headers["www-authenticate"]?.contains("insufficient_user_authentication") == true)
    }

    @Test(arguments: [false, true])
    func doesNotSendAPOSTToTheLoginPage(_ stepUp: Bool) async throws {
        let setup = try await Setup()
        let guardian: any ZitadelGuardInterface =
            stepUp
            ? try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true)) : try setup.auth.guards.login()
        let headers = ZitadelHeaders([("accept", "text/html")])
        #expect(await setup.call(guardian, headers, method: "POST", cookie: stepUp).status == 401)
    }

    @Test func runsTheInnerGuardAlsoWithACallerThatAMiddlewareFound() async throws {
        let setup = try await Setup()
        let inner = passing()
        let guardian = try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true), first: inner)
        let result = await guardian.decide(
            ZitadelHttpRequest(url: url), context: ZitadelGuardContext(principal: caller("a")))
        #expect(inner.calls.all.count == 1 && result.refusal != nil)
    }

    @Test func handsACallerOfAllOnlyToTheGuardThatFoundIt() async throws {
        let setup = try await Setup()
        let inner = passing("a")
        let other = passing("b")
        let mfa = ZitadelAssurance(mfa: true)
        let all = try ZitadelAllGuards([
            inner, try setup.auth.guards.stepUp(mfa, first: inner),
            try setup.auth.guards.stepUp(mfa, first: other),
        ])
        #expect(await setup.call(all).status == 403)
        #expect(inner.calls.all.count == 1 && other.calls.all.count == 1)
    }

    @Test func letsALoginGuardInsideAllTakeTheCheckedTokenCaller() async throws {
        let setup = try await Setup()
        let all = try ZitadelAllGuards([
            try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation)),
            setup.auth.guards.actor(),
        ])
        let headers = ZitadelHeaders([("authorization", try await setup.apiToken())])
        #expect(await setup.call(all, headers).status == 200)
    }

    @Test func doesNotLetALoginGuardInsideAllPassAServiceCaller() async throws {
        let setup = try await Setup()
        let all = try ZitadelAllGuards([
            try setup.auth.guards.reject(
                ZitadelRejectOptions(callers: [.user, .service], expectation: setup.expectation)),
            try setup.auth.guards.login(),
        ])
        let headers = ZitadelHeaders([("authorization", try await setup.serviceToken())])
        #expect(await setup.call(all, headers).status == 401)
    }

    @Test func appliesTheCallersOfALaterAPIGuardToTheCheckedCaller() async throws {
        let setup = try await Setup()
        let headers = ZitadelHeaders([("authorization", try await setup.serviceToken())])
        let both = try setup.auth.guards.reject(
            ZitadelRejectOptions(callers: [.user, .service], expectation: setup.expectation))
        let users = try setup.auth.guards.stepUp(
            ZitadelAssurance(mfa: true),
            first: try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation)))
        let response = await setup.call(try ZitadelAllGuards([both, users]), headers)
        #expect(response.status == 403 && response.headers["www-authenticate"] == nil)
    }

    @Test func givesAGuardWithoutSessionsNoCallerOfASession() async throws {
        let setup = try await Setup()
        let tokenOnly = try ZitadelRejectGuard(
            ZitadelGuardParts(dialect: setup.auth.dialect, verifier: setup.auth.tokenVerifier))
        let all = try ZitadelAllGuards([
            try setup.auth.guards.login(),
            try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true), first: tokenOnly),
        ])
        #expect(await setup.call(all, cookie: true).status == 401)
    }

    @Test func doesNotPassTheLoginOfAnotherInstanceOnTheCallerOfThisOne() async throws {
        let mine = try await Setup()
        let theirs = try await Setup(secret: String(repeating: "z", count: 32))
        var headers = ZitadelHeaders([("accept", "text/html")])
        headers.set("cookie", mine.cookie)
        #expect(await mine.call(try ZitadelAllGuards([try mine.auth.guards.login()]), headers).status == 200)
        let all = try ZitadelAllGuards([try mine.auth.guards.login(), try theirs.auth.guards.login()])
        #expect(await theirs.call(all, headers).status == 302)
    }

    @Test func refusesAGuardThatFindsAnotherCaller() async throws {
        let setup = try await Setup()
        #expect(await setup.call(try ZitadelAllGuards([passing("a"), passing("b")])).status == 403)
    }

    @Test(arguments: [
        ("sec-fetch-site", "cross-site", "GET", 200), ("sec-fetch-site", "same-origin", "POST", 200),
        ("sec-fetch-site", "none", "POST", 200), ("", "", "DELETE", 200),
        ("origin", "https://app.example.com", "PUT", 200), ("sec-fetch-site", "same-site", "POST", 403),
        ("sec-fetch-site", "cross-site", "PATCH", 403), ("origin", "https://evil.example.com", "POST", 403),
        ("origin", "null", "POST", 403),
    ])
    func answersAWriteWithASession(_ name: String, _ value: String, _ method: String, _ status: Int) async throws {
        let setup = try await Setup()
        let headers = name.isEmpty ? [:] : ZitadelHeaders([(name, value)])
        let guards: [any ZitadelGuardInterface] = [try setup.auth.guards.login(), try setup.auth.guards.reject()]
        for guardian in guards {
            #expect(await setup.call(guardian, headers, method: method, cookie: true).status == status)
        }
    }

    @Test func letsATokenWriteFromAnotherSite() async throws {
        let setup = try await Setup()
        let headers = ZitadelHeaders([
            ("authorization", try await setup.apiToken()), ("sec-fetch-site", "cross-site"),
        ])
        let guardian = try setup.auth.guards.reject(ZitadelRejectOptions(expectation: setup.expectation))
        #expect(await setup.call(guardian, headers, method: "POST").status == 200)
    }

    @Test func givesAllNoCallerThatOnlyAMiddlewareFound() async throws {
        let setup = try await Setup()
        let guardian = try setup.auth.guards.stepUp(
            ZitadelAssurance(mfa: true), first: try ZitadelAllGuards([passing()]))
        let result = await guardian.decide(
            ZitadelHttpRequest(url: url), context: ZitadelGuardContext(principal: caller("a")))
        #expect(result.refusal != nil)
    }
}

private struct Mixed {
    let setup: Setup
    let resource: ZitadelProtectedResource
    let headers: ZitadelHeaders

    init(_ setup: Setup, _ claims: ZitadelJSONObject = ZitadelJSONObject()) async throws {
        self.setup = setup
        resource = try setup.auth.resource(
            try ZitadelResourceUrl("https://app.example.com"),
            options: ZitadelProtectedResourceOptions(audiences: [try ZitadelAudience(setup.issuer.clientId)]))
        var token = object(["sub": "bob", "aud": .array([.string(setup.issuer.clientId)]), "amr": ["pwd"]])
        for (name, value) in claims { token[name] = value }
        headers = ZitadelHeaders([("authorization", "Bearer " + (try await setup.issuer.token(token)))])
    }

    func call(_ guardian: any ZitadelGuardInterface) async -> ZitadelHttpResponse {
        await setup.call(guardian, headers, cookie: true)
    }
}

private func adminSession(amr: [String] = []) async throws -> Setup {
    try await Setup(team: "t", claims: roles, amr: amr)
}

@Suite private struct AChainChecksTheCallerItReturns {
    @Test func refusesATokenWithoutTheRoleNextToTheSessionOfAnAdmin() async throws {
        let mixed = try await Mixed(try await adminSession())
        let all = try ZitadelAllGuards([mixed.resource, try mixed.setup.auth.guards.role(try admin())])
        #expect(await mixed.call(all).status == 403)
    }

    @Test func refusesStepUpOnTheTokenCallerNextToAStrongerSession() async throws {
        let mixed = try await Mixed(try await adminSession(amr: ["mfa"]))
        let all = try ZitadelAllGuards([
            mixed.resource, try mixed.setup.auth.guards.stepUp(ZitadelAssurance(mfa: true)),
        ])
        #expect(await mixed.call(all).status == 401)
    }

    @Test func refusesAnActorTokenNextToTheSessionOfACallerWithoutAnActor() async throws {
        let mixed = try await Mixed(try await adminSession(), object(["act": ["sub": "eve"]]))
        let all = try ZitadelAllGuards([mixed.resource, mixed.setup.auth.guards.actor()])
        #expect(await mixed.call(all).status == 403)
    }

    @Test func checksTheTokenCallerNextToAWeakerSession() async throws {
        let mixed = try await Mixed(try await adminSession(), object(["amr": ["mfa"]]))
        let all = try ZitadelAllGuards([
            mixed.resource, try mixed.setup.auth.guards.stepUp(ZitadelAssurance(mfa: true)),
        ])
        let response = await mixed.call(all)
        #expect(response.status == 200 && response.text == "bob")
    }

    @Test func refusesAResourceGuardThatFindsAnotherCallerThanTheSession() async throws {
        let mixed = try await Mixed(try await Setup())
        let all = try ZitadelAllGuards([try mixed.setup.auth.guards.login(), mixed.resource])
        var headers = mixed.headers
        headers.set("cookie", mixed.setup.cookie)
        #expect(await mixed.setup.call(all, headers).status == 401)
    }

    @Test func refusesStackedGuardsThatFindDifferentCallers() async throws {
        let mixed = try await Mixed(try await Setup())
        let inner = try mixed.setup.auth.guards.role(try admin())
        var headers = mixed.headers
        headers.set("cookie", mixed.setup.cookie)
        let response = await mixed.resource.wrap(ZitadelHttpRequest(url: url, headers: headers)) { request, _ in
            await inner.wrap(request) { _, _ in ZitadelHttpResponse(status: 200) }
        }
        #expect(response.status == 401)
    }

    @Test func answers401ToALoginGuardThatHasATokenInsteadOfReadingTheCookie() async throws {
        let mixed = try await Mixed(try await adminSession())
        let response = await mixed.call(try mixed.setup.auth.guards.login())
        #expect(response.status == 401 && response.headers["location"] == nil)
        #expect(response.headers["www-authenticate"] == "Bearer")
    }

    @Test func doesNotPassTheRoleOfAnotherInstanceOnTheCallerOfThisOne() async throws {
        let mine = try await Setup()
        let theirs = try await Setup(team: "t", claims: roles, secret: String(repeating: "z", count: 32))
        var headers = ZitadelHeaders()
        headers.set("cookie", mine.cookie)
        let all = try ZitadelAllGuards([try mine.auth.guards.login(), try theirs.auth.guards.role(try admin())])
        #expect(await mine.call(all, headers).status != 200)
    }

    @Test func doesNotReuseTheCallerOfThisInstanceOnARejectGuardOfAnother() async throws {
        let mine = try await Setup()
        let theirs = try await Setup(secret: String(repeating: "z", count: 32))
        var headers = ZitadelHeaders()
        headers.set("cookie", mine.cookie)
        let all = try ZitadelAllGuards([try mine.auth.guards.reject(), try theirs.auth.guards.reject()])
        #expect(await mine.call(all, headers).status == 401)
    }

    @Test func doesNotPassTheRoleOfAnotherInstanceOnTheTokenCaller() async throws {
        let mixed = try await Mixed(try await Setup())
        let other = try await Setup(team: "t", claims: roles, secret: String(repeating: "z", count: 32))
        let all = try ZitadelAllGuards([mixed.resource, try other.auth.guards.role(try admin())])
        var headers = mixed.headers
        headers.set("cookie", other.cookie)
        #expect(await mixed.setup.call(all, headers).status == 401)
    }

    @Test func answers401ToAStackedLoginGuardThatHasATokenInsteadOfReadingTheCookie() async throws {
        let mixed = try await Mixed(try await adminSession())
        let login = try mixed.setup.auth.guards.login()
        var headers = mixed.headers
        headers.set("cookie", mixed.setup.cookie)
        let response = await mixed.resource.wrap(ZitadelHttpRequest(url: url, headers: headers)) { request, _ in
            await login.wrap(request) { _, _ in ZitadelHttpResponse(status: 200) }
        }
        #expect(response.status == 401)
    }

    @Test func aSessionMiddlewareOfAnotherInstanceDoesNotTakeTheCallerOfThisOne() async throws {
        let first = try await adminSession()
        let second = try await Setup(secret: String(repeating: "z", count: 32))
        let login = try first.auth.guards.login()
        let middleware = try second.auth.middleware()
        let headers = ZitadelHeaders([("cookie", first.cookie)])
        let response = try await login.wrap(ZitadelHttpRequest(url: url, headers: headers)) { request, _ in
            try await middleware.handle(request) { _, context in
                ZitadelHttpResponse(status: 200, body: Data((context.principal?.id.value ?? "none").utf8))
            }
        }
        #expect(response.text == "none")
    }

    @Test func keepsTheCheckedCallerBehindTheSessionMiddleware() async throws {
        let mixed = try await Mixed(try await adminSession())
        let middleware = try mixed.setup.auth.middleware()
        var headers = mixed.headers
        headers.set("cookie", mixed.setup.cookie)
        let response = try await mixed.resource.wrap(ZitadelHttpRequest(url: url, headers: headers)) { request, _ in
            try await middleware.handle(request) { _, context in
                ZitadelHttpResponse(status: 200, body: Data((context.principal?.id.value ?? "").utf8))
            }
        }
        #expect(response.text == "bob")
    }
}

@Suite private struct ActorGuard {
    @Test func refusesACallerThatActsForAnotherPerson() async throws {
        let setup = try await Setup(actor: "boss")
        #expect(await setup.call(setup.auth.guards.actor(), cookie: true).status == 403)
        let allowed = setup.auth.guards.actor(allowed: [try ZitadelUserId("boss")])
        #expect(await setup.call(allowed, cookie: true).status == 200)
    }

    @Test func letsACallerThatActsForNobodyPass() async throws {
        let setup = try await Setup()
        #expect(await setup.call(setup.auth.guards.actor(), cookie: true).status == 200)
    }

    @Test func refusesAnActorThatIsNotAllowed() async throws {
        let setup = try await Setup(actor: "eve")
        let guardian = setup.auth.guards.actor(allowed: [try ZitadelUserId("support")])
        #expect(await setup.call(guardian, cookie: true).status == 403)
    }

    @Test func refusesWhenTheInnerGuardPassesWithoutACaller() async throws {
        let setup = try await Setup()
        #expect(await setup.call(ZitadelActorGuard(passing())).status == 403)
    }
}

@Test private func recordsTheCodeOnTheSpanOfTheGuard() async throws {
    let events = Recorded<ZitadelEvent>()
    let setup = try await Setup(observer: { events.add($0) })
    #expect(await setup.call(try setup.auth.guards.role(admin()), cookie: true).status == 403)
    let codes = events.all.filter { $0.name == "guard.decide" }.map { $0.attributes["errorCode"] }
    #expect(codes == ["permission_missing"])
}

private struct Decides: ZitadelDecider {
    let allowed: Bool
    var failure: (any Error)?
    func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        if let failure { throw failure }
        return questions.map { _ in ZitadelAnswer(allowed: allowed) }
    }
}

private struct Boom: Error {}

@Suite private struct PermissionGuard {
    @Test("answers the scope %s with %s", arguments: [("orders:read", 200), ("admin", 403)])
    func answersTheScope(_ scope: String, _ status: Int) async throws {
        let setup = try await withRoles()
        let guardian = try setup.auth.guards.scope(ZitadelScope(scope))
        #expect(await setup.call(guardian, cookie: true).status == status)
    }

    @Test("follows a decider that %s", arguments: [
        ("allows", true, nil as (any Error)?, false, 200), ("refuses", false, nil, false, 403),
        ("allows for an object", true, nil, true, 200),
        ("is down", false, ZitadelAuthError(.serverUnavailable), false, 503),
        ("is broken", false, Boom(), false, 403), ("is a config error", false, ZitadelAuthError.config("x"), false, 403),
    ] as [(String, Bool, (any Error)?, Bool, Int)])
    func followsADecider(_ name: String, _ allowed: Bool, _ failure: (any Error)?, _ named: Bool, _ status: Int) async throws {
        let setup = try await Setup(decider: Decides(allowed: allowed, failure: failure))
        let guardian = try setup.auth.guards.permission(
            ZitadelAction("edit"), object: named ? try ZitadelObjectRef("order", "1") : nil)
        #expect(await setup.call(guardian, cookie: true).status == status)
    }

    @Test func deniesWhenTheDeciderIsBroken() async throws {
        let setup = try await Setup(decider: Decides(allowed: true, failure: Boom()))
        let guardian = try setup.auth.guards.permission(ZitadelAction("edit"))
        #expect(await setup.call(guardian, cookie: true).status == 403)
    }

    @Test func refusesToBuildForAnActionWithoutADecider() async throws {
        let setup = try await Setup()
        #expect(throws: ZitadelAuthError.self) { _ = try setup.auth.guards.permission(ZitadelAction("read")) }
    }
}

@Suite private struct ARoleGuardNeedsATeam {
    @Test(arguments: [("t" as String?, true, 200), ("other", true, 403), (nil, false, 403), (nil, true, 403)])
    func answers(_ team: String?, _ holds: Bool, _ status: Int) async throws {
        let setup = try await Setup(team: team, claims: holds ? roles : nil)
        #expect(await setup.call(try setup.auth.guards.role(admin()), cookie: true).status == status)
    }

    @Test func looksAtTheNamedTeam() async throws {
        let setup = try await withRoles()
        let guardian = try setup.auth.guards.role(admin(), team: ZitadelTeamId("other"))
        #expect(await setup.call(guardian, cookie: true).status == 403)
    }
}

// An application of the hosted mode. The server answers each probe with the status, and
// with a user of the project on 200.
private struct Hosted {
    let guards: ZitadelGuards

    init(_ status: Int, signIn: ZitadelSignInOptions = ZitadelSignInOptions()) throws {
        let http = ZitadelClosureHttpClient { _ in
            .json(["session_id": "s", "project_id": "abc", "user_id": "ada"], status: status)
        }
        guards = try ZitadelAuth(
            ZitadelAuthConfig(
                issuer: try ZitadelIssuer("https://id.example.com"), projectId: try ZitadelProjectId("abc"),
                projectSecret: try ZitadelSecret("x"), signIn: signIn),
            options: ZitadelAuthOptions(services: ZitadelServices(http: http))
        ).guards
    }

    func decide(_ guardian: any ZitadelGuardInterface, _ target: String, method: String = "GET") async
        -> ZitadelHttpResponse
    {
        let request = ZitadelHttpRequest(
            method: method, url: "https://app.example.com\(target)",
            headers: ["cookie": "__Host-zitadel_session_abc=tok", "accept": "text/html"])
        return await guardian.wrap(request) { _, context in
            ZitadelHttpResponse(status: 200, body: Data((context.principal?.id.value ?? "nobody").utf8))
        }
    }
}

@Test private func namesTheCaller() async throws {
    let app = try Hosted(200)
    #expect(await app.decide(try app.guards.login(), "/a").text == "ada")
}

@Test private func keepsTheRequestedPageAndClearsTheRefusedCookie() async throws {
    let app = try Hosted(401, signIn: ZitadelSignInOptions(teamId: "acme"))
    let response = await app.decide(try app.guards.login(), "/reports?tab=open")
    #expect(response.status == 302)
    #expect(response.headers["location"] == "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme")
    #expect(response.headers.values("set-cookie").count == 1)
    #expect(response.headers["cache-control"] == "private, no-store")
}

@Suite private struct AGuardCanHaveItsOwnSignInOptions {
    @Test func replacesThoseOfTheSettings() async throws {
        let app = try Hosted(401)
        let guardian = try app.guards.login(signIn: ZitadelSignInOptions(flowPurpose: "reauth"))
        let response = await app.decide(guardian, "/a")
        #expect(response.headers["location"] == "/login?flow_purpose=reauth&next=%2Fa")
    }

    @Test func refusesWrongOnes() async throws {
        let app = try Hosted(401)
        let guardian = try app.guards.login(signIn: ZitadelSignInOptions(flowPurpose: "other"))
        #expect(await app.decide(guardian, "/a").status == 500)
    }
}

@Test private func answers401() async throws {
    let app = try Hosted(401)
    #expect(await app.decide(try app.guards.login(), "/a", method: "POST").status == 401)
}

@Test private func answers500InsteadOfALoop() async throws {
    let app = try Hosted(401)
    #expect(await app.decide(try app.guards.login(), "/login/").status == 500)
}

@Test private func keepsTheCookie() async throws {
    let app = try Hosted(500)
    let response = await app.decide(try app.guards.login(), "/a")
    #expect(response.status == 503 && response.headers.values("set-cookie").isEmpty)
}

@Test("handles %s", arguments: [
    ("signed in", 200, "/login", 302, "/home" as String?), ("signed out", 401, "/login", 200, nil),
    ("undecided", 500, "/login", 200, nil), ("a flow", 200, "/login?flow=1", 200, nil),
    ("an auth request", 200, "/login?auth_request=1", 200, nil),
    ("a reauthentication", 200, "/login?flow_purpose=reauth", 200, nil),
    ("another login", 200, "/login?flow_purpose=login", 302, "/home"),
    ("the target itself", 200, "/home/", 500, nil),
])
private func handles(_ name: String, _ status: Int, _ target: String, _ want: Int, _ location: String?) async throws {
    let app = try Hosted(status)
    let response = await app.decide(try app.guards.signedOut(redirectTo: "/home"), target)
    #expect(response.status == want && response.headers["location"] == location)
}

@Test("passes without one after %i", arguments: [401, 500])
private func passesWithoutOneAfter(_ status: Int) async throws {
    let app = try Hosted(status)
    #expect(await app.decide(try app.guards.signedOut(redirectTo: "/home"), "/login").text == "nobody")
}

@Test private func refusesAnotherSite() throws {
    let app = try Hosted(200)
    do {
        _ = try app.guards.signedOut(redirectTo: "//evil.example")
        Issue.record("accepted")
    } catch let error as ZitadelAuthError {
        #expect(error.description == "config_invalid (redirectTo)")
    }
}

private let api = "https://orders.example.com"

private struct BoundVerifier: ZitadelTokenVerifier {
    let claims: ZitadelJSONObject
    func verify(_ token: ZitadelAccessToken, expecting: ZitadelExpectation) async throws -> ZitadelPrincipal {
        try ZitadelV4Dialect().principal(claims, token: token)
    }
}

private struct ProofSetup {
    let sender: ZitadelDPoPSender
    let parts: ZitadelGuardParts
    let checker: ZitadelDPoPChecker
    let expectation: ZitadelExpectation

    init() throws {
        sender = try ZitadelDPoPSender(zitadelFakeSigner())
        let claims = object([
            "sub": "ada", "sid": "s", "auth_time": ZitadelJSON(1_700_000_000),
            "cnf": ["jkt": .string(try sender.thumbprint())],
        ])
        parts = ZitadelGuardParts(dialect: ZitadelV4Dialect(), verifier: BoundVerifier(claims: claims))
        checker = try ZitadelDPoPChecker(replay: ZitadelReplayGuard(try ZitadelMemoryCache()))
        expectation = ZitadelExpectation(
            issuer: try ZitadelIssuer("https://id.example.com"), audiences: [try ZitadelAudience(api)])
    }

    func options(proofs: Bool) throws -> ZitadelRejectOptions {
        ZitadelRejectOptions(
            expectation: expectation, address: proofs ? try ZitadelResourceUrl(api) : nil,
            checkers: proofs ? [checker] : [])
    }

    func request(_ kind: String) async throws -> ZitadelHttpRequest {
        switch kind {
        case "bearer":
            return ZitadelHttpRequest(url: "\(api)/orders", headers: ["authorization": "Bearer at"])
        case "signed":
            return try await sender.prove(
                ZitadelHttpRequest(url: "\(api)/orders"), token: try ZitadelAccessToken("at"), nonce: nil)
        default: return ZitadelHttpRequest(url: "\(api)/orders")
        }
    }
}

private func serve(_ guardian: any ZitadelGuardInterface, _ request: ZitadelHttpRequest) async
    -> ZitadelHttpResponse
{
    await guardian.wrap(request) { _, _ in ZitadelHttpResponse(status: 200) }
}

@Suite private struct ARejectGuardChecksProofs {
    @Test func answers429ToAUserWithTooManyUnexpiredProofs() async throws {
        let setup = try ProofSetup()
        let checker = try ZitadelDPoPChecker(
            replay: ZitadelReplayGuard(try ZitadelMemoryCache()), maxProofsPerUser: 1)
        let guardian = try ZitadelRejectGuard(
            setup.parts,
            ZitadelRejectOptions(
                expectation: setup.expectation, address: try ZitadelResourceUrl(api), checkers: [checker]))
        _ = await serve(guardian, try await setup.request("signed"))
        let response = await serve(guardian, try await setup.request("signed"))
        #expect(response.status == 429)
        #expect(response.headers["retry-after"] == "5")
        #expect(response.headers["www-authenticate"] == nil)
    }

    @Test(arguments: [
        (true, "signed", 200, ""), (true, "bearer", 401, #"DPoP error="invalid_token""#),
        (false, "bearer", 401, #"Bearer error="invalid_token""#),
        (false, "signed", 401, #"Bearer error="invalid_token""#), (true, "none", 401, "DPoP algs="),
    ])
    func answers(_ proofs: Bool, _ kind: String, _ status: Int, _ says: String) async throws {
        let setup = try ProofSetup()
        let guardian = try ZitadelRejectGuard(setup.parts, try setup.options(proofs: proofs))
        let response = await serve(guardian, try await setup.request(kind))
        #expect(response.status == status)
        #expect((response.headers["www-authenticate"] ?? "").hasPrefix(says))
    }

    // A missing checker does not compile.
    @Test("refuses to build with %s", arguments: [
        ("no expectation", false, api, true), ("plain http", true, "http://orders.example.com", true),
        ("no checker", true, api, false),
    ] as [(String, Bool, String, Bool)])
    func refusesToBuildWith(_ name: String, _ expects: Bool, _ address: String, _ checks: Bool) {
        #expect(throws: ZitadelAuthError.self) {
            let setup = try ProofSetup()
            _ = try ZitadelRejectGuard(
                setup.parts,
                ZitadelRejectOptions(
                    expectation: expects ? setup.expectation : nil, address: try ZitadelResourceUrl(address),
                    checkers: checks ? [setup.checker] : []))
        }
    }

    @Test func refusesARoleGuardOfAnAPIToRedirect() async throws {
        let setup = try ProofSetup()
        let guardian = try ZitadelGuards(setup.parts).scope(
            ZitadelScope("a"), try setup.options(proofs: true))
        #expect(await serve(guardian, try await setup.request("bearer")).status == 401)
    }
}

@Suite private struct AllKeepsTheHeadersOfEveryGuard {
    @Test func addsTheHeadersOfBothGuards() async throws {
        let all = try ZitadelAllGuards([
            passing(headers: ["dpop-nonce": "1"]), passing(headers: ["x-other": "1"]),
        ])
        let response = await serve(all, ZitadelHttpRequest(url: url))
        #expect(response.headers["dpop-nonce"] == "1" && response.headers["x-other"] == "1")
    }

    @Test func addsTheHeadersOfAGuardThatIsUsedAgainOnce() async throws {
        let setup = try await Setup()
        let first = passing("a", headers: ["dpop-nonce": "n"])
        let all = try ZitadelAllGuards([
            first, try setup.auth.guards.stepUp(ZitadelAssurance(mfa: true), first: first),
        ])
        #expect(await serve(all, ZitadelHttpRequest(url: url)).headers["dpop-nonce"] == "n")
    }
}

// An option that a guard does not use has no parameter in Swift, so it does not compile.
@Suite private struct GuardOptionsThatTheGuardDoesNotUseAreRefused {
    private func field(_ build: (ZitadelGuards) throws -> Void) async throws -> String? {
        let setup = try await Setup()
        do {
            try build(setup.auth.guards)
            return nil
        } catch { return (error as? ZitadelAuthError)?.description }
    }

    @Test func refusesSignInOnALoginGuardOutsideTheHostedMode() async throws {
        #expect(
            try await field { _ = try $0.login(signIn: ZitadelSignInOptions()) } == "config_invalid (signIn)")
    }

    @Test func refusesSignInInTheGuardPartsOutsideTheHostedMode() async throws {
        let setup = try await Setup()
        var parts = ZitadelGuardParts(dialect: setup.auth.dialect, verifier: setup.auth.tokenVerifier)
        parts.signIn = ZitadelSignInOptions(flowPurpose: "reauth")
        let error = #expect(throws: ZitadelAuthError.self) { _ = try ZitadelGuards(parts) }
        #expect(error?.code == .configInvalid && error?.field == "signIn")
    }

    @Test func acceptsSignInInTheGuardPartsInTheHostedMode() async throws {
        let setup = try await Setup()
        var parts = ZitadelGuardParts(dialect: setup.auth.dialect, verifier: setup.auth.tokenVerifier)
        parts.loginPath = "/login"
        parts.signIn = ZitadelSignInOptions(flowPurpose: "reauth")
        _ = try ZitadelGuards(parts)
    }

    @Test func refusesProblemDetailsOnARoleGuardOfAPage() async throws {
        let found = try await field {
            _ = try $0.role(admin(), ZitadelRejectOptions(problemDetails: true))
        }
        #expect(found == "config_invalid (problemDetails)")
    }

    @Test func refusesProblemDetailsOnAScopeGuardOfAPage() async throws {
        let found = try await field {
            _ = try $0.scope(ZitadelScope("orders:read"), ZitadelRejectOptions(problemDetails: true))
        }
        #expect(found == "config_invalid (problemDetails)")
    }

    @Test func keepsTheOptionsThatAGuardUses() async throws {
        let found = try await field {
            _ = try $0.role(admin(), ZitadelRejectOptions(callers: [.user]), team: ZitadelTeamId("t"))
            _ = try $0.reject(ZitadelRejectOptions(problemDetails: true))
        }
        #expect(found == nil)
    }
}
