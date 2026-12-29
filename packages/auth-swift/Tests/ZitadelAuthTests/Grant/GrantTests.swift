import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let secret = String(repeating: "a", count: 32)

private func metadata(_ issuer: String, dpop: [String]? = nil) throws -> ZitadelServerMetadata {
    var document = ZitadelJSONObject([
        ("issuer", .string(issuer)), ("authorization_endpoint", .string("\(issuer)/authorize")),
        ("token_endpoint", .string("\(issuer)/token")), ("jwks_uri", .string("\(issuer)/keys")),
        ("introspection_endpoint", .string("\(issuer)/introspect")),
        ("revocation_endpoint", .string("\(issuer)/revoke")),
    ])
    if let dpop { document["dpop_signing_alg_values_supported"] = ZitadelJSON(dpop) }
    return try ZitadelServerMetadata.parse(.object(document), issuer: issuer)
}

private func tokenClient(_ services: ZitadelServices, _ issuer: String) throws -> ZitadelTokenClient {
    let found = try metadata(issuer)
    return try ZitadelTokenClient(
        metadata: { found }, credential: ZitadelPublicCredential(try ZitadelClientId("c")), services: services)
}

private struct Setup {
    let issuer: ZitadelFakeIssuer
    let client: ZitadelTokenClient
    let renewer: ZitadelTokenRenewer
    let set: ZitadelTokenSet
    let sealer: ZitadelSealer
    let cache: SpyCache
    /// The requests that came after the first token.
    let first: Int
    var requests: [ZitadelFakeRequest] { Array(issuer.requests.dropFirst(first)) }

    init(failingPut: Bool = false) async throws {
        issuer = ZitadelFakeIssuer()
        cache = SpyCache(clock: issuer.clock, failingPut: failingPut)
        let services = ZitadelServices(http: issuer, clock: issuer.clock, cache: cache)
        client = try tokenClient(services, issuer.issuer)
        sealer = try ZitadelSealer([try ZitadelSecret(secret)])
        renewer = ZitadelTokenRenewer(client: client, sealer: sealer, services: services)
        set = try await client.request(ZitadelServiceGrant())
        first = issuer.requests.count
    }
}

private actor SpyCache: ZitadelCache {
    private let inner: ZitadelMemoryCache
    private let failingPut: Bool
    private(set) var puts: [(String, String)] = []

    init(clock: any ZitadelClock, failingPut: Bool) {
        inner = ZitadelMemoryCache(clock: clock)
        self.failingPut = failingPut
    }

    func get(_ key: String) async throws -> String? { await inner.get(key) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        if failingPut { throw ZitadelAuthError(.storeUnavailable) }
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

private func text(_ grant: any ZitadelGrant) async throws -> String {
    ZitadelForm.encode(try await grant.parameters())
}

private func serviceError(_ setup: Setup, _ status: Int, _ body: String) async throws -> String? {
    setup.issuer.answer("/token") { ZitadelHttpResponse(status: status, body: Data(body.utf8)) }
    return await errorCode { _ = try await setup.client.request(ZitadelServiceGrant()) }
}

@Suite private struct Send {
    @Test func returnsATokenSetWithItsExpiry() async throws {
        let setup = try await Setup()
        #expect(setup.set.expiresAt == setup.issuer.clock.now().addingTimeInterval(300))
        #expect(setup.set.refreshToken?.reveal() == "refresh-1")
    }

    @Test func roundTripTheSealedForm() async throws {
        let wire = try await Setup().set.wire
        #expect(try ZitadelTokenSet(wire: wire).wire == wire)
    }

    @Test func sendsTheClientIdTheGrantAndTheScopes() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/token") {
            .json(["access_token": "at", "token_type": "bearer", "expires_in": ZitadelJSON(60), "scope": "a b"])
        }
        let sent = try await setup.client.request(
            ZitadelServiceGrant(scopes: [try ZitadelScope("a"), try ZitadelScope("b")]))
        let form = setup.requests.last
        #expect(form?.value("client_id") == "c")
        #expect(form?.value("grant_type") == "client_credentials")
        #expect(form?.value("scope") == "a b")
        #expect(sent.accessToken.reveal() == "at")
        #expect(sent.scopes.count == 2)
    }

    // A lifetime that is not a bounded number is not read.
    @Test(arguments: [("60", true), ("\"60\"", true), ("1e300", false), ("\"inf\"", false), ("\"nan\"", false)])
    func readsOnlyABoundedLifetime(_ value: String, _ read: Bool) async throws {
        let body = try ZitadelJSON.parse("{\"access_token\":\"a\",\"token_type\":\"Bearer\",\"expires_in\":\(value)}")
        let client = try tokenClient(ZitadelServices(http: always(200, body)), "https://id.example")
        #expect((try await client.request(ZitadelServiceGrant()).expiresAt != nil) == read)
    }
}

