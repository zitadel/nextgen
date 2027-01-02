import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let address = "https://orders.example.com"
private let orders = "https://orders.example.com/orders"
private let bound = ZitadelJSONObject([("cnf", ["jkt": "x"])])
private let noLogin = ZitadelJSONObject([("sid", .null), ("auth_time", .null)])

private struct Checker: ZitadelProofChecker {
    var bindsKey = false
    var refuses = false
    var ran: Counter?
    func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders {
        ran?.add()
        if refuses { throw ZitadelAuthError(.proofInvalid) }
        return ZitadelHeaders()
    }
}

private final class Counter: @unchecked Sendable {
    private let lock = NSLock()
    private var count = 0
    var value: Int { lock.withLock { count } }
    func add() { lock.withLock { count += 1 } }
}

private func challenges(_ response: ZitadelHttpResponse) -> String {
    response.headers.values("www-authenticate").joined(separator: ", ")
}

private func respond(
    _ guarded: any ZitadelGuardInterface, _ request: ZitadelHttpRequest,
    _ body: @Sendable (ZitadelHttpRequest, ZitadelGuardContext) -> Data = { _, context in
        Data((context.principal?.id.value ?? "").utf8)
    }
) async -> ZitadelHttpResponse {
    await guarded.wrap(request) { seen, context in ZitadelHttpResponse(status: 200, body: body(seen, context)) }
}

private struct App {
    let issuer: ZitadelFakeIssuer
    let auth: ZitadelAuth
    let resource: ZitadelProtectedResource

    init(
        _ options: ZitadelProtectedResourceOptions = ZitadelProtectedResourceOptions(),
        issuer: ZitadelFakeIssuer = ZitadelFakeIssuer(), verifier: (any ZitadelTokenVerifier)? = nil,
        decider: (any ZitadelDecider)? = nil
    ) throws {
        self.issuer = issuer
        auth = try ZitadelAuth(
            issuer.config(), options: ZitadelAuthOptions(services: issuer.services, decider: decider))
        var options = options
        options.audiences = [try ZitadelAudience(issuer.clientId)]
        resource = try auth.resource(try ZitadelResourceUrl(address), options: options, verifier: verifier)
    }

    func call(_ authorization: String? = nil, url: String = "\(address)/") async -> ZitadelHttpResponse {
        var headers = ZitadelHeaders()
        if let authorization { headers.set("authorization", authorization) }
        return await respond(resource, ZitadelHttpRequest(url: url, headers: headers))
    }

    func bearer(_ claims: ZitadelJSONObject = ZitadelJSONObject(), type: String = "at+jwt") async throws -> String {
        "Bearer \(try await issuer.token(claims, type: type))"
    }
}

private func options(
    scopes: [String] = [], roles: [String] = [], callers: [ZitadelPrincipalKind] = [.user],
    proofs: [any ZitadelProofChecker] = []
) throws -> ZitadelProtectedResourceOptions {
    ZitadelProtectedResourceOptions(
        scopes: try scopes.map { try ZitadelScope($0) }, roles: try roles.map { try ZitadelRole($0) },
        callers: callers, proofs: proofs)
}

@Suite private struct ABoundTokenNeedsACheckOfItsKey {
    @Test(arguments: [(false, 401), (true, 200)])
    func answersABoundTokenWithAChecker(_ binds: Bool, _ status: Int) async throws {
        let app = try App(try options(proofs: [Checker(bindsKey: binds)]))
        #expect(await app.call(try await app.bearer(bound)).status == status)
    }

    @Test(arguments: [false, true])
    func needsEveryCheckerThatBindsToAgree(_ reversed: Bool) async throws {
        var proofs: [any ZitadelProofChecker] = [Checker(), Checker(bindsKey: true, refuses: true)]
        if reversed { proofs.reverse() }
        let app = try App(try options(proofs: proofs))
        #expect(await app.call(try await app.bearer(bound)).status == 401)
    }
}

private struct Teamless: ZitadelTokenVerifier {
    func verify(_ token: ZitadelAccessToken, expecting: ZitadelExpectation) async throws -> ZitadelPrincipal {
        try ZitadelV5Dialect().principal(
            ZitadelJSONObject([("sub", "u"), ("sid", "s"), ("roles", ZitadelJSON(["admin"]))]), token: token)
    }
}

