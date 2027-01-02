import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let base = "https://app.example.com/auth"

private struct Receiver: ZitadelLogoutReceiver {
    func receive(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse { ZitadelHttpResponse(status: 200) }
}

private struct Setup {
    let issuer = ZitadelFakeIssuer()
    let auth: ZitadelAuth
    let routes: ZitadelRouteHandler
    let cookie: String

    init() async throws {
        auth = try ZitadelAuth(
            issuer.config(), options: ZitadelAuthOptions(services: issuer.services, dialect: ZitadelV4Dialect()))
        routes = try auth.routes()
        cookie = try await auth.sessions.save(try zitadelFakeUserSession(clock: issuer.clock))
            .map { String($0.prefix { $0 != ";" }) }.joined(separator: "; ")
    }

    func get(_ path: String, _ headers: ZitadelHeaders = [:]) async -> ZitadelHttpResponse {
        await routes.handle(ZitadelHttpRequest(url: base + path, headers: headers))
    }

    func start(_ query: String = "") async throws -> (ZitadelURL, ZitadelHttpResponse) {
        let response = await get("/login\(query)")
        return (try #require(ZitadelURL(response.headers["location"] ?? "")), response)
    }
}

private func cookie(_ response: ZitadelHttpResponse) -> String {
    String(response.headers.values("set-cookie").first?.prefix { $0 != ";" } ?? "")
}

// A receiver without a handler does not compile.
@Suite private struct RouteConfiguration {
    @Test("refuses a receiver %s", arguments: [("at a path that is not below the base", "/a"), ("at a pattern", "{x}")])
    func refusesAReceiverAt(_ title: String, _ name: String) async throws {
        let auth = try await Setup().auth
        do {
            _ = try ZitadelRouteHandler(
                redirectURL: "\(base)/callback", logout: auth.logout, receivers: [name: Receiver()])
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.description == "config_invalid (logoutReceivers)")
        }
    }

    @Test func startsAndFinishesALogin() async throws {
        let setup = try await Setup()
        let (location, start) = try await setup.start("?return_to=/orders")
        #expect(start.status == 302)
        setup.issuer.nonce = location.queryValue("nonce")
        let state = try #require(location.queryValue("state"))
        let done = await setup.get("/callback?code=c&state=\(state)", ["cookie": cookie(start)])
        #expect(done.status == 303 && done.headers["location"] == "/orders")
    }

    @Test func passesTheLoginHintOn() async throws {
        let (location, _) = try await Setup().start("?login_hint=a@b.c")
        #expect(location.queryValue("login_hint") == "a@b.c")
    }

    @Test func logsOutOnPOSTFromItsOwnOriginOnly() async throws {
        let setup = try await Setup()
        func post(_ origin: String) async -> Int {
            await setup.routes.handle(
                ZitadelHttpRequest(
                    method: "POST", url: "\(base)/logout", headers: ["cookie": setup.cookie, "origin": origin])
            ).status
        }
        #expect(await post("https://evil.example") == 403)
        #expect(await post("https://app.example.com") == 303)
        #expect(await setup.get("/logout", ["cookie": setup.cookie]).status == 404)
    }

    @Test func refusesALogoutOfAnotherSiteOfTheSameDomain() async throws {
        let setup = try await Setup()
        let out = await setup.routes.handle(
            ZitadelHttpRequest(
                method: "POST", url: "\(base)/logout",
                headers: ["cookie": setup.cookie, "sec-fetch-site": "same-site"]))
        #expect(out.status == 403)
    }

    @Test func startsALoginForTheNamedTeam() async throws {
        let (_, start) = try await Setup().start("?team=t9")
        #expect(start.headers["location"]?.contains("urn%3Azitadel%3Aiam%3Aorg%3Aid%3At9") == true)
    }

    @Test func startsALoginForTheNamedResource() async throws {
        let (location, _) = try await Setup().start("?resource=https%3A%2F%2Fapi.example.com")
        #expect(location.queryItems.filter { $0.0 == "resource" }.map(\.1) == ["https://api.example.com"])
    }

