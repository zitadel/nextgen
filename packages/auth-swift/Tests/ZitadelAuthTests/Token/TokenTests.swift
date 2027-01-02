import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let api = "https://api.example"

private struct Setup {
    let issuer = ZitadelFakeIssuer()
    let auth: ZitadelAuth

    init(v5: Bool = false) throws {
        var options = ZitadelAuthOptions(services: issuer.services)
        if v5 {
            options.dialect = ZitadelV5Dialect()
        } else {
            options.dialect = ZitadelV4Dialect()
        }
        auth = try ZitadelAuth(issuer.config(), options: options)
    }

    /// A token of the issuer for the audience.
    func token(_ audience: ZitadelJSON) async throws -> String {
        try await issuer.token(ZitadelJSONObject([("aud", audience)]))
    }

    var tokenCalls: [ZitadelFakeRequest] { issuer.requests.filter { $0.url.path == "/token" } }

    /// A session with a refresh token that asked for the given resources.
    func session(_ resources: [String: String?] = [api: nil], refresh: String? = "old") throws -> ZitadelUserSession {
        var session = try zitadelFakeUserSession(clock: issuer.clock)
        session.tokens.refreshToken = try refresh.map { try ZitadelRefreshToken($0) }
        session.requestedResources = try Dictionary(
            uniqueKeysWithValues: resources.map { (try ZitadelResourceUrl($0.key), $0.value) })
        return session
    }

    func answers(_ token: String) {
        issuer.answer("/token") {
            .json(["access_token": .string(token), "token_type": "Bearer", "expires_in": ZitadelJSON(60)])
        }
    }

    func exchange(_ session: ZitadelUserSession) async throws -> ZitadelUserSession {
        try await auth.tokens.accessTokenFor(session, resource: try ZitadelResourceUrl(api))
    }

    /// The code of a refused exchange, also of one that keeps the session.
    func refusal(_ session: ZitadelUserSession) async -> String? {
        do {
            _ = try await exchange(session)
            return nil
        } catch let error as ZitadelResourceTokenError {
            return error.error.code.rawValue
        } catch let error as ZitadelAuthError {
            return error.code.rawValue
        } catch {
            return "\(error)"
        }
    }

    func token(_ session: ZitadelUserSession) throws -> String? {
        session.resourceTokens[try ZitadelResourceUrl(api)]?.accessToken.reveal()
    }
}

@Suite private struct AResourceWithoutAGrantOnNextgenNeedsALogin {
    @Test func asksForALoginForAResourceWithoutItsOwnGrant() async throws {
        let setup = try Setup(v5: true)
        setup.issuer.answer("/token") { .json(["error": "invalid_target"], status: 400) }
        do {
            _ = try await setup.exchange(try setup.session())
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.code == .loginRequired)
            #expect(error.loginURL == "https://app.example.com/auth/login?resource=https%3A%2F%2Fapi.example")
        }
    }

    @Test func keepsTheRefusalOfTheTargetOnZitadelV4() async throws {
        let setup = try Setup()
        setup.issuer.answer("/token") { .json(["error": "invalid_target"], status: 400) }
        #expect(await setup.refusal(try setup.session()) == "server_refused")
    }

    @Test func keepsARefusalOfTheScope() async throws {
        let setup = try Setup(v5: true)
        setup.issuer.answer("/token") { .json(["error": "invalid_scope"], status: 400) }
        #expect(await setup.refusal(try setup.session()) == "server_refused")
    }
}

@Suite private struct AccessTokenForAnotherAPI {
    @Test func addsATokenForAnotherAPIAndKeepsTheRotatedRefreshToken() async throws {
        let setup = try Setup()
        let next = try await setup.exchange(try setup.session())
        #expect(try setup.token(next) != nil)
        #expect(next.tokens.refreshToken?.reveal() == "refresh-1")
        #expect(setup.tokenCalls.first?.value("resource") == api)
        #expect(try setup.token(try await setup.exchange(next)) == setup.token(next))
        #expect(setup.tokenCalls.count == 1)
    }

    @Test func needsARefreshToken() async throws {
        let setup = try Setup()
        #expect(await setup.refusal(try setup.session(refresh: nil)) == "login_required")
    }