private struct Holding: ZitadelTokenVerifier {
    let roles: [String]
    func verify(_ token: ZitadelAccessToken, expecting: ZitadelExpectation) async throws -> ZitadelPrincipal {
        try ZitadelV5Dialect().principal(
            ZitadelJSONObject([("sub", "u"), ("sid", "s"), ("team_id", "acme"), ("roles", ZitadelJSON(roles))]),
            token: token)
    }
}

@Suite private struct ARoleNeedsAnActiveTeam {
    @Test func refusesARoleOfACallerWithoutAnActiveTeam() async throws {
        let app = try App(try options(roles: ["admin"]), verifier: Teamless())
        #expect(await app.call("Bearer t").status == 403)
    }

    @Test func needsEveryRoleOfTheListInTheActiveTeam() async throws {
        let one = try App(try options(roles: ["admin", "owner"]), verifier: Holding(roles: ["admin"]))
        #expect(await one.call("Bearer t").status == 403)
        let both = try App(try options(roles: ["admin", "owner"]), verifier: Holding(roles: ["admin", "owner"]))
        #expect(await both.call("Bearer t").status == 200)
    }

    @Test func needsARoleInTheOwnTeamAndAUser() async throws {
        let app = try App(try options(roles: ["r"]))
        #expect(await app.call(try await app.bearer()).status == 403)
        var service = noLogin
        service["sub"] = "s"
        service["client_id"] = "s"
        #expect(await app.call(try await app.bearer(service)).status == 403)
    }
}

private struct Verdict: ZitadelDecider {
    let answers: Set<ZitadelSubject.Kind> = [.role, .scope]
    var allowed = true
    var failure: (any Error)?
    func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        if let failure { throw failure }
        return questions.map { _ in ZitadelAnswer(allowed: allowed) }
    }
}

private struct Broken: Error {}

@Suite private struct TheDeciderOfTheApplicationAnswersTheRolesAndScopesOfTheAPI {
    @Test func refusesAScopeTheDeciderRefuses() async throws {
        let app = try App(try options(scopes: ["orders:read"]), decider: Verdict(allowed: false))
        let response = await app.call(try await app.bearer(ZitadelJSONObject([("scope", "orders:read")])))
        #expect(response.status == 403)
        #expect(challenges(response).contains("error=\"insufficient_scope\""))
    }

    @Test func allowsAScopeTheDeciderAllowsEvenWhenTheTokenLacksIt() async throws {
        let app = try App(try options(scopes: ["orders:read"]), decider: Verdict(allowed: true))
        #expect(await app.call(try await app.bearer()).status == 200)
    }

    @Test func refusesARoleTheDeciderRefuses() async throws {
        let app = try App(
            try options(roles: ["admin"]), verifier: Holding(roles: ["admin"]), decider: Verdict(allowed: false))
        #expect(await app.call("Bearer t").status == 403)
    }

    @Test func allowsARoleTheDeciderAllowsEvenWhenTheTokenLacksIt() async throws {
        let app = try App(
            try options(roles: ["admin"]), verifier: Holding(roles: []), decider: Verdict(allowed: true))
        #expect(await app.call("Bearer t").status == 200)
    }

    @Test func refusesARoleWithoutAnActiveTeamEvenWhenTheDeciderAllowsIt() async throws {
        let app = try App(try options(roles: ["admin"]), verifier: Teamless(), decider: Verdict(allowed: true))
        #expect(await app.call("Bearer t").status == 403)
    }

    @Test func answers503WhenTheDeciderIsUnavailable() async throws {
        let app = try App(
            try options(scopes: ["orders:read"]),
            decider: Verdict(failure: ZitadelAuthError(.serverUnavailable)))
        let granted = try await app.bearer(ZitadelJSONObject([("scope", "orders:read")]))
        #expect(await app.call(granted).status == 503)
    }

    @Test func refusesWhenTheDeciderFails() async throws {
        let app = try App(try options(scopes: ["orders:read"]), decider: Verdict(failure: Broken()))
        let granted = try await app.bearer(ZitadelJSONObject([("scope", "orders:read")]))
        #expect(await app.call(granted).status == 403)
    }
}

@Suite private struct DocumentAndConfiguration {
    @Test func publishesItsMetadata() throws {
        let app = try App(try options(scopes: ["a"]))
        let body = try ZitadelJSON.parse(app.resource.document.response.body)
        #expect(body["resource"]?.string == address)
        #expect(body["scopes_supported"]?.strings == ["a"])
    }