    @Test func mapsABadResourceTo400() async throws {
        #expect(try await Setup().get("/login?resource=nope").status == 400)
    }

    @Test func mapsABadCallbackTo400() async throws {
        #expect(try await Setup().get("/callback?state=x").status == 400)
    }

    @Test func answersARefusedLoginWith403() async throws {
        let setup = try await Setup()
        let (location, start) = try await setup.start()
        let state = try #require(location.queryValue("state"))
        let refused = await setup.get("/callback?error=access_denied&state=\(state)", ["cookie": cookie(start)])
        #expect(refused.status == 403)
    }
}

@Suite private struct SessionMiddleware {
    private func handle(
        _ setup: Setup, signedIn: Bool = true,
        _ next: (ZitadelHttpRequest, ZitadelGuardContext) async throws -> ZitadelHttpResponse
    ) async throws -> ZitadelHttpResponse {
        let headers: ZitadelHeaders = signedIn ? ["cookie": setup.cookie] : [:]
        return try await setup.auth.middleware().handle(
            ZitadelHttpRequest(url: "https://app.example.com/", headers: headers), next: next)
    }

    private func page(_ text: String) -> ZitadelHttpResponse {
        ZitadelHttpResponse(status: 200, body: Data(text.utf8))
    }

    @Test func runsTheHandlerOnceAndLetsItsErrorsThrough() async throws {
        let setup = try await Setup()
        var calls = 0
        await #expect(throws: ZitadelAuthError.self) {
            _ = try await handle(setup) { _, _ in
                calls += 1
                throw ZitadelAuthError(.renewalRefused)
            }
        }
        #expect(calls == 1)
    }

    @Test func handsTheSessionToTheHandler() async throws {
        let response = try await handle(try await Setup()) { _, context in
            page(context.session?.userId.value ?? "")
        }
        #expect(response.text == "user-1")
    }

    @Test func handsTheCallerToTheHandler() async throws {
        let response = try await handle(try await Setup()) { _, context in page(context.principal?.id.value ?? "") }
        #expect(response.text == "user-1")
    }

    @Test func namesNoCallerAfterARefusedRenewalOfAnExpiredToken() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/token") { .json(["error": "invalid_grant"], status: 400) }
        var user = try zitadelFakeUserSession(clock: setup.issuer.clock)
        user.tokens = ZitadelTokenSet(
            accessToken: try ZitadelAccessToken("fake-access-token"),
            expiresAt: setup.issuer.clock.now().addingTimeInterval(-61),
            refreshToken: try ZitadelRefreshToken("r"))
        let cookie = try await setup.auth.sessions.save(user)
            .map { String($0.prefix { $0 != ";" }) }.joined(separator: "; ")
        let response = try await setup.auth.middleware().handle(
            ZitadelHttpRequest(url: "https://app.example.com/", headers: ["cookie": cookie])
        ) { _, context in
            page("\(context.principal?.id.value ?? "none"),\(context.session?.userId.value ?? "none")")
        }
        #expect(response.text == "none,user-1")
    }

    @Test func passesARequestWithoutASessionOn() async throws {
        let response = try await handle(try await Setup(), signedIn: false) { _, context in
            page(context.session == nil ? "none" : "some")
        }
        #expect(response.text == "none")
    }

    @Test func hidesTheSessionAndTheCallerFromACrossSiteWrite() async throws {
        let setup = try await Setup()
        let request = ZitadelHttpRequest(
            method: "POST", url: "https://app.example.com/",
            headers: ["cookie": setup.cookie, "sec-fetch-site": "cross-site"])
        let response = try await setup.auth.middleware().handle(request) { _, context in
            page("\(context.principal?.id.value ?? "none"),\(context.session?.userId.value ?? "none")")
        }
        #expect(response.text == "none,none")
    }
}

