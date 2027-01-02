import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let app = "https://app.example.com"

// The routes of an application with a protected page, and a browser with a jar.
private final class Browser: @unchecked Sendable {
    let issuer = ZitadelFakeIssuer()
    let auth: ZitadelAuth
    private let routes: ZitadelRouteHandler
    private var jar: [String: String] = [:]

    init(stored: Bool = false) throws {
        var options = ZitadelAuthOptions(services: issuer.services)
        if stored {
            options.sessionSource = ZitadelStoredSession(
                store: ZitadelMemoryStore(), sealer: try ZitadelSealer([try ZitadelSecret(zitadelTestSecret)]),
                lifetime: ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400))
        }
        auth = try ZitadelAuth(issuer.config(), options: options)
        routes = try auth.routes()
    }

    func send(_ url: String, method: String = "GET", headers: ZitadelHeaders = [:], body: String = "")
        async throws -> ZitadelHttpResponse
    {
        var headers = headers
        if !headers.contains("accept") { headers.set("accept", "text/html") }
        headers.set("cookie", jar.map { "\($0.key)=\($0.value)" }.joined(separator: "; "))
        let request = ZitadelHttpRequest(method: method, url: url, headers: headers, body: Data(body.utf8))
        let response: ZitadelHttpResponse
        if url.hasPrefix(issuer.issuer) {
            response = try await issuer.send(request)
        } else if request.address?.path == "/orders" {
            response = try await auth.guards.login().wrap(request) { _, context in
                ZitadelHttpResponse(status: 200, body: Data("orders of \(context.session?.userId.value ?? "")".utf8))
            }
        } else {
            response = await routes.handle(request)
        }
        for line in response.headers.values("set-cookie") {
            let pair = line.prefix { $0 != ";" }.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
            jar[String(pair[0])] = line.lowercased().contains("max-age=0") ? nil : String(pair[1])
        }
        return response
    }

    func follow(_ url: String) async throws -> ZitadelHttpResponse {
        var response = try await send(url)
        while let location = response.headers["location"] {
            response = try await send(location.hasPrefix("/") ? app + location : location)
        }
        return response
    }

    func logOut() async throws -> ZitadelHttpResponse {
        try await send(
            "\(app)/auth/logout", method: "POST",
            headers: ["content-type": "application/x-www-form-urlencoded"], body: "return_to=%2Fbye")
    }
}

private let handWrittenMetadata: [(String, String?)] = [
    ("https://other.example", "https://a/k"), ("https://issuer.example.com", nil),
]

private func apiOnly(_ issuer: ZitadelFakeIssuer) throws -> ZitadelAuthConfig {
    var config = try issuer.config()
    config.redirectURL = nil
    config.secrets = nil
    config.lifetime = nil
    return config
}

private func refusedField(_ work: () throws -> Void) -> String? {
    do {
        try work()
        return nil
    } catch { return (error as? ZitadelAuthError)?.description }
}

private struct OwnCredential: ZitadelCredential {
    func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest { request }
}

@Suite private struct Configuration {
    private let issuer = ZitadelFakeIssuer()

    private func auth(_ config: ZitadelAuthConfig? = nil) throws -> ZitadelAuth {
        try ZitadelAuth(config ?? issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    }

    @Test func givesItsCacheAndClockNotItsTransport() throws {
        let auth = try auth()
        #expect(auth.clock as AnyObject === issuer.clock)
        #expect(auth.cache is ZitadelCache)
        #expect(!Mirror(reflecting: auth).children.contains { $0.label == "http" })
    }

    @Test func makesNoCallWhenItIsBuilt() throws {
        _ = try auth()
        #expect(issuer.requests.isEmpty)
    }

    @Test func readsMetadataAndKeysWhenAsked() async throws {
        try await auth().ready()
        #expect(issuer.requests.map(\.url.path) == ["/.well-known/openid-configuration", "/keys"])
    }

    @Test func refusesASecretAndACredentialTogether() throws {
        var config = try issuer.config()
        config.clientSecret = try ZitadelSecret("s")
        #expect(
            refusedField {
                _ = try ZitadelAuth(config, options: ZitadelAuthOptions(credential: OwnCredential()))
            } == "config_invalid (clientSecret, credential)")
    }

