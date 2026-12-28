import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let app = "https://app.example.com"
private let event = "http://schemas.openid.net/event/backchannel-logout"
private let lifetime = ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400)

private func object(_ value: ZitadelJSON) -> ZitadelJSONObject { value.object ?? ZitadelJSONObject() }

private struct Down: Error {}

// A store that can fail its next delete.
private actor Store: ZitadelUserSessionStore, ZitadelSessionIndex {
    let inner = ZitadelMemoryStore()
    private var failures = 0

    func failNext() { failures += 1 }
    func create(_ record: ZitadelUserSessionRecord) async throws { await inner.create(record) }
    func read(_ id: ZitadelSessionId) async throws -> ZitadelUserSessionRecord? { await inner.read(id) }
    func updateIfPresent(_ record: ZitadelUserSessionRecord) async throws -> Bool {
        await inner.updateIfPresent(record)
    }
    func delete(_ id: ZitadelSessionId) async throws { await inner.delete(id) }
    func deleteByUser(_ id: ZitadelUserId) async throws { await inner.deleteByUser(id) }
    func deleteByServerSession(_ id: ZitadelServerSessionId) async throws {
        if failures > 0 {
            failures -= 1
            throw Down()
        }
        await inner.deleteByServerSession(id)
    }
}

private final class Keys: ZitadelCache, @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    private let inner: ZitadelMemoryCache
    init() throws { inner = try ZitadelMemoryCache() }
    var added: [String] { lock.withLock { found } }
    func get(_ key: String) async throws -> String? { try await inner.get(key) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        try await inner.put(key, value, lifeSeconds: lifeSeconds)
    }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        lock.withLock { found.append(key) }
        return try await inner.addIfAbsent(key, lifeSeconds: lifeSeconds)
    }
}

private func nameValue(_ cookie: String) -> String { String(cookie.prefix { $0 != ";" }) }

private struct Setup {
    let signer = zitadelFakeSigner()
    let issuer: ZitadelFakeIssuer
    let store = Store()
    let keys: Keys
    let source: ZitadelStoredSession
    let auth: ZitadelAuth
    let session: ZitadelUserSession
    let cookie: String

    init() async throws {
        issuer = ZitadelFakeIssuer(signer: signer)
        keys = try Keys()
        let config = try issuer.config()
        source = ZitadelStoredSession(
            store: store, sealer: try ZitadelSealer(config.secrets!), lifetime: lifetime, clock: issuer.clock)
        var services = issuer.services
        services.cache = keys
        auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: services, sessionSource: source))
        var user = try zitadelFakeUserSession(clock: issuer.clock)
        user.serverSessionId = try ZitadelServerSessionId("server-session-1")
        user.tokens = ZitadelTokenSet(
            accessToken: try ZitadelAccessToken("fake-access-token"), idToken: try ZitadelIdToken("id-token"))
        session = user
        cookie = nameValue(try await source.save(user)[0])
    }

    var request: ZitadelHttpRequest { ZitadelHttpRequest(url: "\(app)/logout", headers: ["cookie": cookie]) }

    func stored() async throws -> Bool { try await store.read(session.id) != nil }

    func start(returnTo: String? = nil, revoke: Bool = false) async throws -> ZitadelRedirect {
        try await auth.logout.start(request, ZitadelLogoutStartOptions(returnTo: returnTo, revokeTokens: revoke))
    }

    func finish(state: String, cookie: String) async throws -> ZitadelRedirect {
        try await auth.logout.finish(
            ZitadelHttpRequest(url: "\(app)/auth/logout/callback?state=\(state)", headers: ["cookie": cookie]))
    }

    // A claim set to `.null` is left out, and so is a header member.
    func post(_ claims: ZitadelJSON = [:], header: ZitadelJSON = ["typ": "JWT"]) async throws -> Int {
        let now = Int(issuer.clock.now().timeIntervalSince1970)
        var all = object([
            "iss": .string(issuer.issuer), "aud": .string(issuer.clientId), "iat": ZitadelJSON(now),
            "exp": ZitadelJSON(now + 300), "sub": "user-1", "sid": "server-session-1", "jti": "1",
            "events": [event: [:]],
        ])
        for (name, value) in object(claims) { all[name] = value }
        var kept = ZitadelJSONObject()
        for (name, value) in all where value != .null { kept[name] = value }
        var head = ZitadelJSONObject()
        for (name, value) in object(header) where value != .null { head[name] = value }
        return try await send(
            try await ZitadelJwt(clock: issuer.clock).sign(.object(kept), signer: signer, header: head))
    }

    func send(_ token: String) async throws -> Int {
        try await auth.logout.backChannel().receive(
            ZitadelHttpRequest(
                method: "POST", url: "\(app)/auth/backchannel-logout",
                headers: ["content-type": "application/x-www-form-urlencoded"],
                body: Data("logout_token=\(token)".utf8))
        ).status
    }
}

