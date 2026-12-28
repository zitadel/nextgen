import Foundation
#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let callbackURL = "https://app.example.com/auth/callback"
private let resource = try! ZitadelResourceUrl("https://pay.example.com")
private let calendar = try! ZitadelResourceUrl("https://calendar.example.com")
private let projects = [resource: try! ZitadelProjectId("287")]

private func cookie(_ cookies: [String]) -> ZitadelHeaders {
    var headers = ZitadelHeaders()
    headers.set("cookie", String(cookies.first?.prefix { $0 != ";" } ?? ""))
    return headers
}

private struct Begun {
    let redirect: ZitadelRedirect
    let location: ZitadelURL
    var state: String { location.queryValue("state") ?? "" }

    func answer(_ query: String? = nil) -> ZitadelHttpRequest {
        ZitadelHttpRequest(
            url: "\(callbackURL)?\(query ?? "code=c&state=\(state)")", headers: cookie(redirect.cookies))
    }
}

private struct Setup {
    let issuer: ZitadelFakeIssuer
    let auth: ZitadelAuth

    init(_ change: (inout ZitadelAuthOptions) -> Void = { _ in }, scopes: [ZitadelScope] = []) throws {
        issuer = ZitadelFakeIssuer()
        var options = ZitadelAuthOptions(services: issuer.services)
        change(&options)
        var config = try issuer.config()
        config.scopes = scopes
        auth = try ZitadelAuth(config, options: options)
    }

    func begin(_ start: ZitadelLoginStartOptions = ZitadelLoginStartOptions()) async throws -> Begun {
        let redirect = try await auth.login.start(start)
        let location = try #require(ZitadelURL(redirect.location))
        issuer.nonce = location.queryValue("nonce")
        return Begun(redirect: redirect, location: location)
    }

    var exchanges: [ZitadelFakeRequest] { issuer.requests.filter { $0.url.path == "/token" } }
}

private func refusal(_ work: () async throws -> Void) async -> ZitadelErrorCode? {
    do {
        try await work()
        return nil
    } catch {
        return (error as? ZitadelAuthError)?.code
    }
}

private final class Puts: ZitadelCache, @unchecked Sendable {
    private let lock = NSLock()
    private let next: ZitadelMemoryCache
    private var found: [(String, String, Int)] = []
    var all: [(String, String, Int)] { lock.withLock { found } }

    init() throws { next = try ZitadelMemoryCache() }

    func get(_ key: String) async throws -> String? { try await next.get(key) }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        try await next.addIfAbsent(key, lifeSeconds: lifeSeconds)
    }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        try await next.addWithinLimit(key, lifeSeconds: lifeSeconds, quota: quota)
    }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        lock.withLock { found.append((key, value, lifeSeconds)) }
        try await next.put(key, value, lifeSeconds: lifeSeconds)
    }
}

@Suite private struct Login {
    @Test func startsWithPKCEStateNonceAndTheScopes() async throws {
        let setup = try Setup()
        let begun = try await setup.begin(
            ZitadelLoginStartOptions(team: try ZitadelTeamId("t1"), loginHint: "a@b.c", prompt: .login))
        let location = begun.location
        #expect(location.queryValue("response_type") == "code")
        #expect(location.queryValue("code_challenge_method") == "S256")
        #expect(location.queryValue("scope")?.contains("openid offline_access") == true)
        #expect(location.queryValue("scope")?.contains("urn:zitadel:iam:org:id:t1") == true)
        #expect(location.queryValue("login_hint") == "a@b.c")
        #expect(location.queryValue("prompt") == "login")
        let first = try #require(begun.redirect.cookies.first)
        #expect(first.hasPrefix("__Host-zitadel-attempt="))
        #expect(!first.contains(begun.state))
    }