@Suite private struct ARequestHasOneCaller {
    private let url = "https://app.example.com/orders"

    private struct Instances {
        let setup: Setup
        let other: ZitadelAuth
        let resource: ZitadelProtectedResource
        let bearer: String

        init() async throws {
            setup = try await Setup()
            var config = try setup.issuer.config()
            config.secrets = [try ZitadelSecret("another-secret-another-secret-another")]
            other = try ZitadelAuth(
                config,
                options: ZitadelAuthOptions(services: setup.issuer.services))
            resource = try setup.auth.resource(
                ZitadelResourceUrl("https://app.example.com"),
                options: ZitadelProtectedResourceOptions(audiences: [try ZitadelAudience(setup.issuer.clientId)]))
            bearer = try await setup.issuer.token(
                ZitadelJSONObject([("sub", .string("bob")), ("aud", .string(setup.issuer.clientId))]))
        }
    }

    private func request(_ cookie: String, _ bearer: String) -> ZitadelHttpRequest {
        ZitadelHttpRequest(url: url, headers: ["cookie": cookie, "authorization": "Bearer \(bearer)"])
    }

    private func seen(_ context: ZitadelGuardContext) -> ZitadelHttpResponse {
        let text = "\(context.principal?.id.value ?? "none"),\(context.session?.userId.value ?? "none")"
        return ZitadelHttpResponse(status: 200, body: Data(text.utf8))
    }

    @Test func leavesTheCookieOutBehindTheGuardsOfTwoInstances() async throws {
        let found = try await Instances()
        let second = try found.other.resource(
            ZitadelResourceUrl("https://app.example.com"),
            options: ZitadelProtectedResourceOptions(audiences: [try ZitadelAudience(found.setup.issuer.clientId)]))
        let middleware = try found.setup.auth.middleware()
        let response = try await found.resource.wrap(request(found.setup.cookie, found.bearer)) {
            outer, _ in
            try await second.wrap(outer) { inner, _ in
                try await middleware.handle(inner) { _, context in seen(context) }
            }
        }
        #expect(response.status == 200 && response.text == "bob,none")
    }

    @Test func handsTheHandlerTheTokenCallerNextToASessionOfAnotherUser() async throws {
        let found = try await Instances()
        let middleware = try found.setup.auth.middleware()
        let response = try await found.resource.wrap(request(found.setup.cookie, found.bearer)) {
            outer, _ in
            try await middleware.handle(outer) { _, context in seen(context) }
        }
        #expect(response.status == 200 && response.text == "bob,none")
    }

    @Test func refusesABadTokenNextToAGoodCookieBehindTheSessionMiddleware() async throws {
        let found = try await Instances()
        let middleware = try found.setup.auth.middleware()
        let headers: ZitadelHeaders = ["cookie": found.setup.cookie, "authorization": "Bearer nonsense"]
        let response = try await found.setup.auth.guards.login().wrap(ZitadelHttpRequest(url: url, headers: headers)) {
            outer, _ in
            try await middleware.handle(outer) { _, context in seen(context) }
        }
        #expect(response.status == 401)
    }

    @Test func doesNotExposeTheFirstSessionToAnotherInstanceBehindAllGuards() async throws {
        let found = try await Instances()
        let all = try ZitadelAllGuards([
            try found.other.guards.signedOut(redirectTo: "/home"), try found.setup.auth.guards.login(),
        ])
        let middleware = try found.other.middleware()
        let response = try await all.wrap(
            ZitadelHttpRequest(url: url, headers: ["cookie": found.setup.cookie])
        ) { outer, _ in
            try await middleware.handle(outer) { _, context in seen(context) }
        }
        #expect(response.text == "none,none")
    }