private func state(_ redirect: ZitadelRedirect) throws -> String {
    try #require(ZitadelURL(redirect.location)?.queryValue("state"))
}

@Suite private struct StartAndFinish {
    @Test func clearsTheCookieAlsoWhenTheMetadataCannotBeRead() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/.well-known/openid-configuration") { ZitadelHttpResponse(status: 500) }
        let redirect = try await setup.start(returnTo: "/bye")
        #expect(redirect.location == "/bye" && redirect.cookies.first?.contains("Max-Age=0") == true)
    }

    @Test func endsTheSessionAndSendsTheUserToTheServer() async throws {
        let setup = try await Setup()
        let redirect = try await setup.start(returnTo: "/bye")
        let location = try #require(ZitadelURL(redirect.location))
        #expect(location.path == "/logout")
        #expect(location.queryValue("post_logout_redirect_uri") == "\(app)/auth/logout/callback")
        #expect(try await !setup.stored())
        #expect(redirect.cookies.first?.contains("Max-Age=0") == true)
        let back = try await setup.finish(state: try state(redirect), cookie: nameValue(redirect.cookies[1]))
        #expect(back.location == "/bye")
    }

    @Test func keepsADotInTheReturnAddress() async throws {
        let setup = try await Setup()
        let redirect = try await setup.start(returnTo: "/bye.html")
        let back = try await setup.finish(state: try state(redirect), cookie: nameValue(redirect.cookies[1]))
        #expect(back.location == "/bye.html")
    }

    @Test func refusesAReturnWithAWrongState() async throws {
        let setup = try await Setup()
        #expect(await errorCode { _ = try await setup.finish(state: "x", cookie: "") } == "callback_invalid")
    }

    @Test(arguments: ["shorter", "longer", "in another case"])
    func refusesAStateThatIs(_ change: String) async throws {
        let setup = try await Setup()
        let redirect = try await setup.start()
        let right = try state(redirect)
        let wrong = ["shorter": String(right.dropFirst()), "longer": right + "x"][change] ?? right.uppercased()
        let code = await errorCode {
            _ = try await setup.finish(state: wrong, cookie: nameValue(redirect.cookies[1]))
        }
        #expect(code == "callback_invalid")
    }

    @Test func isRefusedWhenTheApplicationDidNotSealIt() async throws {
        let setup = try await Setup()
        let code = await errorCode {
            _ = try await setup.finish(state: "x", cookie: "__Host-zitadel-logout=x./bye")
        }
        #expect(code == "callback_invalid")
    }

    @Test func sendsTheIDTokenAndCancelsTheRefreshToken() async throws {
        let setup = try await Setup()
        let redirect = try await setup.start(revoke: true)
        #expect(ZitadelURL(redirect.location)?.queryValue("id_token_hint") == "id-token")
        #expect(setup.issuer.requests.contains { $0.url.path == "/revoke" })
    }
}

