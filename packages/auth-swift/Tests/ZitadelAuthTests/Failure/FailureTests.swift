import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

// The answer of a real guard that refuses with the code.
private func challenged(_ code: ZitadelErrorCode) async throws -> ZitadelRefuse? {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    let guardian = try auth.resource(
        ZitadelResourceUrl("https://orders.example.com"),
        options: ZitadelProtectedResourceOptions(
            audiences: [ZitadelAudience(issuer.clientId)], scopes: [ZitadelScope("orders:read")]))
    var claims = ZitadelJSONObject([("scope", .string(code == .permissionMissing ? "other" : "orders:read"))])
    if code == .tokenExpired { claims["exp"] = ZitadelJSON(1) }
    let token = code == .tokenInvalid ? "junk" : try await issuer.token(claims)
    let request = ZitadelHttpRequest(
        url: "https://orders.example.com/", headers: ["authorization": "Bearer \(token)"])
    if code != .assuranceRequired { return await guardian.decide(request).refusal }
    let stepUp = try ZitadelAssuranceGuard(
        guardian,
        ZitadelGuardParts(dialect: auth.dialect, verifier: auth.tokenVerifier, clock: issuer.clock),
        ZitadelAssurance(mfa: true))
    return await stepUp.decide(request).refusal
}

@Test private func ErrorVectors() async throws {
    let codes = try list(vectors("errors")["codes"])
    #expect(Set(codes.map { $0["code"]!.string! }) == Set(ZitadelErrorCode.allCases.map(\.rawValue)))
    try await each("errors", "codes") { one in
        let code = try #require(ZitadelErrorCode(rawValue: one["code"]!.string!))
        let error = ZitadelAuthError(code)
        #expect(error.temporary == one["temporary"]?.bool, "\(code.rawValue)")
        #expect(error.httpStatus == one["httpStatus"]?.int, "\(code.rawValue)")
        let answer = refusal(error)
        #expect(answer.status == one["guard"]?["status"]?.int, "\(code.rawValue)")
        #expect(
            answer.headers["retry-after"] == one["guard"]?["retryAfterSeconds"]?.int.map(String.init),
            "\(code.rawValue)")
        if let challenge = one["guard"]?["challenge"]?.string {
            let refused = try #require(try await challenged(code))
            #expect(refused.status == answer.status && refused.code == code, "\(code.rawValue)")
            #expect(refused.headers["www-authenticate"]?.contains("error=\"\(challenge)\"") == true)
        }
    }
}

@Test private func ChallengeVectors() async throws {
    let file = try vectors("challenge")
    func challenge(_ value: ZitadelJSON?) -> ZitadelChallenge {
        ZitadelChallenge(
            scheme: value?["scheme"]?.string ?? "Bearer", realm: value?["realm"]?.string,
            error: value?["error"]?.string, errorDescription: value?["errorDescription"]?.string,
            scope: value?["scope"]?.strings, acrValues: value?["acrValues"]?.strings,
            maxAgeSeconds: value?["maxAgeSeconds"]?.int, resourceMetadata: value?["resourceMetadata"]?.string,
            algs: value?["algs"]?.strings)
    }
    try await each("challenge", "build") { one in
        #expect(challenge(one["challenge"]).description == one["header"]?.string)
    }
    try await each("challenge", "read") { one in
        let found = ZitadelChallenge.parse(one["headers"]!.strings!)
        #expect((found != nil) == one["found"]?.bool, "\(one.text())")
        if let found {
            let want = challenge(one["challenge"])
            #expect(found.error == want.error && found.errorDescription == want.errorDescription, "\(one.text())")
            #expect(found.scope == want.scope && found.resourceMetadata == want.resourceMetadata, "\(one.text())")
            #expect(found.maxAgeSeconds == want.maxAgeSeconds, "\(one.text())")
        }
    }
}

@Test private func ErrorMatchesCodeAndCause() {
    struct Cause: Error {}
    let error = ZitadelAuthError(.configInvalid, field: "issuer", cause: Cause())
    #expect(error.field == "issuer" && error.cause is Cause)
    #expect(error.description == "config_invalid (issuer)" && !error.temporary)
    #expect(ZitadelAuthError.matches(error) && ZitadelAuthError.matches(error, .configInvalid))
    #expect(!ZitadelAuthError.matches(error, .tokenExpired) && !ZitadelAuthError.matches(Cause()))
}