private struct Refusal: Sendable {
    let status: Int
    let body: String
    let code: String
}

private let refusalAnswers = [
    Refusal(status: 400, body: "{\"error\":\"invalid_client\",\"error_description\":\"secret\"}", code: "server_refused"),
    Refusal(status: 500, body: "{}", code: "server_unavailable"),
    Refusal(status: 200, body: "{}", code: "token_invalid"),
]

@Suite private struct SendRefusals {
    @Test(arguments: refusalAnswers) func mapsTheAnswer(_ one: Refusal) async throws {
        #expect(try await serviceError(try await Setup(), one.status, one.body) == one.code)
    }

    @Test func keepsTheConsentLinkAndCauseOfAConsentRequiredAnswer() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/token") {
            .json(
                [
                    "error": "consent_required", "consent_url": "https://issuer.example.com/ui/consent?id=1",
                    "cause": "scope",
                ], status: 400)
        }
        let error = await #expect(throws: ZitadelAuthError.self) {
            try await setup.client.request(ZitadelServiceGrant())
        }
        #expect(error?.code == .serverRefused)
        #expect(error?.consentURL == "https://issuer.example.com/ui/consent?id=1")
        #expect(error?.consentCause == "scope")
    }

    @Test func succeedsAfterConsent() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/token") {
            .json(["access_token": "at", "token_type": "Bearer", "expires_in": ZitadelJSON(60)])
        }
        #expect(try await setup.client.request(ZitadelServiceGrant()).accessToken.reveal() == "at")
    }

    @Test(arguments: ["{\"access_token\":\"at\",\"token_type\":\"DPoP\"}", "{\"token_type\":\"Bearer\"}"])
    func refusesTheTokens(_ body: String) async throws {
        #expect(try await serviceError(try await Setup(), 200, body) == "token_invalid")
    }

    @Test func refusesAnAnswerOfMoreThan1MiB() async throws {
        let access = String(repeating: "a", count: 1 << 20)
        let body = "{\"access_token\":\"\(access)\",\"token_type\":\"Bearer\"}"
        #expect(try await serviceError(try await Setup(), 200, body) == "server_unavailable")
    }
}

@Suite private struct Revoke {
    @Test func introspectsAndRevokesWithTheRightHint() async throws {
        let setup = try await Setup()
        #expect(try await setup.client.introspect(setup.set.accessToken)["active"]?.bool == true)
        try await setup.client.revoke(try #require(setup.set.refreshToken))
        #expect(setup.requests.last?.value("token_type_hint") == "refresh_token")
    }

    @Test func revokesThroughTheClient() async throws {
        let setup = try await Setup()
        try await ZitadelRevocation(setup.client).revoke(setup.set.accessToken)
        #expect(setup.requests.last?.value("token_type_hint") == "access_token")
    }
}

@Suite private struct RenewOnceForParallelCallers {
    @Test func renewsOnceForParallelCallsAndKeepsTheResultForLateOnes() async throws {
        let setup = try await Setup()
        async let first = setup.renewer.renew(setup.set)
        async let second = setup.renewer.renew(setup.set)
        let (a, b) = try await (first, second)
        let late = try await setup.renewer.renew(setup.set)
        #expect(setup.requests.count == 1)
        #expect(b.accessToken.reveal() == a.accessToken.reveal())
        #expect(late.accessToken.reveal() == a.accessToken.reveal())
    }