    @Test func givesTheTokenOfASession() async throws {
        let setup = try Setup()
        #expect(try await setup.auth.tokens.session(zitadelFakeUserSession()).token().reveal() == "fake-access-token")
    }
}

// ZITADEL v4 ignores the resource, so the audience names the project.
private let newV4Tokens: [(String, String)] = [("287", "999"), ("287", api)]

@Suite private struct AccessTokenForChecksTheAudienceOfANewToken {
    @Test(arguments: newV4Tokens)
    func refusesANewV4Token(_ project: String, _ audience: String) async throws {
        let setup = try Setup()
        setup.answers(try await setup.token(.string(audience)))
        #expect(await setup.refusal(try setup.session([api: project])) == "token_invalid")
    }

    @Test func acceptsANewV4TokenWithTheProject() async throws {
        let setup = try Setup()
        let access = try await setup.token(["287"])
        setup.answers(access)
        #expect(try setup.token(try await setup.exchange(try setup.session([api: "287"]))) == access)
    }

    @Test func refusesANewTokenWithoutTheResourceOnOtherServers() async throws {
        let setup = try Setup(v5: true)
        setup.answers(try await setup.token("https://other.example"))
        #expect(await setup.refusal(try setup.session()) == "token_invalid")
    }
}

@Test private func RefusesAResourceThatTheLoginDidNotAskFor() async throws {
    let setup = try Setup()
    do {
        _ = try await setup.exchange(try setup.session([:]))
        Issue.record("accepted")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .configInvalid)
        #expect(error.field == "resource")
    }
    #expect(setup.tokenCalls.isEmpty)
}

@Test private func AsksAgainForAnotherKeyUnderTheSameNames() async throws {
    let setup = try Setup()
    for signer in [zitadelFakeSigner(), zitadelFakeSigner()] {
        _ = try await setup.auth.tokens.assertion(subject: "robot", signer: signer).token()
    }
    #expect(setup.tokenCalls.count == 2)
}

@Test private func AssertsAndRevokes() async throws {
    let setup = try Setup()
    let source = try setup.auth.tokens.assertion(subject: "robot", signer: zitadelFakeSigner())
    _ = try await source.token()
    #expect(setup.tokenCalls.first?.value("grant_type")?.contains("jwt-bearer") == true)
    #expect(throws: ZitadelAuthError.self) {
        _ = try setup.auth.tokens.assertion(subject: "", signer: zitadelFakeSigner())
    }
    try await setup.auth.tokens.revoke(try ZitadelRefreshToken("r"))
    #expect(setup.issuer.revoked == ["r"])
}

@Test private func DoesNotNameAProjectOnOtherServers() async throws {
    let setup = try Setup(v5: true)
    let access = try await setup.token([.string(api)])
    setup.answers(access)
    let next = try await setup.exchange(try setup.session([api: "287"]))
    #expect(try setup.token(next) == access)
    #expect(next.tokens.accessToken.reveal() == "fake-access-token")
}

private let resourceAudienceCases: [Vector] = [
    Vector(
        id: "v4 with a project",
        value: [
            "name": "v4 with a project",
            "accepted": true,
            "aud": ["287456"],
            "dialect": "v4",
            "project": "287456",
            "resource": "https://payroll.example.com",
        ]),
    Vector(
        id: "v4 with a project, only the resource",
        value: [
            "name": "v4 with a project, only the resource",
            "accepted": false,
            "aud": ["https://payroll.example.com"],
            "dialect": "v4",
            "project": "287456",
            "resource": "https://payroll.example.com",
        ]),
    Vector(
        id: "v4 without a project",
        value: [
            "name": "v4 without a project",
            "accepted": true,
            "aud": ["https://payroll.example.com"],
            "dialect": "v4",
            "resource": "https://payroll.example.com",
        ]),
    Vector(
        id: "v4 without a project, another audience",
        value: [
            "name": "v4 without a project, another audience",
            "accepted": false,
            "aud": ["287456"],
            "dialect": "v4",
            "resource": "https://payroll.example.com",
        ]),
    Vector(
        id: "v5 ignores the project",
        value: [
            "name": "v5 ignores the project",
            "accepted": false,
            "aud": ["287456"],
            "dialect": "v5",
            "project": "287456",
            "resource": "https://payroll.example.com",
        ]),
    Vector(
        id: "a slash is another address",
        value: [
            "name": "a slash is another address",
            "accepted": false,
            "aud": ["https://payroll.example.com/"],
            "dialect": "v5",
            "resource": "https://payroll.example.com",
        ]),
]