    @Test func takesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() async throws {
        let app = try App()
        let resource = try app.auth.resource(try ZitadelResourceUrl("\(address):443"))
        var headers = ZitadelHeaders()
        headers.set("authorization", try await app.bearer(ZitadelJSONObject([("aud", .string(address))])))
        let response = await respond(resource, ZitadelHttpRequest(url: address, headers: headers))
        #expect(response.status == 200)
    }

    @Test(arguments: ["http://orders.example.com", "nonsense", "https://orders.example.com?a=1"])
    func refusesAnAddressThatIsNoResource(_ bad: String) {
        #expect(throws: ZitadelAuthError.self) { try ZitadelResourceUrl(bad) }
    }
}

@Suite private struct EveryChallengeNamesTheScopes {
    @Test(arguments: [false, true])
    func namesTheScopesInThe401Of(_ sendsToken: Bool) async throws {
        let app = try App(try options(scopes: ["orders:read"]))
        let token = try await app.bearer(ZitadelJSONObject([("aud", "x")]))
        let response = await app.call(sendsToken ? token : nil)
        #expect(challenges(response).contains("scope=\"orders:read\""))
    }
}

private let invalidTokenCases: [(String, ZitadelJSONObject, String)] = [
    ("another audience", ZitadelJSONObject([("aud", "x")]), "at+jwt"),
    ("an expired token", ZitadelJSONObject([("exp", ZitadelJSON(1))]), "at+jwt"),
    ("an ID token", ZitadelJSONObject(), "JWT"), ("a bound token without a checker", bound, "at+jwt"),
]

private let v4AccessTokenClaims: [(ZitadelJSONObject, Int)] = [
    (ZitadelJSONObject([("jti", "1"), ("sid", .null), ("auth_time", .null)]), 200),
    (ZitadelJSONObject([("jti", "1")]), 401), (ZitadelJSONObject([("sid", .null)]), 401),
]

@Suite private struct ExpiredAndBoundAndForgedTokens {
    @Test(arguments: invalidTokenCases)
    func refusesWithInvalidToken(_ name: String, _ claims: ZitadelJSONObject, _ type: String) async throws {
        let app = try App()
        let response = await app.call(try await app.bearer(claims, type: type))
        #expect(response.status == 401, "\(name)")
        #expect(challenges(response).contains("error=\"invalid_token\""), "\(name)")
    }

    @Test(arguments: v4AccessTokenClaims)
    func acceptsTheJWTAccessTokenOfZitadelV4ByItsClaims(_ claims: ZitadelJSONObject, _ status: Int) async throws {
        let app = try App(try options(callers: [.user, .service]))
        #expect(await app.call(try await app.bearer(claims, type: "JWT")).status == status)
    }

    @Test func doesNotTakeAV4JWTWithoutALoginTraceForAUser() async throws {
        let app = try App()
        var claims = noLogin
        claims["jti"] = "1"
        #expect(await app.call(try await app.bearer(claims, type: "JWT")).status == 403)
    }

    @Test func doesNotTakeAServiceTokenWithItsOwnUserIDForAUser() async throws {
        let app = try App()
        var claims = noLogin
        claims["sub"] = "123"
        claims["client_id"] = "robot"
        #expect(await app.call(try await app.bearer(claims)).status == 403)
    }

    @Test func runsEveryProofChecker() async throws {
        let ran = Counter()
        let app = try App(try options(proofs: [Checker(ran: ran)]))
        _ = await app.call(try await app.bearer())
        #expect(ran.value == 1)
    }
}

@Suite private struct Guard {
    @Test func acceptsASignedToken() async throws {
        let app = try App()
        #expect(await app.call(try await app.bearer()).text == "user-1")
    }