@Suite private struct RevocationSkipsAResourceWithoutAToken {
    @Test func endsTheLocalSessionAlsoWhenATokenCannotBeCancelled() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/revoke") { ZitadelHttpResponse(status: 500) }
        _ = try await setup.start(revoke: true)
        #expect(try await !setup.stored())
    }

    @Test func cancelsTheTokensOfEachResourceAndSkipsOneWithoutAToken() async throws {
        let setup = try await Setup()
        var session = setup.session
        session.tokens.refreshToken = try ZitadelRefreshToken("refresh")
        session.requestedResources = [try ZitadelResourceUrl("https://payroll.example.com"): nil]
        session.resourceTokens = [
            try ZitadelResourceUrl("https://orders.example.com"): ZitadelTokenSet(
                accessToken: try ZitadelAccessToken("orders-token"))
        ]
        _ = try await setup.source.save(session)
        _ = try await setup.start(revoke: true)
        let revoked = setup.issuer.requests.filter { $0.url.path == "/revoke" }
        #expect(revoked.compactMap { $0.value("token") } == ["refresh", "fake-access-token", "orders-token"])
    }
}

@Suite private struct StartWithoutSessionAndForeignReturn {
    private func start(_ returnTo: String) async throws -> ZitadelRedirect {
        try await Setup().auth.logout.start(
            ZitadelHttpRequest(url: "\(app)/"), ZitadelLogoutStartOptions(returnTo: returnTo))
    }

    @Test func goesToTheReturnPageWithoutASession() async throws {
        let redirect = try await start("/bye")
        #expect(redirect.location == "/bye" && redirect.cookies.isEmpty)
    }

    @Test func doesNotReturnToAForeignAddress() async throws {
        #expect(try await start("https://evil.example.com").location == "/")
    }
}

@Suite private struct BackChannel {
    @Test(arguments: ["JWT", "logout+jwt"])
    func endsTheSessionsForATokenOfType(_ type: String) async throws {
        let setup = try await Setup()
        #expect(try await setup.post(header: ["typ": .string(type)]) == 200)
        #expect(try await !setup.stored())
    }

    @Test(arguments: [
        #"{"nonce":"n"}"#, #"{"events":{}}"#,
        #"{"events":{"http://schemas.openid.net/event/backchannel-logout":"yes"}}"#,
        #"{"events":{"http://schemas.openid.net/event/backchannel-logout":[]}}"#, #"{"jti":null}"#,
        #"{"sid":null,"sub":null}"#, #"{"aud":"x"}"#,
    ])
    func refusesATokenWith(_ claims: String) async throws {
        let setup = try await Setup()
        #expect(try await setup.post(try ZitadelJSON.parse(claims)) == 400)
        #expect(try await setup.stored())
    }

