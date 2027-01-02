import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let key = "signing-key"
private let hook = "https://app.example.com/hook"

private func mac(_ text: String, _ secret: String = key) -> String {
    HMAC<SHA256>.authenticationCode(for: Data(text.utf8), using: SymmetricKey(data: Data(secret.utf8)))
        .map { String(format: "%02x", $0) }.joined()
}

private func request(_ header: String?, _ body: String) -> ZitadelHttpRequest {
    var headers = ZitadelHeaders()
    if let header { headers.set("zitadel-signature", header) }
    return ZitadelHttpRequest(method: "POST", url: hook, headers: headers, body: Data(body.utf8))
}

private struct Setup {
    let clock = ZitadelFixedClock()

    func verifier(
        replay: ZitadelReplayGuard? = nil, decrypter: (any ZitadelDecrypter)? = nil,
        keys: ZitadelWebhookVerifier.Keys? = nil, secret: String = key
    ) throws -> ZitadelWebhookVerifier {
        try ZitadelWebhookVerifier(
            try ZitadelSecret(secret), clock: clock, bodyLimit: 100, decrypter: decrypter, keys: keys, replay: replay)
    }

    func call(_ body: String, signed: String? = nil, age: Int = 0, secret: String = key) -> ZitadelHttpRequest {
        let time = Int(clock.now().timeIntervalSince1970) - age
        let code = mac("\(time).\(signed ?? body)", secret)
        return request("t=\(time),v1=\(String(repeating: "0", count: 64)),v1=\(code)", body)
    }
}

private func replayGuard(_ clock: any ZitadelClock) throws -> ZitadelReplayGuard {
    ZitadelReplayGuard(try ZitadelMemoryCache(clock: clock))
}

private func code(_ verifier: ZitadelWebhookVerifier, _ request: ZitadelHttpRequest) async -> String? {
    await errorCode { _ = try await verifier.verify(request) }
}

@Test private func RefusesARepeatedCallWithoutAConfiguredGuard() async throws {
    let setup = Setup()
    let verifier = try setup.verifier()
    let call = setup.call("1")
    _ = try await verifier.verify(call)
    #expect(await code(verifier, call) == "webhook_invalid")
}

@Test private func AcceptsARepeatedCallWhenTheGuardIsOff() async throws {
    let setup = Setup()
    let verifier = try ZitadelWebhookVerifier(try ZitadelSecret(key), clock: setup.clock, replayProtection: false)
    let call = setup.call("1")
    _ = try await verifier.verify(call)
    #expect(await code(verifier, call) == nil)
}

@Test private func IsRefusedWhenTheHeaderHasOneMoreSignature() async throws {
    let setup = Setup()
    let verifier = try setup.verifier(replay: replayGuard(setup.clock))
    let first = setup.call("1")
    _ = try await verifier.verify(first)
    var again = first
    again.headers.set("zitadel-signature", "\(first.headers["zitadel-signature"] ?? ""),v1=00")
    #expect(await code(verifier, again) == "webhook_invalid")
}

@Test(arguments: [true, false])
private func ASignatureAmongManyIsFoundOnlyWhenItMatches(_ valid: Bool) async throws {
    let setup = Setup()
    let time = Int(setup.clock.now().timeIntervalSince1970)
    let good = mac("\(time).1")
    let near = String(good.dropLast()) + (good.hasSuffix("0") ? "1" : "0")
    let call = request("t=\(time),v1=\(near),v1=00,v1=\(valid ? good : near)", "1")
    #expect(await code(try setup.verifier(), call) == (valid ? nil : "webhook_invalid"))
}

@Test private func IsRefusedAtTheLastMomentOfItsWindow() async throws {
    let setup = Setup()
    let verifier = try setup.verifier(replay: replayGuard(setup.clock))
    let time = Int(setup.clock.now().timeIntervalSince1970) + 300
    let call = request("t=\(time),v1=\(mac("\(time).1"))", "1")
    _ = try await verifier.verify(call)
    setup.clock.advance(600)
    #expect(await code(verifier, call) == "webhook_invalid")
}

private struct Opens: ZitadelDecrypter {
    let token: String
    func decrypt(_ value: String) async throws -> String { token }
}

@Suite private struct EncryptedBody {
    private func signed(_ clock: any ZitadelClock, _ signer: any ZitadelSigner) async throws -> String {
        try await ZitadelJwt(clock: clock).sign(["a": ZitadelJSON(1)], signer: signer)
    }

    @Test func opensAnEncryptedBodyOnlyWithAGoodSignatureInside() async throws {
        let setup = Setup()
        let signer = zitadelFakeSigner()
        let published = try signer.publicKey()
        func verifier(_ token: String) throws -> ZitadelWebhookVerifier {
            try setup.verifier(decrypter: Opens(token: token), keys: { _ in [published] })
        }
        let body = try await verifier(try await signed(setup.clock, signer)).verify(setup.call("a.b.c.d.e"))
        #expect(String(decoding: body, as: UTF8.self) == "{\"a\":1}")
        let other = try await signed(setup.clock, zitadelFakeSigner())
        #expect(await code(try verifier(other), setup.call("a.b.c.d.e")) == "webhook_invalid")
    }

