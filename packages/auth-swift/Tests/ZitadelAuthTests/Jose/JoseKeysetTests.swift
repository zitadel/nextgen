import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

/// A key set endpoint that the test can change.
private actor Server {
    var answers: [ZitadelHttpResponse] = []
    var kids: [String] = []
    private(set) var requests = 0
    private let jwk: ZitadelJSONObject

    init(_ kids: [String] = ["key-1"]) throws {
        jwk = try zitadelFakeSigner().publicKey().jwk
        self.kids = kids
    }

    func publish(_ kids: [String]) { self.kids = kids }
    func answer(_ responses: ZitadelHttpResponse...) { answers = responses }

    func next() -> ZitadelHttpResponse {
        requests += 1
        if answers.count > 1 { return answers.removeFirst() }
        if let fixed = answers.first { return fixed }
        return .json(["keys": .array(kids.map { key($0) })])
    }

    func key(_ kid: String) -> ZitadelJSON {
        var out = jwk
        out["kid"] = .string(kid)
        return .object(out)
    }
}

private func services(
    _ server: Server, clock: ZitadelFixedClock = ZitadelFixedClock(), cache: (any ZitadelCache)? = nil
) -> ZitadelServices {
    ZitadelServices(http: ZitadelClosureHttpClient { _ in await server.next() }, clock: clock, cache: cache)
}

private struct Setup {
    let server: Server
    let clock = ZitadelFixedClock()
    let set: ZitadelKeySet

    init() throws {
        server = try Server()
        set = ZitadelKeySet(url: "https://a.example/keys", services: services(server, clock: clock))
    }
}

private func code(_ set: ZitadelKeySet, _ keyId: String? = nil) async -> String? {
    await errorCode { _ = try await set.keys(keyId) }
}

@Suite private struct FixedKeySet {
    @Test func takesTheKeyOfAFixedList() async throws {
        let signer = zitadelFakeSigner(keyId: "a")
        let jwt = ZitadelJwt(clock: ZitadelFixedClock())
        let token = try await jwt.sign(["exp": ZitadelJSON(1_767_225_610)], signer: signer)
        let key = try signer.publicKey()
        #expect(await errorCode { _ = try await jwt.verify(token, keys: { _ in [key] }) } == nil)
        let another = ZitadelPublicKey(jwk: key.jwk, algorithm: "RS256", keyId: key.keyId)
        #expect(await errorCode { _ = try await jwt.verify(token, keys: { _ in [another] }) } == "token_invalid")
    }
}

@Suite private struct KeySetCachesAndLimitsRequests {
    @Test func cachesTheKeysAndLimitsReadsForUnknownKeyIds() async throws {
        let setup = try Setup()
        _ = try await setup.set.keys("key-1")
        _ = try await setup.set.keys("key-1")
        _ = try await setup.set.keys("other")
        #expect(await setup.server.requests == 1)
        setup.clock.advance(29)
        _ = try await setup.set.keys("other")
        #expect(await setup.server.requests == 1)
        setup.clock.advance(2)
        _ = try await setup.set.keys("other")
        #expect(await setup.server.requests == 2)
    }

    @Test(arguments: [(599.0, 1), (601.0, 2)])
    func readsKnownKeysAgainSecondsLaterReads(_ seconds: Double, _ reads: Int) async throws {
        let setup = try Setup()
        _ = try await setup.set.keys("key-1")
        setup.clock.advance(seconds)
        _ = try await setup.set.keys("key-1")
        for _ in 0..<100 where await setup.server.requests < reads { try await Task.sleep(for: .milliseconds(10)) }
        #expect(await setup.server.requests == reads)
    }
}

@Suite private struct KeySetFetchesARotatedKeyAfterTheSharedCache {
    private let address = "https://c.example/keys"

    private func shared() throws -> (Server, ZitadelServices) {
        let server = try Server(["old"])
        return (server, services(server, cache: try ZitadelMemoryCache()))
    }

    @Test func letsASecondKeySetStartWithoutARequest() async throws {
        let (server, services) = try shared()
        _ = try await ZitadelKeySet(url: address, services: services).keys("old")
        _ = try await ZitadelKeySet(url: address, services: services).keys("old")
        #expect(await server.requests == 1)
    }

