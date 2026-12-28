import Foundation
import ZitadelAuth

/// One check that an implementation of a port must pass.
public struct ZitadelContractCase: Sendable {
    public let name: String
    public let run: @Sendable () async throws -> Void
}

public struct ZitadelContractFailure: Error, CustomStringConvertible {
    public let description: String
}

private func check(_ passed: Bool, _ what: String) throws {
    if !passed { throw ZitadelContractFailure(description: what) }
}

private func refused(_ work: () async throws -> Void) async -> String? {
    do {
        try await work()
        return nil
    } catch let error as ZitadelAuthError {
        return String(describing: error.code)
    } catch {
        return ""
    }
}

private func unique(_ name: String) -> String { "contract:\(UUID().uuidString):\(name)" }

private func one(_ name: String, _ run: @escaping @Sendable () async throws -> Void) -> [ZitadelContractCase] {
    [ZitadelContractCase(name: name, run: run)]
}

private func withCookies(_ cookies: [String]) -> ZitadelHttpRequest {
    var headers = ZitadelHeaders()
    let kept = cookies.map { String($0.prefix { $0 != ";" }) }.filter { !$0.hasSuffix("=") }
    headers.set("cookie", kept.joined(separator: "; "))
    return ZitadelHttpRequest(method: "GET", url: "https://app.example.com/", headers: headers)
}

private func verifies(_ algorithm: any ZitadelAlgorithm, _ key: ZitadelPublicKey, _ data: Data, _ signature: Data)
    throws
{
    try check(!algorithm.name.isEmpty && algorithm.name != "none", "the name")
    try check(algorithm.verify(key, data, signature), "a valid signature is refused")
    var changed = [UInt8](signature)
    changed[changed.count / 2] ^= 1
    try check(!algorithm.verify(key, data, Data(changed)), "a changed signature passes")
    try check(!algorithm.verify(key, data + Data([120]), signature), "changed data passes")
    try check(!algorithm.verify(key, data, Data()), "an empty signature passes")
}

public func zitadelAlgorithmContract(
    _ algorithm: any ZitadelAlgorithm, key: ZitadelPublicKey, data: Data, signature: Data
) -> [ZitadelContractCase] {
    one("accepts only the signature of the data") {
        try verifies(algorithm, key, data, signature)
    }
}

public func zitadelSignerContract(_ create: @escaping @Sendable () async throws -> any ZitadelSigner)
    -> [ZitadelContractCase]
{
    one("signs what its public key verifies") {
        let signer = try await create()
        let data = Data("header.payload".utf8)
        let signature = try await signer.sign(data)
        let key = try signer.publicKey()
        guard let algorithm = ZitadelStandardAlgorithms.all.first(where: { $0.name == key.algorithm }) else {
            throw ZitadelContractFailure(description: "unknown algorithm \(key.algorithm)")
        }
        try verifies(algorithm, key, data, signature)
    }
}

public func zitadelDecrypterContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelDecrypter, jwe: String, plaintext: String
) -> [ZitadelContractCase] {
    one("opens its token and no changed one") {
        let decrypter = try await create()
        try check(try await decrypter.decrypt(jwe) == plaintext, "another text")
        var chars = Array(jwe)
        let at = (chars.lastIndex(of: ".") ?? 0) + 3
        chars[at] = chars[at] == "A" ? "B" : "A"
        for bad in [String(chars), "a.b.c.d.e", ""] {
            try check(await refused { _ = try await decrypter.decrypt(bad) } != nil, "a changed token opens")
        }
    }
}

public func zitadelCredentialContract(_ create: @escaping @Sendable () async throws -> any ZitadelCredential)
    -> [ZitadelContractCase]
{
    one("adds its proof and keeps the request") {
        let credential = try await create()
        let url = "https://id.example.com/oauth/v2/token"
        for _ in 0..<2 {
            let out = try await credential.authenticate(
                ZitadelTokenRequest(url: url, body: [("grant_type", "client_credentials")]))
            try check(out.url == url && out.body.contains { $0.0 == "grant_type" }, "the request is lost")
        }
    }
}