    @Test func challengesARequestWithoutAToken() async throws {
        let response = await try App().call()
        #expect(response.status == 401)
        #expect(
            challenges(response)
                == "Bearer resource_metadata=\"\(address)/.well-known/oauth-protected-resource\"")
    }

    @Test(arguments: ["Bearer a, Bearer b", "Bearer a b", "DPoP"])
    func answersWith400(_ authorization: String) async throws {
        #expect(await try App().call(authorization).status == 400)
    }

    @Test func takesAnotherSchemeForNoToken() async throws {
        let response = await try App().call("Basic abc")
        #expect(response.status == 401)
        #expect(!challenges(response).contains("error"))
    }

    @Test func refusesATokenInTheQuery() async throws {
        let app = try App()
        let response = await app.call(try await app.bearer(), url: "\(address)/?access_token=x")
        #expect(response.status == 400)
    }

    @Test func asksForAMissingScope() async throws {
        let app = try App(try options(scopes: ["orders:read"]))
        let response = await app.call(try await app.bearer())
        #expect(response.status == 403)
        #expect(challenges(response).contains("error=\"insufficient_scope\", scope=\"orders:read\""))
        let granted = try await app.bearer(ZitadelJSONObject([("scope", "orders:read")]))
        #expect(await app.call(granted).status == 200)
    }

    @Test func asksTheServerAboutAnOpaqueToken() async throws {
        let app = try App()
        let body = Data(
            ZitadelJSON.object(
                ZitadelJSONObject([
                    ("active", true), ("iss", .string(app.issuer.issuer)),
                    ("aud", ZitadelJSON([app.issuer.clientId])), ("sub", "u"), ("amr", ZitadelJSON(["pwd"])),
                    ("exp", ZitadelJSON(Int(app.issuer.clock.now().timeIntervalSince1970) + 600)),
                ])
            ).text().utf8)
        app.issuer.answer("/introspect") { ZitadelHttpResponse(status: 200, body: body) }
        #expect(await app.call("Bearer opaque").status == 200)
        #expect(app.issuer.requests.last?.url.path == "/introspect")
    }

    @Test func checksAProofOnceWhenAllUsesTheGuardTwice() async throws {
        let ran = Counter()
        let app = try App(try options(proofs: [Checker(bindsKey: true, ran: ran)]))
        let all = try ZitadelAllGuards([
            app.resource, try app.auth.guards.stepUp(ZitadelAssurance(), first: app.resource),
        ])
        var headers = ZitadelHeaders()
        headers.set("authorization", try await app.bearer(bound))
        _ = await respond(all, ZitadelHttpRequest(url: address, headers: headers))
        #expect(ran.value == 1)
    }
}

// An API with a DPoP checker, and a client with its key and bound token.
private struct DpopApp {
    let app: App
    let sender: ZitadelDPoPSender
    let token: String
    let unbound: String

    init(
        scopes: [String] = [], allowBearer: Bool = false, nonce: ZitadelSealer? = nil, checks: Bool = true,
        proofs: [any ZitadelProofChecker]? = nil, maxProofsPerUser: Int? = nil
    ) async throws {
        let issuer = ZitadelFakeIssuer()
        let checker = try ZitadelDPoPChecker(
            replay: ZitadelReplayGuard(ZitadelMemoryCache(clock: issuer.clock)), nonce: nonce,
            allowBearer: allowBearer, maxProofsPerUser: maxProofsPerUser, clock: issuer.clock)
        app = try App(try options(scopes: scopes, proofs: proofs ?? (checks ? [checker] : [])), issuer: issuer)
        sender = try ZitadelDPoPSender(zitadelFakeSigner(), clock: issuer.clock)
        token = try await issuer.token(
            ZitadelJSONObject([("cnf", ["jkt": .string(try sender.thumbprint())])]))
        unbound = try await issuer.token()
    }

    // What the server sees: an internal address, and a proof for the given one.
    func send(_ scheme: String, _ value: String, for target: String? = nil, nonce: String? = nil) async throws
        -> ZitadelHttpResponse
    {
        var headers = ZitadelHeaders()
        if !scheme.isEmpty { headers.set("authorization", "\(scheme) \(value)") }
        if let target {
            let proven = try await sender.prove(
                ZitadelHttpRequest(url: target), token: try ZitadelAccessToken(value), nonce: nonce)
            headers.set("dpop", proven.headers["dpop"] ?? "")
        }
        return await respond(app.resource, ZitadelHttpRequest(url: "http://10.0.0.1:8080/orders", headers: headers))
    }
}

private enum Sent: Sendable {
    case proven, otherHost, noProof, noToken, stolen, stolenWithProof, unbound, unboundAsDpop

    func send(_ app: DpopApp) async throws -> ZitadelHttpResponse {
        switch self {
        case .proven: try await app.send("DPoP", app.token, for: orders)
        case .otherHost: try await app.send("DPoP", app.token, for: "https://evil.example.com/orders")
        case .noProof: try await app.send("DPoP", app.token)
        case .noToken: try await app.send("", "")
        case .stolen: try await app.send("Bearer", app.token)
        case .stolenWithProof: try await app.send("Bearer", app.token, for: orders)
        case .unbound: try await app.send("Bearer", app.unbound)
        case .unboundAsDpop: try await app.send("DPoP", app.unbound, for: orders)
        }
    }
}