    @Test func isReadAgainFromTheServerForAKeyThatItLacks() async throws {
        let (server, services) = try shared()
        _ = try await ZitadelKeySet(url: address, services: services).keys("old")
        await server.publish(["new"])
        let keys = try await ZitadelKeySet(url: address, services: services).keys("new")
        #expect(keys.compactMap(\.keyId?.value) == ["new"])
    }

    @Test func readsARotatedKeyAfterACachedOne() async throws {
        let (server, services) = try shared()
        _ = try await ZitadelKeySet(url: address, services: services).keys("old")
        await server.publish(["new"])
        let second = ZitadelKeySet(url: address, services: services)
        _ = try await second.keys("old")
        #expect(try await second.keys("new").compactMap(\.keyId?.value) == ["new"])
    }

    @Test func readsTheServerForAKeyThatTheSharedCacheDoesNotHave() async throws {
        let (server, services) = try shared()
        _ = try await ZitadelKeySet(url: address, services: services).keys("old")
        await server.publish(["old", "new"])
        let second = ZitadelKeySet(url: address, services: services)
        async let first = second.keys("old")
        async let found = second.keys("new")
        _ = try await first
        #expect(try await found.compactMap(\.keyId?.value) == ["old", "new"])
        #expect(await server.requests == 2)
    }
}

@Test private func GivesServerUnavailableWhenTheServerCannotBeReached() async {
    let http = ZitadelClosureHttpClient { _ in throw URLError(.cannotConnectToHost) }
    let set = ZitadelKeySet(url: "https://unreachable.example/keys", services: ZitadelServices(http: http))
    #expect(await code(set) == "server_unavailable")
}

@Suite private struct KeySetUnavailable {
    @Test func keepsTheOtherKeysWhenOneEntryIsNull() async throws {
        let setup = try Setup()
        await setup.server.answer(.json(["keys": [.null, await setup.server.key("key-1")]]))
        #expect(try await setup.set.keys().count == 1)
    }

    @Test func givesServerUnavailableWithoutAnyKey() async throws {
        let setup = try Setup()
        await setup.server.answer(ZitadelHttpResponse(status: 500))
        #expect(await code(setup.set) == "server_unavailable")
    }

    @Test func asksAgainAtOnceWhileItHasNoKey() async throws {
        let setup = try Setup()
        await setup.server.answer(
            ZitadelHttpResponse(status: 500), .json(["keys": [await setup.server.key("key-1")]]))
        #expect(await code(setup.set) == "server_unavailable")
        #expect(try await setup.set.keys().count == 1)
    }

    @Test func givesServerUnavailableForAnUnknownKeyAfterAFailedFetch() async throws {
        let setup = try Setup()
        _ = try await setup.set.keys("key-1")
        setup.clock.advance(31)
        await setup.server.answer(ZitadelHttpResponse(status: 500))
        #expect(await code(setup.set, "new") == "server_unavailable")
        #expect(await code(setup.set, "new") == "server_unavailable")
        #expect(try await setup.set.keys("key-1").count == 1)
        #expect(await setup.server.requests == 2)
    }
}

private func unusable() throws -> [ZitadelJSON] {
    var jwk = try zitadelFakeSigner().publicKey().jwk
    jwk["use"] = "enc"
    let new = ZitadelJSON.object(ZitadelJSONObject([("kty", .string("new"))]))
    let signOnly = try withOps("no", "sign")
    return [["keys": []], [:], ["keys": [.object(jwk), new]], ["keys": [signOnly]]]
}

private func withOps(_ kid: String, _ operation: String?) throws -> ZitadelJSON {
    var jwk = try zitadelFakeSigner().publicKey().jwk
    jwk["key_ops"] = operation.map { .array([.string($0)]) }
    jwk["kid"] = .string(kid)
    return .object(jwk)
}

@Suite private struct KeySetAnswerWithoutAUsableKey {
    private let address = "https://f.example/keys"
    private let cacheKey = "zitadel:keys:https://f.example/keys"

    @Test func skipsAKeyWhoseKeyOpsLacksVerify() async throws {
        let server = try Server()
        let keys = ZitadelJSON.array([
            try withOps("no", "sign"),
            try withOps("yes", "verify"),
            try withOps("plain", nil),
        ])
        await server.answer(.json(["keys": keys]))
        let set = ZitadelKeySet(url: address, services: services(server))
        #expect(try await set.keys().compactMap(\.keyId?.value) == ["yes", "plain"])
    }