    @Test func renewsOnceForTwentyParallelCallers() async throws {
        let setup = try await Setup()
        let all = try await withThrowingTaskGroup(of: String.self) { group in
            for _ in 0..<20 { group.addTask { try await setup.renewer.renew(setup.set).accessToken.reveal() } }
            return try await group.reduce(into: Set<String>()) { $0.insert($1) }
        }
        #expect(setup.requests.count == 1)
        #expect(all.count == 1)
    }

    @Test func keepsTheNewTokensWhenTheCacheFails() async throws {
        let setup = try await Setup(failingPut: true)
        #expect(try await setup.renewer.renew(setup.set).idToken != nil)
    }

    @Test func keepsTheScopesWhenTheAnswerNamesNone() async throws {
        let setup = try await Setup()
        var set = setup.set
        set.scopes = [try ZitadelScope("openid"), try ZitadelScope("orders")]
        #expect(try await setup.renewer.renew(set).scopes == set.scopes)
    }

    @Test func hasTheFormAndTheKeyThatAllLibrariesShare() async throws {
        let setup = try await Setup()
        let next = try await setup.renewer.renew(setup.set)
        let (key, sealed) = try #require(await setup.cache.puts.first)
        #expect(key.wholeMatch(of: /zitadel:renewal:[A-Za-z0-9_-]{43}/) != nil)
        let stored = try ZitadelJSON.parse(try #require(setup.sealer.open("renewal", sealed)))
        #expect(stored["RefreshToken"]?.string == next.refreshToken?.reveal())
        let slot = stored["Sets"]?[""]
        #expect(slot?.object?.keys.sorted() == ["AccessToken", "ExpiresAt", "IDToken", "Scopes"])
        #expect(slot?["AccessToken"]?.string == next.accessToken.reveal())
        #expect(slot?["ExpiresAt"]?.string.flatMap(parseRFC3339) == next.expiresAt)
        #expect(slot?["IDToken"]?.string == next.idToken?.reveal() ?? "")
        #expect(slot?["Scopes"] == .null)
    }
}

@Suite private struct RenewRefused {
    @Test(arguments: ["invalid_grant", "invalid_request"])
    func treatsAsARefusedRenewal(_ error: String) async throws {
        let setup = try await Setup()
        setup.issuer.answer("/token") { .json(["error": .string(error)], status: 400) }
        #expect(await errorCode { _ = try await setup.renewer.renew(setup.set) } == "renewal_refused")
    }

    @Test func refusesASetWithoutARefreshToken() async throws {
        let setup = try await Setup()
        var set = setup.set
        set.refreshToken = nil
        let bare = set
        #expect(await errorCode { _ = try await setup.renewer.renew(bare) } == "renewal_refused")
    }

    @Test func isUnavailableNotRefusedWhenTheServerIsDown() async throws {
        let setup = try await Setup()
        setup.issuer.answer("/token") { ZitadelHttpResponse(status: 503) }
        #expect(await errorCode { _ = try await setup.renewer.renew(setup.set) } == "server_unavailable")
    }
}

@Suite private struct Parameters {
    @Test func writeTheirParameters() async throws {
        #expect(
            try await text(ZitadelCodeGrant(code: "c", verifier: "v", redirectURL: "r"))
                == "grant_type=authorization_code&code=c&code_verifier=v&redirect_uri=r")
        #expect(
            try await text(ZitadelServiceGrant(resources: [try ZitadelResourceUrl("https://a.example")]))
                == "grant_type=client_credentials&resource=https%3A%2F%2Fa.example")
        let assertion = ZitadelAssertionGrant(signer: zitadelFakeSigner(), subject: "s", audience: "a")
        #expect(try await text(assertion).contains("jwt-bearer&assertion=ey"))
    }