    @Test(arguments: handWrittenMetadata) func refusesTheHandWrittenMetadata(_ server: String, _ keys: String?) {
        let metadata = ZitadelServerMetadata(issuer: server, tokenEndpoint: "https://a/t", keysURL: keys)
        #expect(
            refusedField {
                _ = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(serverMetadata: metadata))
            } == "config_invalid (serverMetadata)")
    }

    @Test(arguments: [
        "http://consent.example.com", "https://consent.example.com/path", "https://u@consent.example.com",
        "not a url",
    ])
    func refusesAConsentOriginThatIsNotAnHttpsOrigin(_ origin: String) throws {
        #expect(
            refusedField {
                _ = try ZitadelAuth(
                    issuer.config(), options: ZitadelAuthOptions(services: issuer.services, consentOrigins: [origin]))
            } == "config_invalid (consentOrigins)")
    }

    @Test func refusesAMissingIssuer() {
        #expect(refusedField { _ = try ZitadelIssuer("") } == "config_invalid (issuer)")
    }

    @Test func refusesAPlainHttpRedirectAddress() throws {
        var config = try issuer.config()
        config.redirectURL = "http://app.example.com/cb"
        #expect(refusedField { _ = try ZitadelAuth(config) } == "config_invalid (redirectUrl)")
    }

    @Test func worksAsAnAPIWithoutWebSettings() async throws {
        let auth = try auth(apiOnly(issuer))
        #expect(refusedField { _ = try auth.logout } == "config_invalid (redirectUrl)")
        await #expect(throws: ZitadelAuthError.self) { _ = try await auth.login.start() }
        _ = try auth.resource(ZitadelResourceUrl("https://a.example"))
    }

    @Test func protectsAnAPIWithoutAClientID() throws {
        var config = try apiOnly(issuer)
        config.clientId = nil
        _ = try auth(config).resource(ZitadelResourceUrl("https://a.example"))
    }

    @Test func refusesAServiceTokenWithoutAClientID() async throws {
        var config = try apiOnly(issuer)
        config.clientId = nil
        let error = await #expect(throws: ZitadelAuthError.self) {
            try await auth(config).tokens.service().token()
        }
        #expect(error?.description == "config_invalid (clientId)")
        #expect(!issuer.requests.contains { $0.url.path == "/token" })
    }

    @Test func hasNoSessionsWithoutWebSettings() throws {
        let auth = try auth(apiOnly(issuer))
        #expect(refusedField { _ = try auth.sessions } == "config_invalid (redirectUrl)")
        #expect(refusedField { _ = try auth.middleware() } == "config_invalid (redirectUrl)")
    }

    @Test func hasADefaultGuardWithoutWebSettings() async throws {
        let auth = try auth(apiOnly(issuer))
        let response = await auth.defaultGuard.wrap(ZitadelHttpRequest(url: "\(app)/orders")) { _, _ in
            ZitadelHttpResponse(status: 200)
        }
        #expect(response.status == 401)
    }
}

private func ownClient(_ answer: @escaping @Sendable (ZitadelHttpRequest) -> ZitadelHttpResponse)
    throws -> ZitadelHostedSession
{
    ZitadelHostedSession(
        projectId: try ZitadelProjectId("proj-1"),
        projectSecret: try ZitadelSecret(String(repeating: "p", count: 32)),
        http: ZitadelClosureHttpClient { answer($0) })
}

private final class Seen: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var all: [String] { lock.withLock { found } }
    func add(_ value: String) { lock.withLock { found.append(value) } }
}

@Suite private struct LoginAndLogoutThroughTheRoutes {
    @Test func logsInToReachTheProtectedPage() async throws {
        let browser = try Browser()
        #expect(try await browser.follow("\(app)/orders").text == "orders of user-1")
    }

    @Test func logsOutAtTheServerAndRevokesTheTokens() async throws {
        let browser = try Browser()
        _ = try await browser.follow("\(app)/orders")
        let out = try await browser.logOut()
        #expect(out.status == 303 && ZitadelURL(out.headers["location"]!)?.path == "/logout")
        #expect(!browser.issuer.revoked.isEmpty)
    }