    @Test func usesTheKeysFor24HoursAfterTheirFetchAlsoFromTheSharedCache() async throws {
        let server = try Server()
        let clock = ZitadelFixedClock()
        let shared = services(server, clock: clock, cache: try ZitadelMemoryCache())
        let first = ZitadelKeySet(url: address, services: shared)
        _ = try await first.keys("key-1")
        await server.answer(ZitadelHttpResponse(status: 500))
        clock.advance(82_800)
        let second = ZitadelKeySet(url: address, services: shared)
        #expect(try await second.keys("key-1").count == 1)
        clock.advance(3599)
        #expect(try await first.keys("key-1").count == 1)
        clock.advance(2)
        #expect(await code(first, "key-1") == "server_unavailable")
        #expect(await code(second, "key-1") == "server_unavailable")
    }

    @Test func keepsTheKeysAndTheSharedCache() async throws {
        for body in try unusable() {
            let server = try Server()
            let clock = ZitadelFixedClock()
            let cache = try ZitadelMemoryCache()
            let set = ZitadelKeySet(url: address, services: services(server, clock: clock, cache: cache))
            _ = try await set.keys("key-1")
            let stored = try await cache.get(cacheKey)
            await server.answer(.json(body))
            clock.advance(31)
            #expect(await code(set, "new") == "server_unavailable")
            #expect(await code(set, "new") == "server_unavailable")
            #expect(try await set.keys("key-1").count == 1)
            #expect(try await cache.get(cacheKey) == stored)
            #expect(await server.requests == 2)
        }
    }

    @Test func failsTheFirstLoadAndCachesNothing() async throws {
        for body in try unusable() {
            let server = try Server()
            let cache = try ZitadelMemoryCache()
            let set = ZitadelKeySet(url: address, services: services(server, cache: cache))
            await server.answer(.json(body))
            #expect(await code(set) == "server_unavailable")
            #expect(try await cache.get(cacheKey) == nil)
        }
    }

    @Test func readsTheServerWhenTheSharedCacheHoldsSuchABody() async throws {
        for body in try unusable() {
            let server = try Server()
            let cache = try ZitadelMemoryCache()
            try await cache.put(cacheKey, body.text(), lifeSeconds: 60)
            let set = ZitadelKeySet(url: address, services: services(server, cache: cache))
            #expect(try await set.keys().count == 1)
            #expect(await server.requests == 1)
        }
    }
}

@Suite private struct KeySetFollowsTheOtherLibraries {
    @Test func neverUsesAKeyWhoseAlgorithmIsNoText() async throws {
        var jwk = try zitadelFakeSigner().publicKey().jwk
        jwk["alg"] = 5
        let body = ZitadelJSON.object(ZitadelJSONObject([("keys", .array([.object(jwk)]))]))
        #expect(ZitadelKeySet.publicKeys(body.text()).map(\.algorithm) == [""])
    }

    @Test func readsTheServerAfterAFailedFetchAndALoadFromTheCache() async throws {
        let server = try Server(["1"])
        let services = services(server, cache: try ZitadelMemoryCache())
        let first = ZitadelKeySet(url: "https://e.example/keys", services: services)
        await server.answer(ZitadelHttpResponse(status: 500))
        #expect(await code(first) == "server_unavailable")
        await server.answer()
        _ = try await ZitadelKeySet(url: "https://e.example/keys", services: services).keys("1")
        await server.publish(["1", "2"])
        async let known = first.keys("1")
        async let found = first.keys("2")
        _ = try await known
        #expect(try await found.compactMap(\.keyId?.value) == ["1", "2"])
    }
}

private struct DownCache: ZitadelCache {
    struct Down: Error {}

    func get(_ key: String) async throws -> String? { throw Down() }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws { throw Down() }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { throw Down() }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws -> ZitadelAddOutcome {
        throw Down()
    }
}

@Test private func readsTheKeysFromTheServer() async throws {
    let set = ZitadelKeySet(url: "https://a.example/keys", services: services(try Server(), cache: DownCache()))
    #expect(await code(set, "key-1") == nil)
    #expect(try await set.keys("key-1").count == 1)
}