@Test(arguments: resourceAudienceCases)
private func ResourceVectorAudiences(_ one: Vector) async throws {
    let v4 = one["dialect"]?.string != "v5"
    let setup = try Setup(v5: !v4)
    let access = try await setup.token(try #require(one["aud"]))
    setup.issuer.answer("/token") {
        .json([
            "access_token": .string(access), "token_type": "Bearer", "refresh_token": "rotated",
            "expires_in": ZitadelJSON(60),
        ])
    }
    let resource = try ZitadelResourceUrl(try #require(one["resource"]?.string))
    let session = try setup.session([resource.value: one["project"]?.string])
    var accepted = true
    var next: ZitadelUserSession
    do {
        next = try await setup.auth.tokens.accessTokenFor(session, resource: resource)
    } catch let error as ZitadelResourceTokenError {
        accepted = false
        next = error.session
    }
    #expect(accepted == one["accepted"]?.bool)
    // The refused token is not kept, the rotated refresh token is.
    #expect((next.resourceTokens[resource] != nil) == accepted)
    #expect(next.tokens.refreshToken?.reveal() == "rotated")
    #expect(next.tokens.accessToken.reveal() == (v4 ? access : "fake-access-token"))
}

/// Holds the token request until the test releases it, and says when it arrives.
private struct HeldTokenRequest: ZitadelHttpClient {
    let issuer: ZitadelFakeIssuer
    let arrived: AsyncStream<Void>.Continuation
    let released: AsyncStream<Void>

    func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        guard ZitadelURL(request.url)?.path == "/token" else { return try await issuer.send(request) }
        arrived.yield(())
        for await _ in released { break }
        return try await issuer.send(request)
    }
}

@Suite private struct ServiceTokensAreCachedUntilTheyExpire {
    @Test func rejectsTheCancelledWaitAndKeepsTheFetchForTheOtherCallers() async throws {
        let setup = try Setup()
        setup.answers("service-token")
        let (arrived, arrivedSignal) = AsyncStream<Void>.makeStream()
        let (released, releaseSignal) = AsyncStream<Void>.makeStream()
        let http = HeldTokenRequest(issuer: setup.issuer, arrived: arrivedSignal, released: released)
        let auth = try ZitadelAuth(
            setup.issuer.config(),
            options: ZitadelAuthOptions(services: ZitadelServices(http: http, clock: setup.issuer.clock)))
        let source = auth.tokens.service(scopes: [try ZitadelScope("a")])
        let first = Task { try await source.token() }
        var started = arrived.makeAsyncIterator()
        _ = await started.next()
        let second = Task { try await source.token() }
        second.cancel()
        releaseSignal.yield(())
        await #expect(throws: CancellationError.self) { try await second.value }
        #expect(try await first.value.reveal() == "service-token")
        #expect(setup.tokenCalls.count == 1)
    }

    @Test func fetchesOnceAndAgainShortlyBeforeExpiry() async throws {
        let setup = try Setup()
        let source = setup.auth.tokens.service(scopes: [try ZitadelScope("a")])
        async let first = source.token()
        async let second = source.token()
        _ = try await (first, second)
        _ = try await source.token()
        #expect(setup.tokenCalls.count == 1)
        setup.issuer.clock.advance(271)
        _ = try await source.token()
        #expect(setup.tokenCalls.count == 2)
    }

    @Test func keepsOneSourceForEachSetOfScopes() throws {
        let tokens = try Setup().auth.tokens
        #expect(tokens.service() as AnyObject === tokens.service() as AnyObject)
    }

    @Test func forgetsTheOldestSourceOfTheScopesPastTheLimit() throws {
        let tokens = try Setup().auth.tokens
        let first = tokens.service(scopes: [try ZitadelScope("s0")]) as AnyObject
        for index in 1...100 { _ = tokens.service(scopes: [try ZitadelScope("s\(index)")]) }
        #expect(tokens.service(scopes: [try ZitadelScope("s0")]) as AnyObject !== first)
        let last = tokens.service(scopes: [try ZitadelScope("s100")]) as AnyObject
        #expect(tokens.service(scopes: [try ZitadelScope("s100")]) as AnyObject === last)
    }

    @Test func hasTheFormAndTheKeyThatAllLibrariesShare() async throws {
        let issuer = ZitadelFakeIssuer()
        let cache = PutSpy(clock: issuer.clock)
        let services = ZitadelServices(http: issuer, clock: issuer.clock, cache: cache)
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: services))
        let token = try await auth.tokens.service().token()
        let (key, sealed) = try #require(await cache.puts.first { $0.0.hasPrefix("zitadel:token:") })
        #expect(key.wholeMatch(of: /zitadel:token:[A-Za-z0-9_-]{43}/) != nil)
        let sealer = try ZitadelSealer(auth.config.secrets ?? [])
        let stored = try ZitadelJSON.parse(try #require(sealer.open("service-token", sealed)))
        #expect(stored.object?.keys.sorted() == ["Expires", "Token"])
        #expect(stored["Token"]?.string == token.reveal())
    }

    @Test func asksForTheAudienceOfEachProject() async throws {
        let setup = try Setup()
        _ = try await setup.auth.tokens.service(projects: [try ZitadelProjectId("287")]).token()
        #expect(setup.tokenCalls.first?.value("scope")?.contains("project:id:287:aud") == true)
    }
}