    @Test func returnsFromTheLogoutToTheNamedPageLoggedOut() async throws {
        let browser = try Browser()
        _ = try await browser.follow("\(app)/orders")
        let out = try await browser.logOut()
        let state = try #require(ZitadelURL(out.headers["location"]!)?.queryValue("state"))
        let back = try await browser.send(
            "\(app)/auth/logout/callback?\(ZitadelForm.encode([("state", state)]))")
        #expect(back.status == 303 && back.headers["location"] == "/bye")
        #expect(try await browser.send("\(app)/orders").status == 302)
    }

    @Test func servesTheReservedPathAndHasNoLoginRoute() async throws {
        let issuer = ZitadelFakeIssuer()
        let seen = Seen()
        let source = try ownClient {
            seen.add($0.url)
            return ZitadelHttpResponse(status: 200)
        }
        let routes = try ZitadelAuth(
            issuer.config(), options: ZitadelAuthOptions(services: issuer.services, sessionSource: source)
        ).routes()
        #expect(await routes.handle(ZitadelHttpRequest(url: "\(app)/__nextgen/api/v1/x")).status == 200)
        #expect(await routes.handle(ZitadelHttpRequest(url: "\(app)/auth/login")).status == 404)
        #expect(seen.all == ["\(issuer.issuer)/api/v1/x"])
    }

    @Test func logsOutWithoutACallToTheEndSessionEndpoint() async throws {
        let issuer = ZitadelFakeIssuer()
        let source = try ownClient {
            $0.url.hasSuffix("/csrf")
                ? .json(["csrf_token": "c"])
                : .json(["session_id": "s", "project_id": "proj-1", "user_id": "u"])
        }
        let auth = try ZitadelAuth(
            issuer.config(), options: ZitadelAuthOptions(services: issuer.services, sessionSource: source))
        let found = try await auth.logout.start(
            ZitadelHttpRequest(
                url: "\(app)/auth/logout", headers: ["cookie": "__Host-zitadel_session_proj-1=t"]))
        #expect(found.location == "/")
    }
}

@Test private func AnswersACrossSiteLogoutWith403() async throws {
    let browser = try Browser()
    let out = try await browser.send(
        "\(app)/auth/logout", method: "POST", headers: ["sec-fetch-site": "cross-site"])
    #expect(out.status == 403)
}

@Test(
    arguments: [
        ("/auth/login", "GET", 302), ("/auth/callback", "GET", 400), ("/auth/logout", "POST", 303),
        ("/auth/logout/callback", "GET", 400), ("/auth/backchannel-logout", "POST", 400),
    ] as [(String, String, Int)])
private func servesTheRouteWithItsStatus(_ path: String, _ method: String, _ status: Int) async throws {
    let browser = try Browser(stored: true)
    #expect(try await browser.send("\(app)\(path)", method: method).status == status)
}

private let orders = "https://orders.example.com"

@Suite private struct ProtectedAPI {
    private func verified() async throws -> (ZitadelAuth, ZitadelPrincipal) {
        let browser = try Browser()
        let auth = browser.auth
        try await auth.ready()
        let user = ZitadelFakeUser.named("ada").inTeam(try ZitadelTeamId("acme"))
            .withRole(try ZitadelRole("admin"))
        let token = try ZitadelAccessToken(try await browser.issuer.token(user, audience: orders))
        let principal = try await auth.tokenVerifier.verify(
            token, expecting: try auth.resource(ZitadelResourceUrl(orders)).expectation)
        return (auth, principal)
    }

    @Test func verifiesATokenOfTheAPI() async throws {
        #expect(try await verified().1.id.value == "ada")
    }

    @Test func refusesAnActionThatNoDeciderAnswers() async throws {
        let (auth, principal) = try await verified()
        let object = try ZitadelObjectRef("d", "1")
        let code = await errorCode {
            _ = try await auth.canAll(principal, .action(ZitadelAction("view")), objects: [object])
        }
        #expect(code == "config_invalid")
    }

    @Test func buildsAStepUpGuard() async throws {
        _ = try await verified().0.guards.stepUp(ZitadelAssurance(mfa: true))
    }
}