    @Test func asksForTheGivenScopes() async throws {
        let refresh = try #require(try await Setup().set.refreshToken)
        let grant = ZitadelRefreshGrant(refresh, scopes: [try ZitadelScope("a")])
        #expect(try await text(grant).contains("refresh_token=refresh-1&scope=a"))
    }

    @Test func needsASignerAndASubjectForAnAssertion() async {
        let grant = ZitadelAssertionGrant(signer: zitadelFakeSigner(), subject: "", audience: "a")
        #expect(await errorCode { _ = try await grant.parameters() } == "config_invalid")
    }

    @Test func signsTheSubjectAndTheAudienceIntoTheAssertion() async throws {
        let grant = ZitadelAssertionGrant(signer: zitadelFakeSigner(), subject: "u", audience: "https://id")
        let assertion = try #require(try await grant.parameters().first { $0.0 == "assertion" }?.1)
        let claims = try ZitadelJwt.peek(assertion)
        #expect(claims["sub"]?.string == "u")
        #expect(claims["aud"]?.string == "https://id")
    }
}

@Suite private struct RenewTwoAPIsWithOneUseRefreshTokens {
    @Test func usesTheSuccessorOfASpentTokenForAnotherResource() async throws {
        let setup = try await Setup()
        let a = try ZitadelResourceUrl("https://a.example")
        _ = try await setup.renewer.renew(setup.set, resource: a)
        _ = try await setup.renewer.renew(setup.set, resource: try ZitadelResourceUrl("https://b.example"))
        #expect(setup.requests.map { $0.value("refresh_token") } == ["refresh-1", "refresh-2"])
        // The session of the first call holds refresh-2, which the second call spent.
        var set = setup.set
        set.refreshToken = try ZitadelRefreshToken("refresh-2")
        _ = try await setup.renewer.renew(set, resource: a)
        #expect(setup.requests.count == 2)
    }

    @Test func renewsEachOfTwoAPIsOnceForTwentyCallers() async throws {
        let setup = try await Setup()
        let server = OneUse()
        let services = ZitadelServices(
            http: ZitadelClosureHttpClient { await server.answer($0) }, clock: setup.issuer.clock)
        let renewer = ZitadelTokenRenewer(
            client: try tokenClient(services, setup.issuer.issuer), sealer: setup.sealer, services: services)
        try await withThrowingTaskGroup(of: Void.self) { group in
            for at in 0..<20 {
                group.addTask {
                    let resource = try ZitadelResourceUrl(at % 2 == 1 ? "https://b.example" : "https://a.example")
                    let next = try await renewer.renew(setup.set, resource: resource)
                    #expect(next.accessToken.reveal() == resource.value)
                }
            }
            try await group.waitForAll()
        }
        #expect(await server.calls == 2)
    }
}

/// A token endpoint that accepts each refresh token one time.
private actor OneUse {
    private var valid = "refresh-1"
    private(set) var calls = 0

    func answer(_ request: ZitadelHttpRequest) -> ZitadelHttpResponse {
        let form = ZitadelForm.decode(String(decoding: request.body, as: UTF8.self))
        func value(_ name: String) -> String { form.first { $0.0 == name }?.1 ?? "" }
        guard value("refresh_token") == valid else { return .json(["error": "invalid_grant"], status: 400) }
        calls += 1
        valid = "next-\(calls)"
        return .json([
            "access_token": .string(value("resource")), "token_type": "Bearer", "refresh_token": .string(valid),
        ])
    }
}

