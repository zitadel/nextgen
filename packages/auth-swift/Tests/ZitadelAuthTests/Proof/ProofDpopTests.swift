import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit
import _CryptoExtras

@testable import ZitadelAuth

private func file(_ name: String) throws -> String { try #require(try vectors("dpop")[name]?.string) }

/// The EdDSA key of the vectors.
private func vectorSigner() throws -> ZitadelPemSigner {
    let d = try #require(try vectors("dpop")["privateKey"]?["d"]?.string.flatMap(Base64URL.decode))
    // PKCS #8 of an Ed25519 key (RFC 8410).
    let der = Data([48, 46, 2, 1, 0, 48, 5, 6, 3, 43, 101, 112, 4, 34, 4, 32]) + d
    return try ZitadelPemSigner(
        pem: "-----BEGIN PRIVATE KEY-----\n\(der.base64EncodedString())\n-----END PRIVATE KEY-----", algorithm: "EdDSA")
}

private let start = 1_700_000_000.0

private func frozen(_ seconds: Double = start) -> ZitadelFixedClock {
    ZitadelFixedClock(Date(timeIntervalSince1970: seconds))
}

private func checker(
    _ clock: any ZitadelClock = ZitadelSystemClock(), algorithms: [String]? = nil, allowBearer: Bool = false,
    nonce: ZitadelSealer? = nil
) throws -> ZitadelDPoPChecker {
    let replay = ZitadelReplayGuard(try ZitadelMemoryCache(clock: clock))
    guard let algorithms else {
        return try ZitadelDPoPChecker(replay: replay, nonce: nonce, allowBearer: allowBearer, clock: clock)
    }
    return try ZitadelDPoPChecker(replay: replay, algorithms: algorithms, allowBearer: allowBearer, clock: clock)
}

private func boundTo(_ jkt: String) -> ZitadelClaims {
    var claims = ZitadelJSONObject()
    if !jkt.isEmpty { claims["cnf"] = ["jkt": .string(jkt)] }
    return claims
}

private func bound() throws -> ZitadelClaims { boundTo(try file("thumbprint")) }

/// A fresh request with a valid proof of the key of the vectors.
private func proven(_ clock: any ZitadelClock = ZitadelSystemClock(), nonce: String? = nil) async throws
    -> ZitadelHttpRequest
{
    try await ZitadelDPoPSender(vectorSigner(), clock: clock).prove(
        ZitadelHttpRequest(url: "https://api.example.com/orders"), token: try ZitadelAccessToken("at"), nonce: nonce)
}

private func refusal(_ checker: ZitadelDPoPChecker, _ request: ZitadelHttpRequest, _ claims: ZitadelClaims) async
    -> ZitadelAuthError?
{
    do {
        _ = try await checker.check(request, claims: claims)
        Issue.record("accepted")
        return nil
    } catch {
        let known = error as? ZitadelAuthError
        #expect(known != nil)
        return known
    }
}

private func part(_ proof: String?, _ index: Int) throws -> ZitadelJSON {
    let parts = try #require(proof).split(separator: ".")
    return try ZitadelJSON.parse(try #require(Base64URL.decode(String(parts[index]))))
}

private func target(_ address: String) async throws -> String? {
    let out = try await ZitadelDPoPSender(vectorSigner()).prove(
        ZitadelHttpRequest(url: address), token: nil, nonce: nil)
    return try part(out.headers["dpop"], 1)["htu"]?.string
}

@Test(arguments: cases("dpop", "cases"))
private func DPoPVectors(_ one: Vector) async throws {
    let check = try checker(clockAt(one["now"]))
    var head = ZitadelHeaders()
    head.set("authorization", "DPoP \(try #require(one["token"]?.string))")
    head.set("dpop", try #require(one["proof"]?.string))
    let request = ZitadelHttpRequest(
        method: try #require(one["method"]?.string), url: try #require(one["url"]?.string), headers: head)
    var result = "ok"
    do {
        _ = try await check.check(request, claims: boundTo(try #require(one["jkt"]?.string)))
    } catch let error as ZitadelAuthError {
        result = error.serverError ?? error.code.rawValue
    }
    #expect(result == one["result"]?.string)
    try one.ran()
}

@Suite private struct DPoPSender {
    @Test func namesItsKeyAndAlgorithm() throws {
        let sender = try ZitadelDPoPSender(vectorSigner(), clock: frozen())
        #expect(try sender.thumbprint() == file("thumbprint"))
        #expect(sender.algorithm == "EdDSA")
    }

    @Test func signsTheMethodTheAddressTheTokenAndTheNonce() async throws {
        let sender = try ZitadelDPoPSender(vectorSigner(), clock: frozen())
        let request = ZitadelHttpRequest(method: "POST", url: "https://API.example.com:443/orders?page=1#x")
        let token = try file("token")
        let out = try await sender.prove(request, token: try ZitadelAccessToken(token), nonce: "n-1")
        #expect(request.headers["dpop"] == nil)
        #expect(out.headers["authorization"] == "DPoP \(token)")
        let header = try part(out.headers["dpop"], 0)
        #expect(header["typ"]?.string == "dpop+jwt")
        #expect(header["jwk"]?["kty"]?.string == "OKP")
        #expect(header["jwk"]?["d"] == nil)
        let claims = try part(out.headers["dpop"], 1)
        #expect(claims["htm"]?.string == "POST")
        #expect(claims["htu"]?.string == "https://api.example.com/orders")
        #expect(claims["iat"]?.int == Int(start))
        #expect(claims["ath"]?.string == (try file("ath")))
        #expect(claims["nonce"]?.string == "n-1")
        // A token request has no token, and each proof has its own ID.
        let again = try await sender.prove(request, token: nil, nonce: nil)
        let next = try part(again.headers["dpop"], 1)
        #expect(again.headers["authorization"] == nil)
        #expect(next["ath"] == nil)
        #expect(next["nonce"] == nil)
        #expect(next["jti"] != claims["jti"])
    }

    @Test func keepsTheContract() async throws {
        let signer = try vectorSigner()
        for one in zitadelProofSenderContract({ try ZitadelDPoPSender(signer) }) { try await one.run() }
    }
}

@Suite private struct DPoPTargets {
    @Test(arguments: cases("dpop", "targets"))
    func writes(_ one: Vector) async throws {
        #expect(try await target(try #require(one["address"]?.string)) == one["htu"]?.string)
        try one.ran()
    }

    @Test(arguments: [
        ("https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"),
        ("https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"),
        ("https://a.example/%ff%c3%a9", "https://a.example/%FF%C3%A9"),
    ])
    func escapesThePathAsTheOtherLibrariesDo(_ address: String, _ htu: String) async throws {
        #expect(try await target(address) == htu)
    }
}

@Test private func DPoPCheckerContract() async throws {
    let claims = try bound()
    for one in zitadelProofCheckerContract({ try checker() }, claims: claims, proven: { try await proven() }) {
        try await one.run()
    }
}

private struct Down: ZitadelCache {
    func get(_ key: String) async throws -> String? { throw URLError(.cannotConnectToHost) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws { throw URLError(.cannotConnectToHost) }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { throw URLError(.cannotConnectToHost) }
}

@Suite private struct AProofWorksOnce {
    @Test func keepsAProofUsedForAsLongAsItIsFreshAndNoLongerRefusedOnes() async throws {
        let time = frozen()
        // The client is ahead by the whole window, so the proof stays fresh for two.
        let request = try await proven(frozen(start + 300))
        let one = try checker(time)
        var put = request
        put.method = "PUT"
        _ = await refusal(one, put, try bound())
        _ = try await one.check(request, claims: try bound())
        for later in [0.0, 600] {
            time.advance(later)
            let error = await refusal(one, request, try bound())
            #expect(error?.code == .proofRepeated)
            #expect(error?.serverError == "invalid_dpop_proof")
        }
    }

    @Test func failsClosedWithACacheThatFails() async throws {
        let down = try ZitadelDPoPChecker(replay: ZitadelReplayGuard(Down()))
        #expect(await refusal(down, try await proven(), try bound())?.code == .storeUnavailable)
    }
}

@Test private func DPoPNonce() async throws {
    let time = frozen()
    let sealer = try ZitadelSealer([try ZitadelSecret("0123456789abcdef0123456789abcdef")])
    let one = try checker(time, nonce: sealer)
    func ask(_ nonce: String? = nil) async throws -> ZitadelHeaders {
        try await one.check(try await proven(time, nonce: nonce), claims: try bound())
    }
    func refused(_ nonce: String? = nil) async throws -> ZitadelAuthError? {
        await refusal(one, try await proven(time, nonce: nonce), try bound())
    }
    let first = try await refused()
    #expect(first?.serverError == "use_dpop_nonce")
    let fresh = try #require(first?.responseHeaders["dpop-nonce"])
    #expect(sealer.open("dpop-nonce", fresh) == "1700000000")
    #expect(try await ask(fresh)["dpop-nonce"] == nil)
    #expect(try await refused("forged")?.serverError == "use_dpop_nonce")
    time.advance(180)
    #expect(try await ask(fresh)["dpop-nonce"] != nil)
    time.advance(180)
    let expired = try await refused(fresh)
    #expect(expired?.serverError == "use_dpop_nonce")
    #expect(expired?.responseHeaders["dpop-nonce"] != nil)
}

@Suite private struct AProofNeedsOneTokenOfTheDPoPScheme {
    @Test(arguments: ["two proofs", "bearer", "no token", "two tokens"])
    func refuses(_ what: String) async throws {
        var request = try await proven()
        switch what {
        case "two proofs": request.headers.add("dpop", try #require(request.headers["dpop"]))
        case "bearer": request.headers.set("authorization", "Bearer at")
        case "no token": request.headers.remove("authorization")
        default: request.headers.add("authorization", "DPoP at")
        }
        _ = await refusal(try checker(), request, try bound())
    }

    @Test func refusesACnfClaimThatIsNoObject() async throws {
        _ = await refusal(try checker(), try await proven(), ZitadelJSONObject([("cnf", "x")]))
    }

    @Test(arguments: [
        ("Bearer a", SentToken(scheme: "Bearer", token: "a")),
        ("dpop a", SentToken(scheme: "DPoP", token: "a")),
        ("DPoP  a", SentToken(scheme: "DPoP", token: "a")),
        ("Basic a", SentToken(scheme: "")),
        ("DPoP", SentToken(scheme: "DPoP", invalid: true)),
        ("DPoP a, b", SentToken(scheme: "DPoP", invalid: true)),
        ("Basic a, Bearer b", SentToken(scheme: "Bearer", invalid: true)),
    ])
    func readsTheTokenOf(_ authorization: String, _ want: SentToken) {
        let request = ZitadelHttpRequest(url: "https://a.example/", headers: ["authorization": authorization])
        #expect(readToken(request) == want)
    }

    @Test func givesACheckerThePublicAddressAndLeavesTheBodyOfTheRequest() {
        let request = ZitadelHttpRequest(method: "POST", url: "http://10.0.0.1:8080/a%2Fb?c=1", body: Data("x".utf8))
        let seen = publicRequest(request, address: "https://api.example.com/base")
        #expect(seen.url == "https://api.example.com/a%2Fb?c=1")
        #expect(seen.body == request.body)
    }

    @Test func offersBearerOnlyWithoutADPoPChecker() {
        let challenges = bindingChallenges(
            ZitadelChallenge(error: "invalid_token"), scheme: "DPoP", checkers: [])
        #expect(challenges == [ZitadelChallenge(error: "invalid_token")])
    }
}

// The types of Swift leave no way to build a checker without a replay guard, a sender without a signer
// or a nonce check without a sealer.
@Suite private struct DPoPConfiguration {
    @Test(arguments: ["a wide window", "no window", "none", "a shared secret", "no algorithm"])
    func refuses(_ what: String) throws {
        let replay = ZitadelReplayGuard(try ZitadelMemoryCache())
        let window = what == "a wide window" ? 360 : what == "no window" ? 0 : 300
        let algorithms =
            what == "none"
            ? ["none"]
            : what == "a shared secret"
                ? ["HS256"]
                : what == "no algorithm"
                    ? [] : ["ES256"]
        #expect(throws: ZitadelAuthError.self) {
            _ = try ZitadelDPoPChecker(replay: replay, algorithms: algorithms, windowSeconds: window)
        }
    }

    @Test func acceptsOnlyItsAlgorithms() async throws {
        let one = try checker(algorithms: ["ES256"], allowBearer: true)
        #expect(one.allowBearer)
        #expect(one.algorithms == ["ES256"])
        #expect(one.bindsKey)
        _ = await refusal(one, try await proven(), try bound())
    }

    @Test(arguments: ["RS256", "ES384"])
    func refusesASenderKeyFor(_ algorithm: String) throws {
        let pem =
            try algorithm == "RS256"
            ? _RSA.Signing.PrivateKey(keySize: .bits2048).pemRepresentation
            : P384.Signing.PrivateKey().pemRepresentation
        let signer = try ZitadelPemSigner(pem: pem, algorithm: algorithm)
        do {
            _ = try ZitadelDPoPSender(signer)
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.field == "dpop")
        }
    }
}