@Suite private struct DPoP {
    @Test(
        arguments: [
            (Sent.proven, false, 200, []),
            (.otherHost, false, 401, ["DPoP error=\"invalid_dpop_proof\""]),
            (.noProof, false, 401, ["DPoP error=\"invalid_dpop_proof\""]),
            (.noToken, false, 401, ["DPoP resource_metadata=", "algs=\"RS256 PS256 ES256 ES384 EdDSA\""]),
            (.stolen, false, 401, ["DPoP error=\"invalid_token\""]),
            (.stolen, true, 401, ["Bearer error=\"invalid_token\""]),
            (.stolenWithProof, true, 401, ["Bearer error=\"invalid_token\""]),
            (.unbound, false, 401, ["DPoP error=\"invalid_token\""]),
            (.unbound, true, 200, []),
            (.unboundAsDpop, true, 401, ["DPoP error=\"invalid_token\"", "Bearer resource_metadata"]),
            (.noToken, true, 401, ["Bearer resource_metadata", "DPoP resource_metadata"]),
        ] as [(Sent, Bool, Int, [String])])
    private func answers(_ sent: Sent, _ mixed: Bool, _ status: Int, _ says: [String]) async throws {
        let response = try await sent.send(try await DpopApp(allowBearer: mixed))
        #expect(response.status == status)
        for text in says { #expect(challenges(response).contains(text), "\(challenges(response))") }
    }

    @Test(arguments: [true, false])
    func refusesTheDPoPSchemeWithTheTokenOnAnAPIWithoutAChecker(_ isBound: Bool) async throws {
        let app = try await DpopApp(checks: false)
        let response = try await app.send("DPoP", isBound ? app.token : app.unbound, for: orders)
        #expect(response.status == 401)
        #expect(challenges(response).hasPrefix("Bearer error=\"invalid_token\""))
    }

    @Test func namesAMissingScope() async throws {
        let app = try await DpopApp(scopes: ["x"])
        let response = try await app.send("DPoP", app.token, for: orders)
        #expect(response.status == 403)
        #expect(challenges(response).contains("DPoP error=\"insufficient_scope\", scope=\"x\""))
    }

    @Test func answers429ToAUserWithTooManyUnexpiredProofs() async throws {
        let app = try await DpopApp(maxProofsPerUser: 1)
        _ = try await app.send("DPoP", app.token, for: orders)
        let response = try await app.send("DPoP", app.token, for: orders)
        #expect(response.status == 429)
        #expect(response.headers["retry-after"] == "5")
        #expect(response.headers["www-authenticate"] == nil)
    }

    @Test func answers503WhenTheCheckCannotBeDone() async throws {
        let down = try ZitadelDPoPChecker(replay: ZitadelReplayGuard(DownCache()))
        let app = try await DpopApp(proofs: [down])
        let sender = try ZitadelDPoPSender(zitadelFakeSigner())
        let token = try await app.app.issuer.token(
            ZitadelJSONObject([("cnf", ["jkt": .string(try sender.thumbprint())])]))
        let request = try await sender.prove(
            ZitadelHttpRequest(url: orders), token: try ZitadelAccessToken(token), nonce: nil)
        let response = await respond(app.app.resource, request)
        #expect(response.status == 503)
        #expect(response.headers["www-authenticate"] == nil)
    }
}

private struct DownCache: ZitadelCache {
    struct Down: Error {}
    func get(_ key: String) async throws -> String? { nil }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {}
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { throw Down() }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        throw Down()
    }
}

@Suite private struct ADPoPNonceReachesTheClient {
    @Test func asksForANonceTakesItAndSendsTheNextOne() async throws {
        let sealer = try ZitadelSealer([try ZitadelSecret(zitadelTestSecret)])
        let app = try await DpopApp(nonce: sealer)
        let first = try await app.send("DPoP", app.token, for: orders)
        #expect(first.status == 401)
        #expect(challenges(first).contains("error=\"use_dpop_nonce\""))
        let asked = try #require(first.headers["dpop-nonce"])
        #expect(try await app.send("DPoP", app.token, for: orders, nonce: asked).status == 200)
        app.app.issuer.clock.advance(180)
        let old = try await app.send("DPoP", app.token, for: orders, nonce: asked)
        #expect(old.status == 200)
        #expect(old.headers["dpop-nonce"] != nil)
    }
}