    @Test(arguments: [
        ([], "openid offline_access"), (["email"], "openid email"), (["offline_access"], "openid offline_access"),
    ])
    func asksForTheConfiguredScopes(_ scopes: [String], _ expected: String) async throws {
        let setup = try Setup(scopes: try scopes.map(ZitadelScope.init))
        let asked = try await setup.begin().location.queryValue("scope") ?? ""
        #expect(asked.split(separator: " ").filter { !$0.hasPrefix("urn:") }.joined(separator: " ") == expected)
    }

    @Test func finishesAndCreatesASession() async throws {
        let setup = try Setup()
        let begun = try await setup.begin(ZitadelLoginStartOptions(returnTo: "/orders"))
        let result = try await setup.auth.login.finish(begun.answer())
        #expect(result.returnTo == "/orders")
        #expect(result.session.userId.value == "user-1")
        #expect(result.cookies.contains { $0.hasPrefix("__Host-zitadel-session=") })
        #expect(setup.exchanges.first?.value("code_verifier") != nil)
    }

    @Test func takesTheUserAndTheTeamOfTheLogin() async throws {
        let setup = try Setup()
        setup.issuer.logIn(.named("ada").inTeam(try ZitadelTeamId("acme")))
        let session = try await setup.auth.login.finish(try await setup.begin().answer()).session
        #expect(session.userId.value == "ada")
        #expect(session.team?.value == "acme")
        #expect(session.serverSessionId?.value == "session-of-ada")
        #expect(session.claims["nonce"] == nil)
        #expect(session.tokens.refreshToken != nil)
    }

    @Test func areTheScopesOfASessionWhoseAnswerNamesNone() async throws {
        let setup = try Setup()
        let begun = try await setup.begin(ZitadelLoginStartOptions(scopes: [try ZitadelScope("orders")]))
        let id = try await setup.issuer.token(
            ZitadelJSONObject([
                ("aud", .string(setup.issuer.clientId)), ("nonce", .string(setup.issuer.nonce ?? "")),
            ]))
        setup.issuer.answer("/token") {
            let body = #"{"access_token":"opaque","token_type":"Bearer","id_token":""# + id + #"","expires_in":60}"#
            return ZitadelHttpResponse(status: 200, body: Data(body.utf8))
        }
        let session = try await setup.auth.login.finish(begun.answer()).session
        #expect(session.tokens.scopes.map(\.value).joined(separator: " ") == begun.location.queryValue("scope"))
    }
}

@Suite private struct FinishRefusals {
    @Test func usesAnAttemptOnce() async throws {
        let setup = try Setup()
        let begun = try await setup.begin()
        _ = try await setup.auth.login.finish(begun.answer())
        #expect(await refusal { _ = try await setup.auth.login.finish(begun.answer()) } == .callbackInvalid)
    }

    @Test(arguments: [
        ("code=c&state=wrong", ZitadelErrorCode.callbackInvalid),
        ("error=access_denied&state=STATE", .loginRefused),
        ("state=STATE", .callbackInvalid),
        ("code=c&state=STATE&iss=https://evil.example", .issuerMismatch),
    ])
    func refusesTheAnswer(_ query: String, _ code: ZitadelErrorCode) async throws {
        let setup = try Setup()
        let begun = try await setup.begin()
        let answer = begun.answer(query.replacingOccurrences(of: "STATE", with: begun.state))
        #expect(await refusal { _ = try await setup.auth.login.finish(answer) } == code)
        #expect(setup.exchanges.isEmpty)
    }

    @Test func refusesAnAnswerWithoutTheAttemptCookie() async throws {
        let setup = try Setup()
        let begun = try await setup.begin()
        let bare = ZitadelHttpRequest(url: "\(callbackURL)?code=c&state=\(begun.state)")
        #expect(await refusal { _ = try await setup.auth.login.finish(bare) } == .callbackInvalid)
    }

    @Test func refusesAnExpiredAttempt() async throws {
        let setup = try Setup()
        let begun = try await setup.begin()
        setup.issuer.clock.advance(601)
        #expect(await refusal { _ = try await setup.auth.login.finish(begun.answer()) } == .callbackInvalid)
    }