    @Test func refusesTwoInstancesThatFindDifferentCallers() async throws {
        let setup = try await Setup()
        let ada = try ZitadelAuth(
            try setup.issuer.config(),
            options: ZitadelAuthOptions(
                services: setup.issuer.services, tokenVerifier: Accepting(principal: caller("ada"))))
        let bob = try ZitadelAuth(
            try setup.issuer.config(),
            options: ZitadelAuthOptions(
                services: setup.issuer.services, tokenVerifier: Accepting(principal: caller("bob"))))
        let audiences = ZitadelProtectedResourceOptions(audiences: [try ZitadelAudience(setup.issuer.clientId)])
        let first = try ada.resource(try ZitadelResourceUrl("https://app.example.com"), options: audiences)
        let second = try bob.resource(try ZitadelResourceUrl("https://app.example.com"), options: audiences)
        let headers = ZitadelHeaders([("authorization", "Bearer at")])
        let response = await first.wrap(ZitadelHttpRequest(url: url, headers: headers)) { outer, _ in
            await second.wrap(outer) { _, _ in ZitadelHttpResponse(status: 200) }
        }
        #expect(response.status == 403)
    }

    @Test func doesNotRunTheHandlerBehindTheSessionMiddlewareOfAnotherInstance() async throws {
        let found = try await Instances()
        let resource = try found.other.resource(
            ZitadelResourceUrl("https://app.example.com"),
            options: ZitadelProtectedResourceOptions(audiences: [try ZitadelAudience(found.setup.issuer.clientId)]))
        let middleware = try found.other.middleware()
        let login = try found.setup.auth.guards.login()
        let response = try await login.wrap(request(found.setup.cookie, found.bearer)) { outer, _ in
            try await middleware.handle(outer) { inner, _ in
                try await resource.wrap(inner) { _, _ in ZitadelHttpResponse(status: 200, body: Data("ran".utf8)) }
            }
        }
        #expect(response.text != "ran")
    }

    @Test func answers401ToATokenAtTheLoginGuardOfAnotherInstance() async throws {
        let found = try await Instances()
        let middleware = try found.other.middleware()
        let resource = found.resource
        let response = try await found.setup.auth.guards.login().wrap(request(found.setup.cookie, found.bearer)) {
            outer, _ in
            try await middleware.handle(outer) { inner, _ in
                try await resource.wrap(inner) { _, context in seen(context) }
            }
        }
        #expect(response.status == 401)
    }
}

private final class Calls: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var all: [String] { lock.withLock { found } }
    func add(_ url: String) { lock.withLock { found.append(url) } }
}

// An application of the hosted mode behind the middleware, whose server answers each
// probe with the status.
private struct Hosted {
    let auth: ZitadelAuth
    let calls = Calls()

    init(_ status: Int) throws {
        let calls = calls
        let http = ZitadelClosureHttpClient {
            calls.add($0.url)
            return .json(["session_id": "s", "project_id": "abc", "user_id": "ada"], status: status)
        }
        auth = try ZitadelAuth(
            ZitadelAuthConfig(
                issuer: try ZitadelIssuer("https://id.example.com"), projectId: try ZitadelProjectId("abc"),
                projectSecret: try ZitadelSecret("x")),
            options: ZitadelAuthOptions(services: ZitadelServices(http: http)))
    }

    func visit(_ path: String, _ name: String, guarded: Bool = false) async throws -> ZitadelHttpResponse {
        let request = ZitadelHttpRequest(url: "https://app.example.com\(path)", headers: ["cookie": "\(name)=tok"])
        let guardian = try auth.guards.login()
        return try await auth.middleware().handle(request) { passed, context in
            let page = ZitadelHttpResponse(status: 200, body: Data("page".utf8))
            if !guarded { return page }
            switch await guardian.decide(passed, context: context) {
            case .proceed: return page
            case .redirect(let found): return .redirect(found.location)
            case .refuse(let refused): return refused.response
            }
        }
    }
}

@Test private func keepsTheCookie() async throws {
    let response = try await Hosted(500).visit("/", "__Host-zitadel_session_abc")
    #expect(response.text == "page" && response.headers.values("set-cookie").isEmpty)
}