private actor PutSpy: ZitadelCache {
    private let inner: ZitadelMemoryCache
    private(set) var puts: [(String, String)] = []

    init(clock: any ZitadelClock) { inner = ZitadelMemoryCache(clock: clock) }

    func get(_ key: String) async throws -> String? { await inner.get(key) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        puts.append((key, value))
        try await inner.put(key, value, lifeSeconds: lifeSeconds)
    }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        try await inner.addIfAbsent(key, lifeSeconds: lifeSeconds)
    }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        try await inner.addWithinLimit(key, lifeSeconds: lifeSeconds, quota: quota)
    }
}

private actor Counter {
    private var count = 0
    /// The first token is a bearer token, the others are bound.
    func next() -> ZitadelHttpResponse {
        count += 1
        return .json([
            "access_token": .string("at-\(count)"), "expires_in": ZitadelJSON(3600),
            "token_type": .string(count == 1 ? "Bearer" : "DPoP"),
        ])
    }
}

@Test private func CachesOneTokenPerKey() async throws {
    let issuer = ZitadelFakeIssuer()
    let server = Counter()
    let http = ZitadelClosureHttpClient { _ in await server.next() }
    let cache = try ZitadelMemoryCache(clock: issuer.clock)
    let metadata = try ZitadelServerMetadata.parse(
        [
            "issuer": .string(issuer.issuer), "authorization_endpoint": .string("\(issuer.issuer)/authorize"),
            "token_endpoint": .string("\(issuer.issuer)/token"), "jwks_uri": .string("\(issuer.issuer)/keys"),
            "dpop_signing_alg_values_supported": ["ES256"],
        ], issuer: issuer.issuer)
    let config = try issuer.config()
    func token(_ dpop: (any ZitadelSigner)? = nil) async throws -> String {
        var options = ZitadelAuthOptions(services: ZitadelServices(http: http, clock: issuer.clock, cache: cache))
        options.serverMetadata = metadata
        options.dpop = dpop
        return try await ZitadelAuth(config, options: options).tokens.service().token().reveal()
    }
    let (first, second) = (zitadelFakeSigner(), zitadelFakeSigner())
    #expect([try await token(), try await token(first), try await token(second)] == ["at-1", "at-2", "at-3"])
    #expect([try await token(first), try await token()] == ["at-2", "at-1"])
}