private let refreshCases: [Vector] = [
    Vector(
        id: "renewed",
        value: [
            "name": "renewed",
            "status": 200,
            "body": [
                "access_token": "new",
                "token_type": "Bearer",
                "expires_in": 3600,
                "refresh_token": "r2",
            ],
            "error": .null,
        ]),
    Vector(
        id: "invalid grant",
        value: [
            "name": "invalid grant",
            "status": 400,
            "body": ["error": "invalid_grant"],
            "error": "renewal_refused",
        ]),
    Vector(
        id: "invalid request",
        value: [
            "name": "invalid request",
            "status": 400,
            "body": ["error": "invalid_request"],
            "error": "renewal_refused",
        ]),
    Vector(
        id: "invalid client",
        value: [
            "name": "invalid client",
            "status": 401,
            "body": ["error": "invalid_client"],
            "error": "server_refused",
        ]),
    Vector(
        id: "server error",
        value: [
            "name": "server error",
            "status": 500,
            "body": [:],
            "error": "server_unavailable",
        ]),
    Vector(
        id: "too many requests",
        value: [
            "name": "too many requests",
            "status": 429,
            "body": [:],
            "error": "server_unavailable",
        ]),
]

@Test(arguments: refreshCases)
private func RefreshVectors(_ one: Vector) async throws {
    let setup = try await Setup()
    let status = try #require(one["status"]?.int)
    let body = try #require(one["body"])
    setup.issuer.answer("/token") { .json(body, status: status) }
    #expect(await errorCode { _ = try await setup.renewer.renew(setup.set) } == one["error"]?.string)
}

private actor Calls {
    private(set) var seen: [(url: String, proof: String?, assertion: String?)] = []
    func add(_ request: ZitadelHttpRequest) {
        let form = ZitadelForm.decode(String(decoding: request.body, as: UTF8.self))
        seen.append((request.url, request.headers["dpop"], form.first { $0.0 == "client_assertion" }?.1))
    }
}

private func dpopClient(
    _ calls: Calls, algorithms: [String]? = ["ES256"],
    _ answer: @escaping @Sendable (ZitadelHttpRequest) throws -> ZitadelHttpResponse
) throws -> ZitadelTokenClient {
    let services = ZitadelServices(
        http: ZitadelClosureHttpClient {
            await calls.add($0)
            return try answer($0)
        })
    let found = try metadata("https://id.example", dpop: algorithms)
    let app = try ZitadelClientId("app")
    return ZitadelTokenClient(
        metadata: { found }, credential: ZitadelSignedCredential(zitadelFakeSigner()), services: services,
        clientId: app
    ).withDpop(try ZitadelDPoPSender(zitadelFakeSigner()))
}