// Allows the object "a" only.
private struct OnlyA: ZitadelDecider {
    func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        questions.map { ZitadelAnswer(allowed: $0.object?.id == "a") }
    }
}

private struct Decided {
    let auth: ZitadelAuth
    let principal: ZitadelPrincipal
    let view: ZitadelSubject
    let a: ZitadelObjectRef
    let b: ZitadelObjectRef

    init() throws {
        let issuer = ZitadelFakeIssuer()
        auth = try ZitadelAuth(
            issuer.config(), options: ZitadelAuthOptions(services: issuer.services, decider: OnlyA()))
        principal = try zitadelFakeUserSession(clock: issuer.clock).principal(auth.dialect)
        view = .action(try ZitadelAction("view"))
        a = try ZitadelObjectRef("doc", "a")
        b = try ZitadelObjectRef("doc", "b")
    }
}

@Test private func AnswersTrueOrFalseAndDecideGivesTheWholeAnswer() async throws {
    let all = try Decided()
    #expect(try await all.auth.can(all.principal, all.view, object: all.a))
    #expect(try await !all.auth.can(all.principal, all.view, object: all.b))
    #expect(try await !all.auth.decide(all.principal, all.view, object: all.b).allowed)
}

@Test private func AnswersFalseForOneRefusedObjectAndDecideAllKeepsTheOrder() async throws {
    let all = try Decided()
    #expect(try await all.auth.canAll(all.principal, all.view, objects: [all.a]))
    #expect(try await !all.auth.canAll(all.principal, all.view, objects: [all.a, all.b]))
    #expect(try await all.auth.canAll(all.principal, all.view, objects: []))
    let answers = try await all.auth.decideAll(all.principal, all.view, objects: [all.a, all.b])
    #expect(answers.map(\.allowed) == [true, false])
}

// An application of the hosted mode from the environment, with a server that signs ada
// in until the session ends.
private final class HostedServer: @unchecked Sendable {
    private let lock = NSLock()
    private var ended = false

    func answer(_ request: ZitadelHttpRequest) -> ZitadelHttpResponse {
        lock.lock()
        defer { lock.unlock() }
        if ended || request.headers["cookie"] != "__Host-zitadel_session=tok" {
            return ZitadelHttpResponse(status: 401)
        }
        if request.method == "DELETE" {
            ended = request.headers["x-zitadel-csrf"] == "c"
            return ZitadelHttpResponse(status: 204)
        }
        return request.url.hasSuffix("/csrf")
            ? .json(["csrf_token": "c"])
            : .json(["session_id": "s", "project_id": "abc", "user_id": "ada"])
    }
}

private struct HostedApp {
    let auth: ZitadelAuth

    init() throws {
        let config = try ZitadelAuthConfig.fromEnv([
            "ZITADEL_URL": "https://id.example.com", "ZITADEL_PROJECT_ID": "abc", "ZITADEL_PROJECT_SECRET": "s",
        ])
        let server = HostedServer()
        let http = ZitadelClosureHttpClient { server.answer($0) }
        auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: ZitadelServices(http: http)))
    }

    func send(_ path: String, cookie: String = "tok", method: String = "GET") async throws -> ZitadelHttpResponse {
        let request = ZitadelHttpRequest(
            method: method, url: app + path,
            headers: [
                "cookie": "__Host-zitadel_session_abc=\(cookie)", "sec-fetch-site": "same-origin",
                "accept": "text/html",
            ])
        if path != "/orders" { return try await auth.routes().handle(request) }
        return try await auth.guards.login().wrap(request) { _, context in
            .json(try await auth.me(context.session)!.profile())
        }
    }
}

@Test private func IsReadyWithoutACallAndProtectsAPage() async throws {
    let hosted = try HostedApp()
    try await hosted.auth.ready()
    #expect(try await hosted.send("/orders", cookie: "other").headers["location"] == "/login?next=%2Forders")
    let page = try await hosted.send("/orders")
    #expect(try ZitadelJSON.parse(page.body)["user_id"]?.string == "ada")
}