@Test private func KeepsTheCachedTokenOfEachIssuerApart() async throws {
    let issuer = ZitadelFakeIssuer()
    let cache = try ZitadelMemoryCache(clock: issuer.clock)
    func fetches() -> Int { issuer.requests.filter { $0.url.path == "/token" }.count }
    func token(_ name: String) async throws {
        var config = try issuer.config()
        config.issuer = try ZitadelIssuer(name)
        var options = ZitadelAuthOptions(services: ZitadelServices(http: issuer, clock: issuer.clock, cache: cache))
        options.serverMetadata = try ZitadelServerMetadata.parse(
            [
                "issuer": .string(name), "authorization_endpoint": .string("\(name)/authorize"),
                "token_endpoint": .string("\(issuer.issuer)/token"), "jwks_uri": .string("\(issuer.issuer)/keys"),
            ], issuer: name)
        _ = try await ZitadelAuth(config, options: options).tokens.service(scopes: [try ZitadelScope("a")]).token()
    }
    try await token("https://one.example.com")
    #expect(fetches() == 1)
    try await token("https://two.example.com")
    #expect(fetches() == 2)
    try await token("https://one.example.com")
    #expect(fetches() == 2)
}

private actor HookedCache: ZitadelCache {
    private let inner: any ZitadelCache
    private var broken = false
    private var beforePut: (@Sendable (String) async -> Void)?

    init(_ inner: any ZitadelCache) { self.inner = inner }

    func breakDown() { broken = true }

    func onPut(_ hook: @escaping @Sendable (String) async -> Void) { beforePut = hook }

    func get(_ key: String) async throws -> String? {
        if broken, key.hasPrefix("zitadel:token:") { throw ZitadelAuthError.config("down") }
        return try await inner.get(key)
    }

    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        if broken, key.hasPrefix("zitadel:token:") { throw ZitadelAuthError.config("down") }
        if let hook = beforePut, key.hasPrefix("zitadel:token:") {
            beforePut = nil
            await hook(key)
        }
        try await inner.put(key, value, lifeSeconds: lifeSeconds)
    }

    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        try await inner.addIfAbsent(key, lifeSeconds: lifeSeconds)
    }

    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws -> ZitadelAddOutcome {
        try await inner.addWithinLimit(key, lifeSeconds: lifeSeconds, quota: quota)
    }
}

private actor Stored {
    var key = ""

    func set(_ value: String) { key = value }
}

private struct Hooked {
    let issuer = ZitadelFakeIssuer()
    let cache: HookedCache

    init() throws { cache = HookedCache(try ZitadelMemoryCache(clock: issuer.clock)) }

    func auth() throws -> ZitadelAuth {
        var services = issuer.services
        services.cache = cache
        return try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: services))
    }

    func answers(_ token: String) {
        issuer.answer("/token") {
            .json(["access_token": .string(token), "token_type": "Bearer", "expires_in": ZitadelJSON(3600)])
        }
    }
}

@Suite private struct ARevokedServiceToken {
    @Test func leavesTheSourceAndTheCache() async throws {
        let setup = try Hooked()
        let auth = try setup.auth()
        let source = auth.tokens.service()
        setup.answers("at-1")
        let first = try await source.token()
        try await auth.tokens.revoke(try ZitadelAccessToken("other"))
        #expect(try await setup.auth().tokens.service().token().reveal() == "at-1")
        try await auth.tokens.revoke(first)
        setup.answers("at-2")
        #expect(try await setup.auth().tokens.service().token().reveal() == "at-2")
        #expect(try await source.token().reveal() == "at-2")
    }

    @Test func isRevokedAtTheServerThoughTheCacheFails() async throws {
        let setup = try Hooked()
        let auth = try setup.auth()
        setup.answers("at-1")
        let first = try await auth.tokens.service().token()
        await setup.cache.breakDown()
        try await auth.tokens.revoke(first)
        #expect(setup.issuer.revoked == ["at-1"])
    }

    @Test func doesNotStayInTheCacheWhenItIsRevokedWhileItIsStored() async throws {
        let setup = try Hooked()
        let auth = try setup.auth()
        setup.answers("at-1")
        let stored = Stored()
        await setup.cache.onPut { key in
            await stored.set(key)
            try? await auth.tokens.revoke(try! ZitadelAccessToken("at-1"))
        }
        _ = try await auth.tokens.service().token()
        #expect(try await setup.cache.get(await stored.key) == "")
    }
}