private func claims(_ proof: String?) throws -> ZitadelClaims { try ZitadelJwt.peek(try #require(proof)) }

private struct AnyGrant: ZitadelGrant {
    func parameters() async throws -> [(String, String)] { [("grant_type", "x")] }
}

private func answer(_ status: Int, _ body: ZitadelJSON, nonce: String? = nil) -> ZitadelHttpResponse {
    var out = ZitadelHttpResponse.json(body, status: status)
    if let nonce { out.headers.set("dpop-nonce", nonce) }
    return out
}

@Test private func SendsAProofTakesTheNonceAndKeepsItAlsoWithAnotherCredential() async throws {
    let calls = Calls()
    let client = try dpopClient(calls) { request in
        try claims(request.headers["dpop"])["nonce"]?.string == "n-1"
            ? answer(200, ["access_token": "at", "token_type": "dpop"])
            : answer(400, ["error": "use_dpop_nonce"], nonce: "n-1")
    }
    _ = try await client.request(AnyGrant())
    #expect(await calls.seen.count == 2)
    let second = try claims(await calls.seen.last?.proof)
    #expect(second["htm"]?.string == "POST")
    #expect(second["htu"]?.string == "https://id.example/token")
    #expect(second["ath"] == nil)
    _ = try await client.request(AnyGrant())
    _ = try await client.withCredential(ZitadelPublicCredential(try ZitadelClientId("app"))).request(AnyGrant())
    #expect(await calls.seen.count == 4)
}

private let tokenCalls = ["introspect", "revoke"]

private func call(_ path: String, _ client: ZitadelTokenClient) async throws {
    let token = try ZitadelAccessToken("at")
    if path == "introspect" {
        _ = try await client.introspect(token)
    } else {
        try await client.revoke(token)
    }
}

@Suite private struct ADPoPIntrospectionAndRevocation {
    private static let active: @Sendable (ZitadelHttpRequest) throws -> ZitadelHttpResponse = { _ in
        answer(200, ["active": true])
    }

    @Test(arguments: tokenCalls)
    func sendsAProofOn(_ path: String) async throws {
        let calls = Calls()
        try await call(path, try dpopClient(calls, Self.active))
        #expect(await calls.seen.count == 1)
        let proof = try claims(await calls.seen.first?.proof)
        #expect(proof["htm"]?.string == "POST")
        #expect(proof["htu"]?.string == "https://id.example/\(path)")
        #expect(proof["ath"] == nil)
        #expect(proof["nonce"] == nil)
    }

    @Test(arguments: tokenCalls)
    func triesOnceMoreWithTheNonceAndAFreshClientAssertion(_ path: String) async throws {
        let calls = Calls()
        let client = try dpopClient(calls) { request in
            try claims(request.headers["dpop"])["nonce"]?.string == "n-1"
                ? answer(200, ["active": true])
                : answer(400, ["error": "use_dpop_nonce"], nonce: "n-1")
        }
        try await call(path, client)
        let seen = await calls.seen
        #expect(seen.count == 2)
        #expect(try claims(seen.last?.proof)["nonce"]?.string == "n-1")
        #expect(seen.first?.assertion != seen.last?.assertion)
        try await call(path, client)
        #expect(await calls.seen.count == 3)
    }

    @Test(arguments: tokenCalls)
    func triesOnlyOnceMore(_ path: String) async throws {
        let calls = Calls()
        let client = try dpopClient(calls) { _ in
            answer(400, ["error": "use_dpop_nonce"], nonce: UUID().uuidString)
        }
        do {
            try await call(path, client)
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.serverError == "use_dpop_nonce")
        }
        #expect(await calls.seen.count == 2)
    }

    @Test(arguments: tokenCalls)
    func asksOnPathAServerThatListsNoAlgorithm(_ path: String) async throws {
        let calls = Calls()
        try await call(path, try dpopClient(calls, algorithms: [], Self.active))
        #expect(await calls.seen.count == 1)
        #expect(await calls.seen.first?.proof != nil)
    }

    @Test(arguments: tokenCalls)
    func sendsNoProofOnPathWithoutDPoP(_ path: String) async throws {
        let setup = try await Setup()
        try await call(path, setup.client)
        #expect(setup.requests.count == 1)
        #expect(setup.requests.first?.headers["dpop"] == nil)
    }
}

private let noAlgorithmLists: [[String]] = [[], ["EdDSA"]]

@Suite private struct ADPoPClientNeverTakesABearerToken {
    private static let bearer: @Sendable (ZitadelHttpRequest) throws -> ZitadelHttpResponse = { _ in
        answer(200, ["access_token": "at", "token_type": "Bearer"])
    }

    @Test func refusesABearerAnswer() async throws {
        let client = try dpopClient(Calls(), Self.bearer)
        do {
            _ = try await client.request(AnyGrant())
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.code == .proofInvalid)
            #expect(error.standard == "RFC 9449")
        }
    }

    @Test(arguments: noAlgorithmLists)
    func asksNoServerThatLists(_ algorithms: [String]) async throws {
        let calls = Calls()
        let client = try dpopClient(calls, algorithms: algorithms.isEmpty ? nil : algorithms, Self.bearer)
        #expect(await errorCode { _ = try await client.request(AnyGrant()) } == "server_refused")
        #expect(await calls.seen.isEmpty)
    }

    @Test func triesAServerThatKeepsAskingForANonceOnlyOnceMore() async throws {
        let calls = Calls()
        let client = try dpopClient(calls) { _ in answer(400, ["error": "use_dpop_nonce"], nonce: "n") }
        do {
            _ = try await client.request(AnyGrant())
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.code == .serverRefused)
            #expect(error.serverError == "use_dpop_nonce")
        }
        #expect(await calls.seen.count == 2)
    }
}