    @Test func refusesAnIdTokenWithAnotherNonce() async throws {
        let setup = try Setup()
        let begun = try await setup.begin()
        setup.issuer.nonce = "other"
        #expect(await refusal { _ = try await setup.auth.login.finish(begun.answer()) } == .tokenInvalid)
    }

    @Test func refusesAnotherTeamThanTheRequestedOne() async throws {
        let setup = try Setup()
        let begun = try await setup.begin(ZitadelLoginStartOptions(team: try ZitadelTeamId("t1")))
        #expect(await refusal { _ = try await setup.auth.login.finish(begun.answer()) } == .loginRefused)
    }

    @Test func keepsTheEntryOfARefusedCodeForOneSecondOnly() async throws {
        let issuer = ZitadelFakeIssuer()
        let puts = try Puts()
        let auth = try ZitadelAuth(
            issuer.config(),
            options: ZitadelAuthOptions(
                services: ZitadelServices(http: issuer, clock: issuer.clock, cache: puts)))
        issuer.answer("/token") {
            ZitadelHttpResponse(status: 400, body: Data(#"{"error":"invalid_grant"}"#.utf8))
        }
        let redirect = try await auth.login.start()
        let state = ZitadelURL(redirect.location)?.queryValue("state") ?? ""
        let answer = ZitadelHttpRequest(
            url: "\(callbackURL)?code=c&state=\(state)", headers: cookie(redirect.cookies))
        #expect(await refusal { _ = try await auth.login.finish(answer) } == .serverRefused)
        #expect(puts.all.contains { $0.0.hasPrefix("zitadel:attempt:") && $0.1 == "" && $0.2 == 1 })
    }

    @Test(arguments: [
        (ZitadelJSON.string("other"), false), (ZitadelJSON(1), false), (ZitadelJSON.string(""), false),
        (ZitadelJSON.array(["client-1"]), false),
        (ZitadelJSON.string("client-1"), true),
    ])
    func checksTheAuthorizedPartyOfTheIdToken(_ party: ZitadelJSON, _ accepted: Bool) async throws {
        let setup = try Setup()
        setup.issuer.claims["azp"] = party
        let begun = try await setup.begin()
        let code = await refusal { _ = try await setup.auth.login.finish(begun.answer()) }
        #expect(code == (accepted ? nil : .tokenInvalid))
    }
}

private struct Refusing: ZitadelLoginHook {
    struct Blocked: Error {}
    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession { throw Blocked() }
}

private struct Changing: ZitadelLoginHook {
    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession {
        var next = session
        next.userId = try ZitadelUserId("x")
        return next
    }
}

@Suite private struct HookRefuses {
    @Test func runsTheHooksAndKeepsTheCauseOfARefusal() async throws {
        let setup = try Setup { $0.loginHooks = [Refusing()] }
        let begun = try await setup.begin()
        do {
            _ = try await setup.auth.login.finish(begun.answer())
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.code == .loginRefused)
            #expect(error.cause is Refusing.Blocked)
        }
    }

    @Test func doesNotLetAHookChangeTheUser() async throws {
        let setup = try Setup { $0.loginHooks = [Changing()] }
        let begun = try await setup.begin()
        #expect(await refusal { _ = try await setup.auth.login.finish(begun.answer()) } == .configInvalid)
    }
}

@Test private func AssuranceRefused() async throws {
    let setup = try Setup()
    let begun = try await setup.begin(ZitadelLoginStartOptions(assurance: ZitadelAssurance(mfa: true)))
    #expect(await refusal { _ = try await setup.auth.login.finish(begun.answer()) } == .assuranceRequired)
}

private struct Changes: ZitadelAuthorizeStep {
    let name: String
    let appends: Bool
    func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest {
        var out = request
        if appends { out.params.append((name, "mine")) } else { out.set(name, "mine") }
        return out
    }
    func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer { answer }
}

@Suite private struct OwnStepCannotReplaceSecurityValues {
    @Test(arguments: [("scope", false), ("request", false), ("state", false), ("scope", true), ("state", true)])
    func refusesAStepThatChangesIt(_ name: String, _ appends: Bool) async throws {
        let setup = try Setup { $0.authorizeSteps = [Changes(name: name, appends: appends)] }
        do {
            _ = try await setup.auth.login.start()
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.field == "authorizeSteps")
        }
    }
}

