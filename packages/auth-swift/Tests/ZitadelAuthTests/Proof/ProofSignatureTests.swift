import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let time = 1_767_225_600.0

private let signer = zitadelFakeSigner()

private func frozen(_ seconds: Double = time) -> ZitadelFixedClock {
    ZitadelFixedClock(Date(timeIntervalSince1970: seconds))
}

private func prove(
    _ method: String = "POST", body: String = "{}", url: String = "https://api.example.com/orders?a=1"
) async throws -> ZitadelHttpRequest {
    try await ZitadelHttpSignatureSender(signer, clock: frozen()).prove(
        ZitadelHttpRequest(method: method, url: url, body: Data(body.utf8)),
        token: try ZitadelAccessToken("access"), nonce: nil)
}

private func checker(
    _ clock: any ZitadelClock = frozen(), replayProtection: Bool = true, replay: ZitadelReplayGuard? = nil
) throws -> ZitadelHttpSignatureChecker {
    try ZitadelHttpSignatureChecker(
        keys: [try signer.publicKey()], clock: clock, replay: replay, replayProtection: replayProtection)
}

private func code(
    _ checker: ZitadelHttpSignatureChecker, _ request: ZitadelHttpRequest,
    _ claims: ZitadelClaims = ZitadelJSONObject()
) async -> String? {
    await errorCode { _ = try await checker.check(request, claims: claims) }
}

@Test private func ABoundTokenNeedsTheKeyOfTheSignature() async throws {
    let check = try checker()
    let jkt = try ZitadelThumbprint.of(try signer.publicKey())
    #expect(check.bindsKey)
    #expect(await code(check, try await prove(), ZitadelJSONObject([("cnf", ["jkt": .string(jkt)])])) == nil)
    let others: [ZitadelJSON] = [["jkt": "another"], ["x5t#S256": .string(jkt)], [:]]
    for cnf in others {
        #expect(await code(check, try await prove(), ZitadelJSONObject([("cnf", cnf)])) == "proof_invalid")
    }
}

@Test private func AReplayAtTheLastMomentIsRefused() async throws {
    let moving = frozen(time - 60)
    let check = try checker(moving)
    let request = try await prove()
    #expect(await code(check, request) == nil)
    moving.advance(120)
    #expect(await code(check, request) == "proof_repeated")
}