public func zitadelProofSenderContract(_ create: @escaping @Sendable () async throws -> any ZitadelProofSender)
    -> [ZitadelContractCase]
{
    one("adds a proof and keeps the request") {
        let sender = try await create()
        let url = "https://api.example.com/orders?page=1"
        let request = ZitadelHttpRequest(method: "POST", url: url, body: Data("{\"a\":1}".utf8))
        let out = try await sender.prove(request, token: try ZitadelAccessToken("access"), nonce: "nonce")
        try check(out.method == "POST" && out.url == url, "the request is changed")
        try check(
            out.headers.values("authorization") + out.headers.values("dpop") + out.headers.values("signature") != [],
            "no proof is added")
        try check(out.body == request.body, "the body is lost")
    }
}

public func zitadelProofCheckerContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelProofChecker, claims: ZitadelClaims,
    proven: @escaping @Sendable () async throws -> ZitadelHttpRequest
) -> [ZitadelContractCase] {
    one("accepts only a valid proof") {
        let checker = try await create()
        _ = try await checker.check(try await proven(), claims: claims)
        var changed = try await proven()
        changed.method = "DELETE"
        for request in [changed, ZitadelHttpRequest(method: "GET", url: "https://api.example.com/")] {
            let code = await refused { _ = try await checker.check(request, claims: claims) }
            try check(code != nil && code != "", "a request passes or fails without a code")
        }
    }
}

public func zitadelAuthorizeStepContract(_ create: @escaping @Sendable () async throws -> any ZitadelAuthorizeStep)
    -> [ZitadelContractCase]
{
    one("accepts its own answer and keeps parameters") {
        let step = try await create()
        let out = try await step.prepare(ZitadelAuthorizeRequest(params: [("client_id", "app")]))
        try check(out.params.contains { $0 == ("client_id", "app") }, "a parameter is lost")
        _ = try await step.accept(
            ZitadelAuthorizeAnswer(
                params: [("code", "c"), ("state", out.state ?? "")], state: out.state ?? "", nonce: out.nonce ?? "",
                verifier: out.verifier ?? "", issuer: "https://id.example.com"))
    }
}

public func zitadelGrantContract(_ create: @escaping @Sendable () async throws -> any ZitadelGrant)
    -> [ZitadelContractCase]
{
    one("names its grant type and no client") {
        let grant = try await create()
        for _ in 0..<2 {
            let params = try await grant.parameters()
            try check(params.contains { $0.0 == "grant_type" && !$0.1.isEmpty }, "no grant_type")
            for name in ["client_id", "client_secret", "client_assertion"] {
                try check(!params.contains { $0.0 == name }, "the credential adds \(name), and the grant does not")
            }
        }
    }
}

public func zitadelTokenSourceContract(_ create: @escaping @Sendable () async throws -> any ZitadelTokenSource)
    -> [ZitadelContractCase]
{
    one("gives a token each time") {
        let source = try await create()
        for _ in 0..<2 { try check(!(try await source.token().reveal()).isEmpty, "no token") }
    }
}

public func zitadelLoginHookContract(_ create: @escaping @Sendable () async throws -> any ZitadelLoginHook)
    -> [ZitadelContractCase]
{
    one("keeps the user or refuses with a code") {
        let hook = try await create()
        let session = try zitadelFakeUserSession()
        do {
            let out = try await hook.afterLogin(session)
            try check(out.userId == session.userId && out.id == session.id, "another session")
        } catch is ZitadelAuthError {}
    }
}

public func zitadelUserSessionSourceContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelUserSessionSource
) -> [ZitadelContractCase] {
    one("saves, loads and ends a session") {
        let source = try await create()
        try check(try await source.load(withCookies([])) == nil, "a session without a cookie")
        let user = try zitadelFakeUserSession(clock: ZitadelSystemClock())
        let cookies = try await source.save(user)
        try check(!cookies.isEmpty, "no cookie")
        for cookie in cookies {
            let lower = cookie.lowercased()
            try check(lower.contains("; httponly") && lower.contains("; path=/"), "cookie attributes")
            try check(!lower.contains("; domain="), "a cookie for a domain")
        }
        guard let loaded = try await source.load(withCookies(cookies)), loaded.userId == user.userId else {
            throw ZitadelContractFailure(description: "the session is not loaded")
        }
        let ended = try await source.end(loaded)
        try check(ended.contains { $0.lowercased().contains("; max-age=0") }, "the cookie is not cleared")
    }
}

private func record(_ id: String, user: ZitadelUserId? = nil) throws -> ZitadelUserSessionRecord {
    ZitadelUserSessionRecord(
        id: try ZitadelSessionId(unique(id)), userId: try user ?? ZitadelUserId(unique("user")),
        serverSessionId: try ZitadelServerSessionId(unique("sid-\(id)")), data: "sealed",
        expiresAt: Date().addingTimeInterval(3600))
}

public func zitadelUserSessionStoreContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelUserSessionStore
) -> [ZitadelContractCase] {
    one("never brings a deleted session back") {
        let store = try await create()
        var first = try record("one")
        try check(try await store.read(first.id) == nil, "a record that was never created")
        try check(!(try await store.updateIfPresent(first)), "updated a missing record")
        try await store.create(first)
        let found = try await store.read(first.id)
        try check(found?.userId == first.userId && found?.data == "sealed", "the record is lost")
        first.data = "renewed"
        try check(try await store.updateIfPresent(first), "no update")
        try check(try await store.read(first.id)?.data == "renewed", "the update is lost")
        try await store.delete(first.id)
        try await store.delete(first.id)
        try check(!(try await store.updateIfPresent(first)), "updated a deleted session")
        try check(try await store.read(first.id) == nil, "the session is back")
    }
}

public func zitadelSessionIndexContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelUserSessionStore & ZitadelSessionIndex
) -> [ZitadelContractCase] {
    one("deletes by server session and by user") {
        let store = try await create()
        let first = try record("one")
        let second = try record("two", user: first.userId)
        let other = try record("other")
        for each in [first, second, other] { try await store.create(each) }
        func left() async throws -> String {
            var out = ""
            for each in [first, second, other] { out += try await store.read(each.id) == nil ? "0" : "1" }
            return out
        }
        try await store.deleteByServerSession(first.serverSessionId!)
        try check(try await left() == "011", "by server session")
        try await store.deleteByUser(first.userId)
        try check(try await left() == "001", "by user")
        try await store.deleteByUser(try ZitadelUserId(unique("nobody")))
    }
}

public func zitadelLogoutReceiverContract(_ create: @escaping @Sendable () async throws -> any ZitadelLogoutReceiver)
    -> [ZitadelContractCase]
{
    one("refuses what is not a logout message") {
        let receiver = try await create()
        let url = "https://app.example.com/auth/backchannel-logout"
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/x-www-form-urlencoded")
        var requests = [ZitadelHttpRequest(method: "GET", url: url)]
        for body in ["", "logout_token=nonsense", "logout_token=eyJhbGciOiJub25lIn0.e30."] {
            requests.append(ZitadelHttpRequest(method: "POST", url: url, headers: headers, body: Data(body.utf8)))
        }
        for request in requests { try check(await receiver.receive(request).status >= 400, "accepted") }
    }
}

public func zitadelTokenVerifierContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelTokenVerifier, valid: ZitadelAccessToken,
    expecting want: ZitadelExpectation
) -> [ZitadelContractCase] {
    one("accepts a token for its audience only") {
        let verifier = try await create()
        _ = try await verifier.verify(valid, expecting: want)
        var other = want
        other.audiences = [try ZitadelAudience("https://another.example.com")]
        let wrong = other
        try check(
            await refused { _ = try await verifier.verify(valid, expecting: wrong) } != nil,
            "a token for another audience passes")
        let code = await refused { _ = try await verifier.verify(try ZitadelAccessToken("nonsense"), expecting: want) }
        try check(code != nil && code != "", "nonsense passes or fails without a code")
    }
}