@Test private func SecondTabStaysValid() async throws {
    let setup = try Setup()
    let first = try await setup.begin()
    let second = try await setup.auth.login.start(
        request: ZitadelHttpRequest(url: callbackURL, headers: cookie(first.redirect.cookies)))
    setup.issuer.nonce = first.location.queryValue("nonce")
    let answer = ZitadelHttpRequest(
        url: "\(callbackURL)?code=c&state=\(first.state)", headers: cookie(second.cookies))
    _ = try await setup.auth.login.finish(answer)
}

@Suite private struct TheSessionKeepsTheResourcesOfTheLogin {
    @Test func asksForTheAudienceOfTheProjectOfEachResource() async throws {
        let begun = try await Setup().begin(ZitadelLoginStartOptions(resources: [resource], projects: projects))
        #expect(begun.location.queryValue("scope")?.contains("project:id:287:aud") == true)
    }

    @Test func refusesAProjectOfAResourceThatTheLoginDoesNotAskFor() async throws {
        let setup = try Setup()
        let code = await refusal {
            _ = try await setup.auth.login.start(ZitadelLoginStartOptions(projects: projects))
        }
        #expect(code == .configInvalid)
    }

    @Test func namesEveryResourceInTheCodeExchange() async throws {
        let setup = try Setup()
        let begun = try await setup.begin(
            ZitadelLoginStartOptions(resources: [resource, calendar], projects: projects))
        _ = try await setup.auth.login.finish(begun.answer())
        let sent = setup.exchanges.first?.body.filter { $0.0 == "resource" }.map(\.1)
        #expect(sent == [resource.value, calendar.value])
    }

    @Test func keepsTheResourcesAndTheirProjectsInTheSession() async throws {
        let setup = try Setup()
        let begun = try await setup.begin(
            ZitadelLoginStartOptions(resources: [resource, calendar], projects: projects))
        let session = try await setup.auth.login.finish(begun.answer()).session
        #expect(session.requestedResources.count == 2)
        #expect(session.requestedResources[resource] == .some("287"))
        #expect(session.requestedResources[calendar] == .some(nil))
    }
}

@Test private func Loopback() async throws {
    let issuer = ZitadelFakeIssuer()
    var config = try issuer.config()
    config.redirectURL = nil
    config.secrets = nil
    config.lifetime = nil
    let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: issuer.services))
    let loopback = ZitadelLoopbackLogin(auth.login)

    let tokens = try await loopback.login { address in
        let back = try await issuer.send(ZitadelHttpRequest(url: address)).headers["location"] ?? ""
        let wrong = ZitadelURL(back)!.origin + "/callback?code=c&state=other"
        let session = URLSession(configuration: .ephemeral)
        let refused = try await session.data(from: URL(string: wrong)!).1
        #expect((refused as? HTTPURLResponse)?.statusCode == 404)
        let accepted = try await session.data(from: URL(string: back)!).1
        #expect((accepted as? HTTPURLResponse)?.statusCode == 200)
    }
    #expect(tokens.refreshToken != nil)

    do {
        _ = try await loopback.login(timeout: 0.05) { _ in }
        Issue.record("no wait")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .tryAgain)
    }
    do {
        _ = try await loopback.login { _ in throw CancellationError() }
        Issue.record("opened")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .loginRefused)
    }
}