@Test private func ErrorMessageHidesServerDescription() {
    let error = ZitadelAuthError(.serverRefused, serverDescription: "s3cret")
    #expect(!"\(error) \(error.localizedDescription)".contains("s3cret"))
}

@Test private func Codes() {
    #expect(ZitadelErrorCode.allCases.count == 20)
    for code in [ZitadelErrorCode.credentialFailed, .serverUnavailable, .storeUnavailable, .tryAgain] {
        #expect(ZitadelAuthError(code).temporary)
    }
    let expected: [(ZitadelErrorCode, Int, Bool)] = [
        (.callbackInvalid, 400, false), (.tokenExpired, 401, false), (.permissionMissing, 403, false),
        (.configInvalid, 500, false), (.serverRefused, 502, false), (.tryAgain, 503, true),
        (.storeUnavailable, 503, true),
    ]
    for (code, status, temporary) in expected {
        let error = ZitadelAuthError(code)
        #expect(error.httpStatus == status && error.temporary == temporary, "\(code)")
    }
}

@Test private func CodeOf() {
    struct Other: Error {}
    let error: any Error = ZitadelAuthError(.loginRefused)
    #expect((error as? ZitadelAuthError)?.code == .loginRefused)
    #expect(!ZitadelAuthError.matches(Other()))
}

@Test private func ProblemWrite() throws {
    let response = try ZitadelProblem(title: "Closed", status: 409).response()
    #expect(response.status == 409)
    #expect(response.headers["content-type"] == "application/problem+json")
    #expect(try ZitadelJSON.parse(response.body).object?.count == 2)
    for status in [200, 600] {
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelProblem(title: "x", status: status) }
    }
    var extensions = ZitadelJSONObject()
    extensions["status"] = ZitadelJSON(200)
    extensions["order"] = .string("1")
    let body = try ZitadelJSON.parse(
        try ZitadelProblem(title: "Closed", status: 409, extensions: extensions).response().body)
    #expect(canonical(body) == canonical(try ZitadelJSON.parse(#"{"title":"Closed","status":409,"order":"1"}"#)))
}

@Test private func ChallengeRoundTrip() {
    let made = ZitadelChallenge(realm: #"x "y""#, error: "insufficient_scope", scope: ["a"])
    #expect(ZitadelChallenge.parse(made.description) == made)
    let all = ZitadelChallenge(
        error: "insufficient_user_authentication", errorDescription: #"say "hi""#, scope: ["a", "b"],
        acrValues: ["mfa"], maxAgeSeconds: 300, resourceMetadata: "https://x/.well-known/oauth-protected-resource")
    #expect(ZitadelChallenge.parse(["Basic x", all.description]) == all)
}

@Test private func ChallengeCannotInjectHeaderLines() {
    #expect(ZitadelChallenge(error: "a\r\nb").description == #"Bearer error="ab""#)
    #expect(!ZitadelChallenge(realm: "a\r\nX: y").description.contains { $0.isNewline })
}

@Test private func ParseChallengeWithoutBearer() {
    #expect(ZitadelChallenge.parse("DPoP max_age=60")?.maxAgeSeconds == 60)
    #expect(ZitadelChallenge.parse(["Basic x", "Bearer"])?.description == "Bearer")
    #expect(ZitadelChallenge.parse("Basic x") == nil)
    for header in [
        "Bearer " + String(repeating: "-", count: 200_000), "Bearer " + String(repeating: "a=\"\\", count: 50_000),
    ] {
        let start = Date()
        #expect(ZitadelChallenge.parse(header)?.error == nil)
        #expect(Date().timeIntervalSince(start) < 2)
    }
}

@Test private func ADPoPChallengeNamesTheAlgorithms() {
    let challenge = ZitadelChallenge(scheme: "DPoP", resourceMetadata: "https://a.example/m", algs: ["ES256", "EdDSA"])
    #expect(challenge.description == #"DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA""#)
    #expect(ZitadelChallenge.parse([challenge.description])?.algs == ["ES256", "EdDSA"])
}