public func zitadelDeciderContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelDecider, questions: [ZitadelQuestion]
) -> [ZitadelContractCase] {
    one("answers each question the same way each time") {
        let decider = try await create()
        try check(try await decider.decide([]).isEmpty, "an answer without a question")
        let first = try await decider.decide(questions)
        try check(first.count == questions.count, "not one answer for each question")
        try check(try await decider.decide(questions) == first, "changes")
    }
}

public func zitadelGuardContract(_ create: @escaping @Sendable () async throws -> any ZitadelGuardInterface)
    -> [ZitadelContractCase]
{
    one("lets no request pass without a caller") {
        let guardian = try await create()
        for method in ["GET", "POST"] {
            let result = await guardian.decide(
                ZitadelHttpRequest(method: method, url: "https://app.example.com/private"),
                context: ZitadelGuardContext())
            if case .proceed = result { throw ZitadelContractFailure(description: "\(method) passes without a caller") }
        }
    }
}

public func zitadelDialectContract(_ create: @escaping @Sendable () async throws -> any ZitadelDialect)
    -> [ZitadelContractCase]
{
    one("reads the caller of the claims") {
        let dialect = try await create()
        let token = try ZitadelAccessToken("t")
        let principal = try dialect.principal(ZitadelJSONObject([("sub", "ada")]), token: token)
        try check(principal.id.value == "ada", "another caller")
        try check(
            await refused { _ = try dialect.principal(ZitadelClaims(), token: token) } != nil,
            "claims without sub give a caller")
        try check(
            !dialect.scopes(team: nil, idpHint: nil, projects: []).contains { $0.value.isEmpty }, "an empty scope")
    }
}

public func zitadelClockContract(_ create: @escaping @Sendable () async throws -> any ZitadelClock)
    -> [ZitadelContractCase]
{
    one("never goes back") {
        let clock = try await create()
        let first = clock.now()
        try await Task.sleep(nanoseconds: 5_000_000)
        try check(clock.now() >= first, "the time goes back")
    }
}

public func zitadelCacheContract(_ create: @escaping @Sendable () async throws -> any ZitadelCache)
    -> [ZitadelContractCase]
{
    [
        ZitadelContractCase(name: "does not find a missing key") {
            try check(try await create().get(unique("missing")) == nil, "a missing key")
        },
        ZitadelContractCase(name: "gives a value until it expires") {
            let cache = try await create()
            let key = unique("value")
            try await cache.put(key, "v", lifeSeconds: 1)
            try check(try await cache.get(key) == "v", "the value is lost")
            try await Task.sleep(nanoseconds: 1_100_000_000)
            try check(try await cache.get(key) == nil, "the value does not expire")
        },
        ZitadelContractCase(name: "lets one of 1,000 parallel adds win") {
            let cache = try await create()
            let key = unique("add")
            let won = try await withThrowingTaskGroup(of: Bool.self) { group in
                for _ in 0..<1000 { group.addTask { try await cache.addIfAbsent(key, lifeSeconds: 60) } }
                var count = 0
                for try await added in group where added { count += 1 }
                return count
            }
            try check(won == 1, "not exactly one add won")
        },
        ZitadelContractCase(name: "adds exactly the limit of 100 parallel keys of one owner") {
            let cache = try await create()
            let quota = ZitadelQuota(owner: unique("owner"), limit: 10)
            let outcomes = try await withThrowingTaskGroup(of: ZitadelAddOutcome.self) { group in
                for _ in 0..<100 {
                    group.addTask { try await cache.addWithinLimit(unique("key"), lifeSeconds: 60, quota: quota) }
                }
                var all: [ZitadelAddOutcome] = []
                for try await outcome in group { all.append(outcome) }
                return all
            }
            try check(outcomes.filter { $0 == .added }.count == 10, "not exactly the limit")
            try check(outcomes.filter { $0 == .overLimit }.count == 90, "not over the limit")
        },
        ZitadelContractCase(name: "finds a present key at the limit and keeps other owners free") {
            let cache = try await create()
            let key = unique("key")
            let quota = ZitadelQuota(owner: unique("owner"), limit: 1)
            let added = try await cache.addWithinLimit(key, lifeSeconds: 60, quota: quota)
            try check(added == .added, "not added")
            let repeated = try await cache.addWithinLimit(key, lifeSeconds: 60, quota: quota)
            try check(repeated == .present, "a repeat is not found")
            let more = try await cache.addWithinLimit(unique("key"), lifeSeconds: 60, quota: quota)
            try check(more == .overLimit, "the limit does not hold")
            let kept = try await cache.addWithinLimit(key, lifeSeconds: 60, quota: quota)
            try check(kept == .present, "a used key was removed")
            let other = ZitadelQuota(owner: unique("owner"), limit: 1)
            let free = try await cache.addWithinLimit(unique("key"), lifeSeconds: 60, quota: other)
            try check(free == .added, "another owner is refused")
        },
        ZitadelContractCase(name: "does not count an expired key") {
            let cache = try await create()
            let quota = ZitadelQuota(owner: unique("owner"), limit: 1)
            _ = try await cache.addWithinLimit(unique("key"), lifeSeconds: 1, quota: quota)
            try await Task.sleep(nanoseconds: 1_100_000_000)
            let next = try await cache.addWithinLimit(unique("key"), lifeSeconds: 1, quota: quota)
            try check(next == .added, "no room")
        },
    ]
}