    @Test func passesOnThatTheKeysCannotBeReadNow() async throws {
        let setup = Setup()
        let inner = try await signed(setup.clock, zitadelFakeSigner())
        let verifier = try setup.verifier(
            decrypter: Opens(token: inner), keys: { _ in throw ZitadelAuthError(.serverUnavailable) })
        #expect(await code(verifier, setup.call("a.b.c.d.e")) == "server_unavailable")
    }

    @Test func refusesABodyThatIsNotEncrypted() async throws {
        let setup = Setup()
        let verifier = try setup.verifier(decrypter: Opens(token: ""), keys: { _ in [] })
        #expect(await code(verifier, setup.call("{\"a\":1}")) == "webhook_invalid")
    }
}

private let refusedCalls: [(String, String, Int)] = [
    ("b", "a", 0), ("a", "a", 301), ("a", "a", -301),
    (String(repeating: "a", count: 101), String(repeating: "a", count: 101), 0), ("a.b.c.d.e", "a.b.c.d.e", 0),
]

@Suite private struct Verify {
    @Test func returnsTheSignedBody() async throws {
        let setup = Setup()
        let body = try await setup.verifier().verify(setup.call("{\"a\":1}"))
        #expect(String(decoding: body, as: UTF8.self) == "{\"a\":1}")
    }

    @Test(arguments: refusedCalls)
    func refusesACall(_ body: String, _ signed: String, _ age: Int) async throws {
        let setup = Setup()
        #expect(await code(try setup.verifier(), setup.call(body, signed: signed, age: age)) == "webhook_invalid")
    }

    @Test func refusesARepeatedCallAndOneWithoutASignature() async throws {
        let setup = Setup()
        let verifier = try setup.verifier(replay: replayGuard(setup.clock))
        let call = setup.call("1")
        _ = try await verifier.verify(call)
        #expect(await code(verifier, call) == "webhook_invalid")
        #expect(await code(verifier, request(nil, "a")) == "webhook_invalid")
    }

    @Test func isRefused() async throws {
        let secret = String(repeating: "k", count: 32)
        let verifier = try ZitadelWebhookVerifier(
            try ZitadelSecret(secret), clock: ZitadelFixedClock(Date(timeIntervalSince1970: 1000)))
        #expect(await code(verifier, request("t=1000,v1=\(mac("1000.plain", secret))", "plain")) == "webhook_invalid")
    }

    @Test(arguments: ["tolerance", "bodyLimit", "decrypter", "keys"])
    func refusesAWrong(_ setting: String) throws {
        let secret = try ZitadelSecret(String(repeating: "k", count: 32))
        let none: ZitadelWebhookVerifier.Keys = { _ in [] }
        do {
            _ = try ZitadelWebhookVerifier(
                secret, toleranceSeconds: setting == "tolerance" ? 0 : 300, bodyLimit: setting == "bodyLimit" ? 0 : 1,
                decrypter: setting == "decrypter" ? Opens(token: "") : nil,
                keys: setting == "keys" ? none : nil)
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.field == (setting == "keys" ? "decrypter" : setting))
        }
    }
}

private let webhookCases: [Vector] = [
    Vector(
        id: "valid",
        value: [
            "name": "valid",
            "header": "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": "{\"event\":\"user.created\"}",
            "valid": true,
        ]),
    Vector(
        id: "second signature matches",
        value: [
            "name": "second signature matches",
            "header": "t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": "{\"event\":\"user.created\"}",
            "valid": true,
        ]),
    Vector(
        id: "changed body",
        value: [
            "name": "changed body",
            "header": "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": "{\"event\":\"user.created\"} ",
            "valid": false,
        ]),
    Vector(
        id: "old",
        value: [
            "name": "old",
            "header": "t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea",
            "body": "{\"event\":\"user.created\"}",
            "valid": false,
        ]),
    Vector(
        id: "future",
        value: [
            "name": "future",
            "header": "t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67",
            "body": "{\"event\":\"user.created\"}",
            "valid": false,
        ]),
    Vector(
        id: "no time",
        value: [
            "name": "no time",
            "header": "v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
            "body": "{\"event\":\"user.created\"}",
            "valid": false,
        ]),
    Vector(
        id: "no signature",
        value: [
            "name": "no signature",
            "header": "t=1800000000",
            "body": "{\"event\":\"user.created\"}",
            "valid": false,
        ]),
    Vector(
        id: "not JSON",
        value: [
            "name": "not JSON",
            "header": "t=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5",
            "body": "x",
            "valid": false,
        ]),
]

@Test(arguments: webhookCases)
private func WebhookVectors(_ one: Vector) async throws {
    let verifier = try ZitadelWebhookVerifier(
        try ZitadelSecret("0123456789abcdef0123456789abcdef"), clock: clockAt(1800000000),
        toleranceSeconds: 300)
    var head = ZitadelHeaders()
    head.set("ZITADEL-Signature", try #require(one["header"]?.string))
    let call = ZitadelHttpRequest(
        method: "POST", url: hook, headers: head, body: Data(try #require(one["body"]?.string).utf8))
    #expect((await code(verifier, call) == nil) == one["valid"]?.bool)
}