@Test("answers %i of the server with %i", arguments: [(200, 200, 0), (401, 302, 1), (500, 503, 0)])
private func answersOfTheServerWith(_ status: Int, _ want: Int, _ cookies: Int) async throws {
    let hosted = try Hosted(status)
    let response = try await hosted.visit("/a", "__Host-zitadel_session_abc", guarded: true)
    #expect(response.status == want)
    #expect(response.headers.values("set-cookie").count == cookies)
    #expect(hosted.calls.all.count == 1)
    if cookies > 0 { #expect(response.headers["cache-control"] == "private, no-store") }
}

@Test("sets the cookie once, guarded: %s", arguments: [false, true])
private func setsTheCookieOnceGuarded(_ guarded: Bool) async throws {
    let response = try await Hosted(200).visit("/", "__Host-zitadel_session", guarded: guarded)
    #expect(response.headers.values("set-cookie").count == 1)
    #expect(response.headers["cache-control"] == "private, no-store")
}

@Test("asks nothing for %s", arguments: [
    "/__nextgen/api/v1/x", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc", "/auth/logout",
])
private func asksNothingFor(_ path: String) async throws {
    let hosted = try Hosted(200)
    _ = try await hosted.visit(path, "__Host-zitadel_session")
    #expect(hosted.calls.all.isEmpty)
}

@Suite private struct ASessionMiddlewareOfAnotherInstance {
    @Test func doesNotTakeTheCallerOfThisOne() async throws {
        let setup = try await Setup()
        var config = try setup.issuer.config()
        config.secrets = [try ZitadelSecret("another-secret-another-secret-another")]
        let other = try ZitadelAuth(config, options: ZitadelAuthOptions(services: setup.issuer.services))
        let login = try setup.auth.guards.login()
        let middleware = try other.middleware()
        let headers = ZitadelHeaders([("cookie", setup.cookie)])
        let response = try await login.wrap(ZitadelHttpRequest(url: "https://app.example.com/orders", headers: headers)) {
            request, _ in
            try await middleware.handle(request) { _, context in
                ZitadelHttpResponse(
                    status: 200,
                    body: Data("\(context.principal?.id.value ?? "undefined"),\(context.session?.userId.value ?? "undefined")".utf8))
            }
        }
        #expect(response.text == "undefined,undefined")
    }
}

@Suite private struct ATokenDecidesOverTheCookie {
    @Test func refusesABadTokenNextToAGoodCookieAndDoesNotRunTheHandler() async throws {
        let setup = try await Setup()
        let middleware = try setup.auth.middleware()
        let login = try setup.auth.guards.login()
        let ran = Calls()
        let headers: ZitadelHeaders = ["cookie": setup.cookie, "authorization": "Bearer nonsense"]
        let response = try await middleware.handle(ZitadelHttpRequest(url: "https://app.example.com/orders", headers: headers)) {
            request, _ in
            await login.wrap(request) { _, _ in
                ran.add("ran")
                return ZitadelHttpResponse(status: 200)
            }
        }
        #expect(ran.all.isEmpty)
        #expect(response.status != 200)
    }

    @Test func doesNotUseTheCookieOfALoginGuardNextToAValidToken() async throws {
        let setup = try await Setup()
        let token = try await setup.issuer.token(
            ZitadelJSONObject([("sub", .string("bob")), ("aud", .string(setup.issuer.clientId))]))
        let login = try setup.auth.guards.login()
        let ran = Calls()
        let headers: ZitadelHeaders = ["cookie": setup.cookie, "authorization": "Bearer \(token)"]
        _ = await login.wrap(ZitadelHttpRequest(url: "https://app.example.com/orders", headers: headers)) { _, _ in
            ran.add("ran")
            return ZitadelHttpResponse(status: 200)
        }
        #expect(ran.all.isEmpty)
    }
}

private func object(_ value: ZitadelJSON) -> ZitadelJSONObject { value.object ?? ZitadelJSONObject() }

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