@Test(arguments: ["/auth/login", "/auth/callback", "/auth/logout/callback", "/auth/backchannel-logout"])
private func ServesNoRoute(_ path: String) async throws {
    #expect(try await HostedApp().send(path).status == 404)
}

@Test private func HasNoReadsWithoutOne() throws {
    #expect(try HostedApp().auth.me(nil) == nil)
}

@Suite private struct AHostedLogoutEndsTheSessionThroughTheRoute {
    @Test func endsItAtZitadel() async throws {
        let hosted = try HostedApp()
        let response = try await hosted.send("/auth/logout", method: "POST")
        #expect(response.status == 303 && response.headers["location"] == "/")
        #expect(response.headers.values("set-cookie").count == 1)
        #expect(try await hosted.send("/orders").status == 302)
    }

    @Test func refusesAFormOfAnotherSite() async throws {
        let response = try await HostedApp().auth.routes().handle(
            ZitadelHttpRequest(
                method: "POST", url: "\(app)/auth/logout", headers: ["origin": "https://evil.example"]))
        #expect(response.status == 403)
    }
}

@Test private func Answers401WithoutARedirect() async throws {
    let guarded = try HostedApp().auth.guards.stepUp(ZitadelAssurance(mfa: true))
    let response = await guarded.wrap(
        ZitadelHttpRequest(
            url: "\(app)/a", headers: ["cookie": "__Host-zitadel_session_abc=tok", "accept": "text/html"])
    ) { _, _ in ZitadelHttpResponse(status: 200) }
    #expect(response.status == 401 && response.headers["location"] == nil)
}

@Test private func NamesTheTeam() async throws {
    let auth = try HostedApp().auth
    let sessions = try auth.sessions
    let session = try #require(
        try await sessions.load(
            ZitadelHttpRequest(url: "\(app)/a", headers: ["cookie": "__Host-zitadel_session_abc=tok"])))
    do {
        _ = try sessions.switchTeam(session, to: ZitadelTeamId("acme"))
        Issue.record("switched")
    } catch let error as ZitadelAuthError {
        #expect(error.loginURL == "\(app)/login?next=%2F&team_id=acme")
    }
}

@Test private func keepsTheOldKeysUntilTheNewAddressHasAUsableSet() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    let address = try ZitadelResourceUrl("https://orders.example.com")
    let resource = try auth.resource(address)
    let other = zitadelFakeSigner(keyId: "b")
    let base = issuer.issuer
    let claims: @Sendable () -> ZitadelJSONObject = {
        let now = Int(issuer.clock.now().timeIntervalSince1970)
        return ZitadelJSONObject([
            ("iss", .string(base)), ("sub", .string("ada")), ("client_id", .string("c")),
            ("jti", .string("\(now)")), ("aud", .string("https://orders.example.com")),
            ("iat", ZitadelJSON(now)), ("exp", ZitadelJSON(now + 300)),
        ])
    }
    func rotated() async throws -> String {
        try await ZitadelJwt(clock: issuer.clock).sign(
            .object(claims()), signer: other, header: ZitadelJSONObject([("typ", .string("at+jwt"))]))
    }
    func verify(_ token: String) async -> String? {
        await errorCode {
            _ = try await auth.tokenVerifier.verify(
                ZitadelAccessToken(token), expecting: resource.expectation)
        }
    }
    #expect(await verify(try await issuer.token(claims())) == nil)

    issuer.answer("/.well-known/openid-configuration") {
        .json([
            "issuer": .string(base), "token_endpoint": .string("\(base)/token"),
            "jwks_uri": .string("\(base)/moved"),
        ])
    }
    issuer.answer("/moved") { ZitadelHttpResponse(status: 500) }
    issuer.clock.advance(3601)
    #expect(await verify(try await rotated()) == "server_unavailable")
    #expect(await verify(try await issuer.token(claims())) == nil)

    var jwk = try other.publicKey().jwk
    jwk["kid"] = .string("b")
    let keys = ZitadelJSON.array([.object(jwk)])
    issuer.answer("/moved") { .json(["keys": keys]) }
    issuer.clock.advance(31)
    #expect(await verify(try await rotated()) == nil)
    #expect(await verify(try await issuer.token(claims())) == "token_invalid")
}
