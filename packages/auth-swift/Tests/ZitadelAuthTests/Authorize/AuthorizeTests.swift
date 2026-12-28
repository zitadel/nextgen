import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func PKCEVectors() async throws {
    let cases: [Vector] = [
        Vector(
            id: "rfc 7636 example",
            value: [
                "verifier": "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
                "challenge": "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
            ]),
        Vector(
            id: "repeated a",
            value: [
                "verifier": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
                "challenge": "ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA",
            ]),
        Vector(
            id: "every unreserved character",
            value: [
                "verifier": "0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh",
                "challenge": "i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8",
            ]),
    ]
    for one in cases {
        let verifier = one["verifier"]!.string!
        // The verifier is made of the random bytes, so the bytes give it back.
        guard let bytes = Base64URL.decode(verifier), Base64URL.encode(bytes) == verifier else {
            #expect(challenge(verifier) == one["challenge"]?.string)
            continue
        }
        let step = ZitadelPkceStep(ZitadelFixedRandom([UInt8](bytes)))
        let out = try await step.prepare(ZitadelAuthorizeRequest())
        #expect(out.value("code_challenge") == one["challenge"]?.string)
    }
}

private let answer = ZitadelAuthorizeAnswer(
    params: [("state", "s")], state: "s", nonce: "n", verifier: "v", issuer: "https://a.example")

private func changed(_ change: (inout ZitadelAuthorizeAnswer) -> Void) -> ZitadelAuthorizeAnswer {
    var out = answer
    change(&out)
    return out
}

private func challenge(_ verifier: String) -> String { Base64URL.encode(sha256(Data(verifier.utf8))) }

private func code(_ body: () async throws -> Void) async -> ZitadelErrorCode? {
    do {
        try await body()
        return nil
    } catch { return (error as? ZitadelAuthError)?.code }
}

@Test private func PKCEVectorOfRFC7636() async throws {
    let verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
    let bytes = try #require(
        Data(
            base64Encoded: verifier.replacingOccurrences(of: "-", with: "+")
                .replacingOccurrences(of: "_", with: "/") + "="))
    let out = try await ZitadelPkceStep(ZitadelFixedRandom([UInt8](bytes))).prepare(ZitadelAuthorizeRequest())
    #expect(out.verifier == verifier)
    #expect(out.value("code_challenge") == "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM")
}

@Test private func StateStep() async throws {
    let request = ZitadelAuthorizeRequest()
    let out = try await ZitadelStateStep().prepare(request)
    #expect(out.value("state") == out.state && out.state != out.nonce && request.params.isEmpty)
    _ = try await ZitadelStateStep().accept(answer)
    for params in [[], [("state", "x")], [("state", "s"), ("state", "s")]] as [[(String, String)]] {
        let wrong = changed { $0.params = params }
        #expect(await code { _ = try await ZitadelStateStep().accept(wrong) } == .callbackInvalid)
    }
}

@Test private func PKCEStep() async throws {
    let out = try await ZitadelPkceStep().prepare(ZitadelAuthorizeRequest())
    let verifier = try #require(out.verifier)
    #expect(out.value("code_challenge_method") == "S256")
    #expect(out.value("code_challenge") == challenge(verifier))
    #expect(!out.params.contains { $0.1 == verifier })
    let empty = changed { $0.verifier = "" }
    #expect(await code { _ = try await ZitadelPkceStep().accept(empty) } == .callbackInvalid)
}

@Test private func IssuerStep() async throws {
    let right = changed { $0.params = [("iss", "https://a.example")] }
    _ = try await ZitadelIssuerStep().accept(right)
    _ = try await ZitadelIssuerStep().accept(answer)
    let wrong = changed { $0.params = [("iss", "https://a.example/")] }
    #expect(await code { _ = try await ZitadelIssuerStep().accept(wrong) } == .issuerMismatch)
    let missing = changed { $0.issuerRequired = true }
    #expect(await code { _ = try await ZitadelIssuerStep().accept(missing) } == .issuerMismatch)
}

@Test private func ResourceAndAssuranceSteps() async throws {
    let resources = try ["https://a.example/1", "https://a.example/2"].map { try ZitadelResourceUrl($0) }
    let out = try await ZitadelResourceStep(resources).prepare(ZitadelAuthorizeRequest())
    #expect(out.params.filter { $0.0 == "resource" }.count == 2)
    let strong = try await ZitadelAssuranceStep(ZitadelAssurance(mfa: true, maxAgeSeconds: 60))
        .prepare(ZitadelAuthorizeRequest())
    #expect(strong.params.map { "\($0.0)=\($0.1)" } == ["max_age=60", "acr_values=mfa"])
    let error = #expect(throws: ZitadelAuthError.self) {
        _ = try ZitadelAssuranceStep(ZitadelAssurance(maxAgeSeconds: 0))
    }
    #expect(error?.field == "maxAgeSeconds")
}

@Test private func AssuranceMet() {
    let now = Date(timeIntervalSince1970: 100)
    let ago = Date(timeIntervalSince1970: 50)
    let cases: [(ZitadelAssurance, String?, [String], Date?, Bool)] = [
        (.init(mfa: true), nil, ["mfa"], nil, true), (.init(mfa: true), "mfa", [], nil, true),
        (.init(mfa: true), nil, ["pwd"], nil, false), (.init(acr: ["gold"]), "gold", [], nil, true),
        (.init(acr: ["gold"]), nil, [], nil, false), (.init(maxAgeSeconds: 60), nil, [], ago, true),
        (.init(maxAgeSeconds: 10), nil, [], ago, false), (.init(maxAgeSeconds: 10), nil, [], nil, false),
    ]
    for (assurance, acr, amr, authTime, expected) in cases {
        let met = assurance.isMet(
            acr: acr, amr: amr, authTime: authTime, now: now, leewaySeconds: 0, mfaAcrValues: ["mfa"])
        #expect(met == expected, "\(assurance)")
    }
}

@Test private func AssuranceHasOneJSONForm() throws {
    let assurance = ZitadelAssurance(mfa: true, maxAgeSeconds: 300, acr: ["a"])
    let sealer = try ZitadelSealer([ZitadelSecret(String(repeating: "a", count: 32))])
    let cookies = ZitadelAttemptCookie(sealer: sealer)
    let header = try cookies.write([
        LoginAttempt(
            state: "s", nonce: "n", verifier: "v", returnTo: "/", createdAt: Int(Date().timeIntervalSince1970),
            team: nil, assurance: assurance)
    ])
    let pair = String(header.prefix { $0 != ";" })
    let plain = try #require(sealer.open("attempt", String(pair.drop { $0 != "=" }.dropFirst())))
    #expect(plain.contains(#""assurance":{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}"#))
    var headers = ZitadelHeaders()
    headers.set("cookie", pair)
    let back = cookies.read(ZitadelHttpRequest(url: "https://app.example.com/", headers: headers))
    #expect(back.first?.assurance == assurance)
}