private let algorithms = ["RS256", "PS256", "ES256", "ES384", "EdDSA"]

@Suite private struct TheDocumentOfADPoPAPI {
    @Test(arguments: [(false, false, false), (true, false, true), (true, true, false)])
    func describesTheAPIWithItsChecks(_ checks: Bool, _ allowBearer: Bool, _ required: Bool) async throws {
        let document = try await DpopApp(allowBearer: allowBearer, checks: checks).app.resource.document.json
        #expect(document["dpop_signing_alg_values_supported"]?.strings == (checks ? algorithms : nil))
        #expect(document["dpop_bound_access_tokens_required"]?.bool == (required ? true : nil))
    }
}

@Suite private struct ABodyStaysReadableAfterACheck {
    @Test func leavesTheSignedBodyToTheHandlerBehindAPublicAddress() async throws {
        let signer = zitadelFakeSigner()
        let issuer = ZitadelFakeIssuer()
        let checker = try ZitadelHttpSignatureChecker(keys: [try signer.publicKey()], clock: issuer.clock)
        let app = try App(try options(proofs: [checker]), issuer: issuer)
        let body = Data("order".utf8)
        let signed = try await ZitadelHttpSignatureSender(signer, clock: issuer.clock).prove(
            ZitadelHttpRequest(method: "POST", url: orders, body: body),
            token: try ZitadelAccessToken(try await issuer.token()), nonce: nil)
        // The signature covers the public address, the server sees its own.
        let seen = ZitadelHttpRequest(
            method: "POST", url: "http://10.0.0.1:8080/orders", headers: signed.headers, body: body)
        let response = await respond(app.resource, seen) { request, _ in request.body }
        #expect(response.status == 200)
        #expect(response.text == "order")
    }
}

@Test(arguments: [(["client"], address, 401), (["client"], "client", 200), ([], address, 200)])
private func aCustomListOfAudiencesReplacesTheAddress(
    _ listed: [String], _ audience: String, _ status: Int
) async throws {
    let app = try App()
    let resource = try app.auth.resource(
        try ZitadelResourceUrl(address),
        options: ZitadelProtectedResourceOptions(audiences: try listed.map { try ZitadelAudience($0) }))
    var headers = ZitadelHeaders()
    headers.set("authorization", try await app.bearer(ZitadelJSONObject([("aud", .string(audience))])))
    let response = await respond(resource, ZitadelHttpRequest(url: address, headers: headers))
    #expect(response.status == status)
}

@Test func readsTheKeysOfThatIssuerAndAsksNoOther() async throws {
    let named = ZitadelFakeIssuer()
    var config = try named.config()
    config.issuer = try ZitadelIssuer("https://app.example.net")
    let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: named.services))
    var options = ZitadelProtectedResourceOptions()
    options.audiences = [try ZitadelAudience(named.clientId)]
    let resource = try auth.resource(
        try ZitadelResourceUrl(address), options: options, issuer: try ZitadelIssuer(named.issuer))
    func status(_ token: String) async -> Int {
        var headers = ZitadelHeaders()
        headers.set("authorization", "Bearer \(token)")
        return await respond(resource, ZitadelHttpRequest(url: "\(address)/", headers: headers)).status
    }

    #expect(await status(try await named.token()) == 200)
    #expect(await status("opaque-token") == 401)
    #expect(named.requests.allSatisfy { $0.url.host == "issuer.example.com" })
}

@Test func aResourceAcceptsATokenWithoutAClientID() async throws {
    let issuer = ZitadelFakeIssuer()
    var config = try issuer.config()
    config.clientId = nil
    config.redirectURL = nil
    config.secrets = nil
    config.lifetime = nil
    let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: issuer.services))
    var options = ZitadelProtectedResourceOptions()
    options.audiences = [try ZitadelAudience(issuer.clientId)]
    let resource = try auth.resource(try ZitadelResourceUrl(address), options: options)
    var headers = ZitadelHeaders()
    let token = try await issuer.token()
    headers.set("authorization", "Bearer \(token)")
    #expect(await respond(resource, ZitadelHttpRequest(url: "\(address)/", headers: headers)).status == 200)
}