/// ECDSA accepts (r, s) and (r, n - s) for the same signed data.
private func secondForm(_ header: String) throws -> String {
    let order: [UInt8] = [
        0xff, 0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
        0xbc, 0xe6, 0xfa, 0xad, 0xa7, 0x17, 0x9e, 0x84, 0xf3, 0xb9, 0xca, 0xc2, 0xfc, 0x63, 0x25, 0x51,
    ]
    let bytes = [UInt8](try #require(Data(base64Encoded: String(header.dropFirst(6).dropLast()))))
    var other = [UInt8](repeating: 0, count: 32)
    var borrow = 0
    for at in stride(from: 31, through: 0, by: -1) {
        var value = Int(order[at]) - Int(bytes[32 + at]) - borrow
        borrow = value < 0 ? 1 : 0
        value += borrow * 256
        other[at] = UInt8(value)
    }
    return "sig1=:\(Data(bytes[..<32] + other).base64EncodedString()):"
}

@Test private func ASecondFormOfTheSignatureIsStillAReplay() async throws {
    let check = try checker(replay: ZitadelReplayGuard(try ZitadelMemoryCache()))
    let request = try await prove()
    var again = request
    again.headers.set("signature", try secondForm(try #require(request.headers["signature"])))
    #expect(again.headers["signature"] != request.headers["signature"])
    #expect(await code(check, request) == nil)
    #expect(await code(check, again) == "proof_repeated")
}

@Suite private struct AnEmptyBodyHasADigest {
    @Test(arguments: ["POST", "PUT", "PATCH"])
    func signsTheDigestOfAnEmpty(_ method: String) async throws {
        let request = try await prove(method, body: "")
        #expect(request.headers["signature-input"]?.contains("\"content-digest\"") == true)
        #expect(await code(try checker(), request) == nil)
    }

    @Test func refusesABodyThatWasAddedToASignedRequest() async throws {
        var added = try await prove("GET", body: "")
        added.method = "POST"
        added.body = Data("x".utf8)
        #expect(await code(try checker(), added) == "proof_invalid")
    }

    @Test(arguments: ["removed", "replaced with an empty one"])
    func refusesASignedRequestWhoseBodyWas(_ what: String) async throws {
        var stripped = try await prove(body: "{\"amount\":1}")
        stripped.body = Data()
        if what == "removed" { stripped.headers.remove("content-type") }
        #expect(await code(try checker(), stripped) == "proof_invalid")
    }

    @Test func refusesAMultipartBody() async throws {
        var request = try await prove()
        request.headers.set("content-type", "multipart/form-data; boundary=x")
        #expect(await code(try checker(), request) == "proof_invalid")
    }
}

@Suite private struct ReplayProtectionIsOnByDefault {
    @Test func refusesARepeatedRequestWithoutAConfiguredReplayGuard() async throws {
        let check = try checker()
        let request = try await prove()
        #expect(await code(check, request) == nil)
        #expect(await code(check, request) == "proof_repeated")
    }

    @Test func acceptsARepeatedRequestWhenTheReplayCheckIsOff() async throws {
        let check = try checker(replayProtection: false)
        let request = try await prove()
        #expect(await code(check, request) == nil)
        #expect(await code(check, request) == nil)
    }

    @Test func acceptsTwoEqualRequestsOfTheSameSecond() async throws {
        let check = try checker()
        #expect(await code(check, try await prove()) == nil)
        #expect(await code(check, try await prove()) == nil)
    }
}

private func filler(_ count: Int) -> [String] { (0..<count).map { "x-\($0)" } }

private let filled = Dictionary(uniqueKeysWithValues: filler(40).map { ($0, "1") })

/// A signed request whose signature covers more names.
private func signedWith(_ names: [String], _ headers: [String: String]) async throws -> ZitadelHttpRequest {
    var request = try await prove()
    for (name, value) in headers { request.headers.set(name, value) }
    let input = try #require(request.headers["signature-input"])
    let end = try #require(input.firstIndex(of: ")"))
    let params =
        String(input[..<end].dropFirst("sig1=".count)) + names.map { " \"\($0)\"" }.joined() + String(input[end...])
    let covered = params.dropFirst().prefix { $0 != ")" }.split(separator: " ")
    let values = [
        "@method": request.method, "@authority": "api.example.com", "@path": "/orders", "@query": "?a=1",
    ]
    var base = ""
    for quoted in covered {
        let name = String(quoted.dropFirst().dropLast())
        base += "\(quoted): \(values[name] ?? request.headers[name] ?? "null")\n"
    }
    let signature = try await signer.sign(Data((base + "\"@signature-params\": \(params)").utf8))
    request.headers.set("signature-input", "sig1=\(params)")
    request.headers.set("signature", "sig1=:\(signature.base64EncodedString()):")
    return request
}

@Suite private struct Signature {
    @Test func acceptsASignedRequestAndLeavesItsBodyReadable() async throws {
        let request = try await prove()
        #expect(await code(try checker(), request) == nil)
        #expect(request.body == Data("{}".utf8))
    }

    @Test func acceptsARequestWithoutABody() async throws {
        #expect(await code(try checker(), try await prove("GET", body: "")) == nil)
    }

    @Test(arguments: ["another body", "another method", "another address", "another token", "no signature"])
    func refuses(_ what: String) async throws {
        var request = try await prove()
        switch what {
        case "another body": request.body = Data("[]".utf8)
        case "another method": request.method = "PUT"
        case "another address": request.url = "https://api.example.com/other?a=1"
        case "another token": request.headers.set("authorization", "Bearer other")
        default: request.headers.remove("signature-input")
        }
        #expect(await code(try checker(), request) == "proof_invalid")
    }

    @Test func refusesAnOldSignature() async throws {
        #expect(await code(try checker(frozen(time + 100)), try await prove()) == "proof_invalid")
    }

    @Test func refusesASignatureThatWasUsedBefore() async throws {
        let check = try checker(replay: ZitadelReplayGuard(try ZitadelMemoryCache()))
        let request = try await prove()
        #expect(await code(check, request) == nil)
        #expect(await code(check, request) == "proof_repeated")
    }

    @Test func refusesABodyOver1MiB() async throws {
        #expect(
            await errorCode { _ = try await prove(body: String(repeating: "x", count: (1 << 20) + 1)) }
                == "proof_invalid")
    }

    // A body of Swift is data, so it cannot be read before the check.
    @Test func needsAKey() {
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelHttpSignatureChecker(keys: []) }
    }

    @Test func accepts32CoveredNames() async throws {
        #expect(await code(try checker(), try await signedWith(filler(26), filled)) == nil)
    }

    @Test(arguments: ["a name twice", "a name twice in another case", "33 names", "more than 64 KiB"])
    func refusesASignatureOver(_ what: String) async throws {
        let request =
            switch what {
            case "a name twice": try await signedWith(["@method"], [:])
            case "a name twice in another case": try await signedWith(["Content-Digest"], [:])
            case "33 names": try await signedWith(filler(27), filled)
            default: try await signedWith(["x-big"], ["x-big": String(repeating: "a", count: 65_536)])
            }
        #expect(await code(try checker(), request) == "proof_invalid")
    }

    @Test func doesNotSignMoreThan64KiB() async {
        let long = "https://api.example.com/" + String(repeating: "a", count: 65_536)
        #expect(await errorCode { _ = try await prove(url: long) } == "credential_failed")
    }

    @Test func signsAConfiguredAddressWithoutItsDefaultPort() async throws {
        var moved = try await prove()
        moved.url = "http://internal:8080/orders?a=1"
        let seen = publicRequest(moved, address: "https://api.example.com:443")
        #expect(await code(try checker(), seen) == nil)
    }

    // The padding of the signature can be left out.
    @Test func acceptsASignatureWithoutPadding() async throws {
        var sent = try await prove()
        let header = try #require(sent.headers["signature"])
        #expect(header.contains("="))
        sent.headers.set("signature", "sig1=:" + header.dropFirst(6).filter { $0 != "=" && $0 != ":" } + ":")
        #expect(await code(try checker(), sent) == nil)
    }

    // The time is digits only: a fraction is refused before the signature is checked.
    @Test func refusesATimeThatIsNotDigits() async throws {
        var sent = try await prove("GET", body: "")
        let input = try #require(sent.headers["signature-input"])
        let changed = input.replacingOccurrences(of: "created=\(Int(time))", with: "created=\(Int(time)).0")
        sent.headers.set("signature-input", changed)
        #expect(await code(try checker(), sent) == "proof_invalid")
    }
}

@Test(arguments: cases("http_signature", "cases"))
private func SignatureVectors(_ one: Vector) async throws {
    let file = try vectors("http_signature")
    let checker = try ZitadelHttpSignatureChecker(
        keys: publicKeys(file["jwks"]), clock: clockAt(file["now"]),
        maxAgeSeconds: try #require(file["maxAgeSeconds"]?.int))
    let request = ZitadelHttpRequest(
        method: try #require(one["method"]?.string), url: try #require(one["url"]?.string),
        headers: headers(one["headers"]), body: Data((one["body"]?.string ?? "").utf8))
    #expect((await code(checker, request) == nil) == one["valid"]?.bool)
    try one.ran()
}