private actor Running {
    var now = 0
    var most = 0
    var ran = 0
    func enter() {
        now += 1
        most = max(most, now)
    }
    func leave() {
        now -= 1
        ran += 1
    }
}

public func zitadelLockerContract(_ create: @escaping @Sendable () async throws -> any ZitadelLocker)
    -> [ZitadelContractCase]
{
    [
        ZitadelContractCase(name: "runs every job and never two at once") {
            let locker = try await create()
            let key = unique("lock")
            let running = Running()
            try await withThrowingTaskGroup(of: Void.self) { group in
                for _ in 0..<200 {
                    group.addTask {
                        try await locker.withLock(key, leaseSeconds: 60, waitSeconds: 60) {
                            await running.enter()
                            await Task.yield()
                            await running.leave()
                        }
                    }
                }
                try await group.waitForAll()
            }
            try check(await running.most == 1, "two jobs ran at once")
            try check(await running.ran == 200, "a job did not run")
        },
        ZitadelContractCase(name: "keeps the error of the job") {
            struct Wanted: Error {}
            do {
                try await create().withLock(unique("lock"), leaseSeconds: 60, waitSeconds: 60) { throw Wanted() }
            } catch is Wanted {
                return
            }
            throw ZitadelContractFailure(description: "the error of the job is lost")
        },
    ]
}

public func zitadelTokenStoreContract(_ create: @escaping @Sendable () async throws -> any ZitadelTokenStore)
    -> [ZitadelContractCase]
{
    one("keeps a value and takes it once") {
        let store = try await create()
        let key = unique("token")
        try check(try await store.get(key) == nil, "a missing key")
        try await store.put(key, "v", lifeSeconds: 60)
        try check(try await store.get(key) == "v", "the value is lost")
        try check(try await store.take(key) == "v", "take gives nothing")
        try check(try await store.take(key) == nil, "take gives a value twice")
    }
}

public func zitadelRegistrationContract(
    _ create: @escaping @Sendable () async throws -> any ZitadelRegistration, server: ZitadelServerMetadata
) -> [ZitadelContractCase] {
    one("gives one client for the server") {
        let registration = try await create()
        let first = try await registration.client(server)
        try check(first != nil, "no client")
        try check(try await registration.client(server)?.clientId == first?.clientId, "another client")
    }
}
