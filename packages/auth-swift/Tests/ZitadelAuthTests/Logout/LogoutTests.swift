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
    func create(_ record: ZitadelUserSessionRecord) async throws { try await inner.create(record) }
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
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        try await inner.addWithinLimit(key, lifeSeconds: lifeSeconds, quota: quota)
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

    /// An application of another issuer that shares the store and the cache of this one.
    func other(_ name: String) throws -> ZitadelAuth {
        var config = try issuer.config()
        config.issuer = try ZitadelIssuer(name)
        var services = issuer.services
        services.cache = keys
        var options = ZitadelAuthOptions(services: services, sessionSource: source)
        options.serverMetadata = try ZitadelServerMetadata.parse(
            [
                "issuer": .string(name), "authorization_endpoint": .string("\(name)/authorize"),
                "token_endpoint": .string("\(name)/token"), "jwks_uri": .string("\(name)/keys"),
            ], issuer: name)
        options.signingKeys = [try issuer.publicKey()]
        return try ZitadelAuth(config, options: options)
    }

    // A claim set to `.null` is left out, and so is a header member.
    func post(
        _ claims: ZitadelJSON = [:], header: ZitadelJSON = ["typ": "JWT"], through: ZitadelAuth? = nil
    ) async throws -> Int {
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
            try await ZitadelJwt(clock: issuer.clock).sign(.object(kept), signer: signer, header: head),
            through: through)
    }

    func send(_ token: String, through: ZitadelAuth? = nil) async throws -> Int {
        try await (through ?? auth).logout.backChannel().receive(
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

private let headerAnswers: [(String, Int)] = [
    (#"{}"#, 200), (#"{"typ":"Logout+JWT"}"#, 200), (#"{"typ":5}"#, 400), (#"{"typ":"at+jwt"}"#, 400),
    (#"{"typ":""}"#, 400), (#"{"typ":"application/"}"#, 400),
]

private let returnTargets: [(String, String)] = [
    ("/orders?page=2", "/orders?page=2"), ("/", "/"), ("//evil.example.com", "/"), ("/\\evil.example.com", "/"),
    ("/%2F%2Fevil.example.com", "/"), ("/%5Cevil.example.com", "/"), ("https://evil.example.com/a", "/"),
    ("javascript:alert(1)", "/"), ("orders", "/"),
]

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

    @Test(arguments: headerAnswers)
    func answersATokenWithTheHeader(_ header: String, _ status: Int) async throws {
        let setup = try await Setup()
        #expect(try await setup.post(header: try ZitadelJSON.parse(header)) == status)
    }

    @Test func refusesATokenWhoseTypeIsNull() async throws {
        let setup = try await Setup()
        let now = Int(setup.issuer.clock.now().timeIntervalSince1970)
        let claims = object([
            "iss": .string(setup.issuer.issuer), "aud": .string(setup.issuer.clientId), "iat": ZitadelJSON(now),
            "exp": ZitadelJSON(now + 300), "sub": "user-1", "jti": "1", "events": [event: [:]],
        ])
        let token = try await ZitadelJwt(clock: setup.issuer.clock).sign(
            .object(claims), signer: setup.signer, header: ZitadelJSONObject([("typ", .null)]))
        #expect(try await setup.send(token) == 400)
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

    @Test func keepsTheSameMessageIdOfTwoIssuersApart() async throws {
        let setup = try await Setup()
        let other = "https://other.example.com"
        #expect(try await setup.post() == 200)
        #expect(try await setup.post(["iss": .string(other)], through: setup.other(other)) == 200)
        #expect(try await setup.post() == 400)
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

@Test private func HasNoBackChannelWithTheCookieSession() throws {
    let auth = try ZitadelAuth(ZitadelFakeIssuer().config())
    do {
        _ = try auth.logout.backChannel()
        Issue.record("built")
    } catch let error as ZitadelAuthError {
        #expect(error.description == "config_invalid (sessionSource)")
    }
}

@Test(arguments: [
    Vector(
        id: "by session",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw",
            "accepted": true,
        ]),
    Vector(
        id: "by user, type JWT",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A",
            "accepted": true,
        ]),
    Vector(
        id: "no event",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ",
            "accepted": false,
        ]),
    Vector(
        id: "with nonce",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ",
            "accepted": false,
        ]),
    Vector(
        id: "wrong audience",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ",
            "accepted": false,
        ]),
    Vector(
        id: "wrong issuer",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw",
            "accepted": false,
        ]),
    Vector(
        id: "expired",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg",
            "accepted": false,
        ]),
    Vector(
        id: "no token ID",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ",
            "accepted": false,
        ]),
    Vector(
        id: "no user and no session",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A",
            "accepted": false,
        ]),
    Vector(
        id: "access token type",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg",
            "accepted": false,
        ]),
    Vector(
        id: "wrong key",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ",
            "accepted": false,
        ]),
])
private func LogoutVectors(_ one: Vector) async throws {
    let issuer = "https://zitadel.example.com"
    let clock = clockAt(1800000000)
    let keys: ZitadelJSON = [
        "keys": [
            [
                "use": "sig",
                "kty": "RSA",
                "kid": "rsa-1",
                "alg": "RS256",
                "n":
                    "nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q",
                "e": "AQAB",
            ]
        ]
    ]
    let jwks = keys.text()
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
            issuer: try ZitadelIssuer(issuer), clientId: try ZitadelClientId("app"),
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
}

@Test private func GoesToTheReturnPage() async throws {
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

@Test(arguments: returnTargets)
private func ReturnsFromTheReturnAddressToTheLocation(_ returnTo: String, _ location: String) async throws {
    let auth = try await Setup().auth
    let redirect = try await auth.logout.start(
        ZitadelHttpRequest(url: "\(app)/logout"), ZitadelLogoutStartOptions(returnTo: returnTo))
    #expect(redirect.location == location)
}