    @Test(arguments: [
        (#"{}"#, 200), (#"{"typ":"Logout+JWT"}"#, 200), (#"{"typ":5}"#, 400), (#"{"typ":"at+jwt"}"#, 400),
    ])
    func answersATokenWithTheHeader(_ header: String, _ status: Int) async throws {
        let setup = try await Setup()
        #expect(try await setup.post(header: try ZitadelJSON.parse(header)) == status)
    }

    @Test func acceptsOnlyOneOfTwoEqualMessagesAtTheSameMoment() async throws {
        let setup = try await Setup()
        async let one = setup.post()
        async let two = setup.post()
        #expect(try await [one, two].sorted() == [200, 400])
    }

    @Test func acceptsTheSameMessageAgainAfterAFailedDelete() async throws {
        let setup = try await Setup()
        await setup.store.failNext()
        #expect(try await setup.post() == 503)
        #expect(try await setup.post() == 200)
        #expect(try await !setup.stored())
    }

    @Test func refusesARepeatedMessageAndAnotherMethod() async throws {
        let setup = try await Setup()
        _ = try await setup.post()
        #expect(try await setup.post() == 400)
        let get = ZitadelHttpRequest(url: "\(app)/auth/backchannel-logout")
        #expect(try await setup.auth.logout.backChannel().receive(get).status == 405)
    }

    @Test func marksALogoutMessageUnderTheSharedReplayKey() async throws {
        let setup = try await Setup()
        _ = try await setup.post()
        #expect(setup.keys.added.contains { $0.wholeMatch(of: /zitadel:replay:logout:[A-Za-z0-9_-]{43}/) != nil })
    }

    @Test func refusesTextThatIsNoToken() async throws {
        #expect(try await Setup().send("nonsense") == 400)
    }

    @Test func refusesABodyOfMoreThan1MiB() async throws {
        let setup = try await Setup()
        #expect(try await setup.post(["padding": .string(String(repeating: "a", count: 1 << 20))]) == 400)
        #expect(try await setup.stored())
    }
}

@Test private func BackChannelNeedsAnIndex() throws {
    let auth = try ZitadelAuth(ZitadelFakeIssuer().config())
    do {
        _ = try auth.logout.backChannel()
        Issue.record("built")
    } catch let error as ZitadelAuthError {
        #expect(error.description == "config_invalid (sessionSource)")
    }
}

@Test(arguments: cases("logout", "cases"))
private func LogoutVectors(_ one: Vector) async throws {
    let file = try vectors("logout")
    let issuer = file["issuer"]!.string!
    let clock = clockAt(file["now"])
    let jwks = file["jwks"]!.text()
    let metadata = ZitadelJSON.object(
        ZitadelJSONObject([
            ("issuer", .string(issuer)), ("authorization_endpoint", .string("\(issuer)/authorize")),
            ("token_endpoint", .string("\(issuer)/token")), ("jwks_uri", .string("\(issuer)/keys")),
        ])
    ).text()
    let http = ZitadelClosureHttpClient { request in
        ZitadelHttpResponse(status: 200, body: Data((request.url.hasSuffix("/keys") ? jwks : metadata).utf8))
    }
    let secret = try ZitadelSecret(String(repeating: "s", count: 32))
    let auth = try ZitadelAuth(
        ZitadelAuthConfig(
            issuer: try ZitadelIssuer(issuer), clientId: try ZitadelClientId(file["clientId"]!.string!),
            redirectURL: "\(app)/auth/callback", secrets: [secret], lifetime: lifetime),
        options: ZitadelAuthOptions(
            services: ZitadelServices(http: http, clock: clock),
            sessionSource: ZitadelStoredSession(
                store: ZitadelMemoryStore(), sealer: try ZitadelSealer([secret]), lifetime: lifetime,
                clock: clock)))
    let response = try await auth.logout.backChannel().receive(
        ZitadelHttpRequest(
            method: "POST", url: "\(app)/auth/backchannel-logout",
            headers: ["content-type": "application/x-www-form-urlencoded"],
            body: Data("logout_token=\(one["token"]!.string!)".utf8)))
    #expect((response.status == 200) == one["accepted"]?.bool)
    try one.ran()
}

@Test private func AHostedLogoutClearsTheCookieWhenTheServerIsDown() async throws {
    let auth = try ZitadelAuth(
        ZitadelAuthConfig(
            issuer: try ZitadelIssuer("https://id.example.com"), defaultReturnTo: "/bye",
            projectId: try ZitadelProjectId("abc"), projectSecret: try ZitadelSecret("x")),
        options: ZitadelAuthOptions(
            services: ZitadelServices(http: ZitadelClosureHttpClient { _ in throw Down() })))
    let redirect = try await auth.logout.start(
        ZitadelHttpRequest(
            method: "POST", url: "\(app)/auth/logout", headers: ["cookie": "__Host-zitadel_session_abc=tok"]))
    #expect(redirect.location == "/bye")
    #expect(
        redirect.cookies == ["__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"])
}

@Test(arguments: [
    ("/orders?page=2", "/orders?page=2"), ("/", "/"), ("//evil.example.com", "/"), ("/\\evil.example.com", "/"),
    ("/%2F%2Fevil.example.com", "/"), ("/%5Cevil.example.com", "/"), ("https://evil.example.com/a", "/"),
    ("javascript:alert(1)", "/"), ("orders", "/"),
])
private func LogoutOnlyReturnsToThisSite(_ returnTo: String, _ location: String) async throws {
    let auth = try await Setup().auth
    let redirect = try await auth.logout.start(
        ZitadelHttpRequest(url: "\(app)/logout"), ZitadelLogoutStartOptions(returnTo: returnTo))
    #expect(redirect.location == location)
}
