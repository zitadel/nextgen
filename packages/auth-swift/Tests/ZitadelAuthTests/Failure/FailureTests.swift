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

private let errorCodeVectors: [Vector] = [
    Vector(
        id: "assurance_required",
        value: [
            "code": "assurance_required", "temporary": false, "httpStatus": 401,
            "guard": ["status": 401, "challenge": "insufficient_user_authentication"],
        ]),
    Vector(
        id: "callback_invalid",
        value: [
            "code": "callback_invalid", "temporary": false, "httpStatus": 400, "guard": ["status": 400],
        ]),
    Vector(
        id: "config_invalid",
        value: [
            "code": "config_invalid", "temporary": false, "httpStatus": 500, "guard": ["status": 500],
        ]),
    Vector(
        id: "credential_failed",
        value: [
            "code": "credential_failed", "temporary": true, "httpStatus": 503,
            "guard": ["status": 503, "retryAfterSeconds": 5],
        ]),
    Vector(
        id: "issuer_mismatch",
        value: [
            "code": "issuer_mismatch", "temporary": false, "httpStatus": 400, "guard": ["status": 400],
        ]),
    Vector(
        id: "issuer_not_allowed",
        value: [
            "code": "issuer_not_allowed", "temporary": false, "httpStatus": 500, "guard": ["status": 500],
        ]),
    Vector(
        id: "login_refused",
        value: [
            "code": "login_refused", "temporary": false, "httpStatus": 403, "guard": ["status": 403],
        ]),
    Vector(
        id: "login_required",
        value: [
            "code": "login_required", "temporary": false, "httpStatus": 401, "guard": ["status": 401],
        ]),
    Vector(
        id: "permission_missing",
        value: [
            "code": "permission_missing", "temporary": false, "httpStatus": 403,
            "guard": ["status": 403, "challenge": "insufficient_scope"],
        ]),
    Vector(
        id: "proof_invalid",
        value: [
            "code": "proof_invalid", "temporary": false, "httpStatus": 401, "guard": ["status": 401],
        ]),
    Vector(
        id: "proof_limit_reached",
        value: [
            "code": "proof_limit_reached", "temporary": true, "httpStatus": 429,
            "guard": ["status": 429, "retryAfterSeconds": 5],
        ]),
    Vector(
        id: "proof_repeated",
        value: [
            "code": "proof_repeated", "temporary": false, "httpStatus": 401, "guard": ["status": 401],
        ]),
    Vector(
        id: "renewal_refused",
        value: [
            "code": "renewal_refused", "temporary": false, "httpStatus": 500, "guard": ["status": 500],
        ]),
    Vector(
        id: "server_refused",
        value: [
            "code": "server_refused", "temporary": false, "httpStatus": 502, "guard": ["status": 502],
        ]),
    Vector(
        id: "server_unavailable",
        value: [
            "code": "server_unavailable", "temporary": true, "httpStatus": 503,
            "guard": ["status": 503, "retryAfterSeconds": 5],
        ]),
    Vector(
        id: "session_too_large",
        value: [
            "code": "session_too_large", "temporary": false, "httpStatus": 500, "guard": ["status": 500],
        ]),
    Vector(
        id: "store_unavailable",
        value: [
            "code": "store_unavailable", "temporary": true, "httpStatus": 503,
            "guard": ["status": 503, "retryAfterSeconds": 5],
        ]),
    Vector(
        id: "token_expired",
        value: [
            "code": "token_expired", "temporary": false, "httpStatus": 401,
            "guard": ["status": 401, "challenge": "invalid_token"],
        ]),
    Vector(
        id: "token_invalid",
        value: [
            "code": "token_invalid", "temporary": false, "httpStatus": 401,
            "guard": ["status": 401, "challenge": "invalid_token"],
        ]),
    Vector(
        id: "try_again",
        value: [
            "code": "try_again", "temporary": true, "httpStatus": 503,
            "guard": ["status": 503, "retryAfterSeconds": 5],
        ]),
    Vector(
        id: "webhook_invalid",
        value: [
            "code": "webhook_invalid", "temporary": false, "httpStatus": 401, "guard": ["status": 401],
        ]),
]

@Test private func HasTheSameCodes() {
    #expect(Set(errorCodeVectors.map { $0["code"]!.string! }) == Set(ZitadelErrorCode.allCases.map(\.rawValue)))
}

@Test(arguments: errorCodeVectors) private func ErrorCodeVectors(_ one: Vector) async throws {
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

@Test private func ChallengeVectors() async throws {
    func challenge(_ value: ZitadelJSON?) -> ZitadelChallenge {
        ZitadelChallenge(
            scheme: value?["scheme"]?.string ?? "Bearer", realm: value?["realm"]?.string,
            error: value?["error"]?.string, errorDescription: value?["errorDescription"]?.string,
            scope: value?["scope"]?.strings, acrValues: value?["acrValues"]?.strings,
            maxAgeSeconds: value?["maxAgeSeconds"]?.int, resourceMetadata: value?["resourceMetadata"]?.string,
            algs: value?["algs"]?.strings)
    }
    let builds: [Vector] = [
        Vector(id: "bare scheme", value: ["challenge": [:], "header": "Bearer"]),
        Vector(
            id: "insufficient scope with a scope and metadata",
            value: [
                "challenge": [
                    "error": "insufficient_scope",
                    "scope": ["a", "b"],
                    "resourceMetadata": "https://api.example.com/.well-known/oauth-protected-resource",
                ],
                "header":
                    #"Bearer error="insufficient_scope", scope="a b", resource_metadata="https://api.example.com/.well-known/oauth-protected-resource""#,
            ]),
        Vector(
            id: "step-up with acr and max age",
            value: [
                "challenge": [
                    "error": "insufficient_user_authentication",
                    "acrValues": ["mfa"],
                    "maxAgeSeconds": 300,
                ],
                "header": #"Bearer error="insufficient_user_authentication", acr_values="mfa", max_age=300"#,
            ]),
    ]
    for one in builds {
        #expect(challenge(one["challenge"]).description == one["header"]?.string)
    }
    let reads: [Vector] = [
        Vector(
            id: "bare scheme",
            value: [
                "headers": ["Bearer"],
                "found": true,
                "challenge": [:],
            ]),
        Vector(
            id: "another scheme",
            value: [
                "headers": [#"Basic realm="x""#],
                "found": false,
            ]),
        Vector(
            id: "lower case scheme with a quoted description",
            value: [
                "headers": [#"bearer error="invalid_token", error_description="a \"quoted\", text""#],
                "found": true,
                "challenge": [
                    "error": "invalid_token",
                    "errorDescription": #"a "quoted", text"#,
                ],
            ]),
        Vector(
            id: "several headers, the first another scheme",
            value: [
                "headers": [
                    "Basic x",
                    #"Bearer scope="a b", resource_metadata="https://m.example.com/x", max_age="0""#,
                ],
                "found": true,
                "challenge": [
                    "scope": ["a", "b"],
                    "resourceMetadata": "https://m.example.com/x",
                    "maxAgeSeconds": 0,
                ],
            ]),
        Vector(
            id: "dpop nonce",
            value: [
                "headers": [#"DPoP error="use_dpop_nonce""#],
                "found": true,
                "challenge": ["error": "use_dpop_nonce"],
            ]),
    ]
    for one in reads {
        let found = ZitadelChallenge.parse(one["headers"]!.strings!)
        #expect((found != nil) == one["found"]?.bool, "\(one.id)")
        if let found {
            let want = challenge(one["challenge"])
            #expect(found.error == want.error && found.errorDescription == want.errorDescription, "\(one.id)")
            #expect(found.scope == want.scope && found.resourceMetadata == want.resourceMetadata, "\(one.id)")
            #expect(found.maxAgeSeconds == want.maxAgeSeconds, "\(one.id)")
        }
    }
}

@Test private func CarriesTheCodeTheDetailsAndTheCause() {
    struct Cause: Error {}
    let error = ZitadelAuthError(.configInvalid, field: "issuer", cause: Cause())
    #expect(error.field == "issuer" && error.cause is Cause)
    #expect(error.description == "config_invalid (issuer)" && !error.temporary)
}

@Test private func IsRecognizedByCode() {
    struct Cause: Error {}
    let error = ZitadelAuthError(.configInvalid, field: "issuer", cause: Cause())
    #expect(ZitadelAuthError.matches(error) && ZitadelAuthError.matches(error, .configInvalid))
    #expect(!ZitadelAuthError.matches(error, .tokenExpired) && !ZitadelAuthError.matches(Cause()))
}

@Test private func NeverPutsTheServerDescriptionIntoTheMessage() {
    let error = ZitadelAuthError(.serverRefused, serverDescription: "s3cret")
    #expect(!"\(error) \(error.localizedDescription)".contains("s3cret"))
}

@Test private func ListsTheTwentyCodesOfTheContract() {
    #expect(ZitadelErrorCode.allCases.count == 21)
}

@Test private func MarksAsTemporary() {
    for code in [ZitadelErrorCode.credentialFailed, .serverUnavailable, .storeUnavailable, .tryAgain] {
        #expect(ZitadelAuthError(code).temporary)
    }
}

@Test private func GivesTheStatus() {
    let expected: [(ZitadelErrorCode, Int, Bool)] = [
        (.callbackInvalid, 400, false), (.tokenExpired, 401, false), (.permissionMissing, 403, false),
        (.configInvalid, 500, false), (.serverRefused, 502, false), (.tryAgain, 503, true),
        (.proofLimitReached, 429, true), (.storeUnavailable, 503, true),
    ]
    for (code, status, temporary) in expected {
        let error = ZitadelAuthError(code)
        #expect(error.httpStatus == status && error.temporary == temporary, "\(code)")
    }
}

@Test private func ReadsTheCodeOfAnErrorOfThisLibraryOnly() {
    struct Other: Error {}
    let error: any Error = ZitadelAuthError(.loginRefused)
    #expect((error as? ZitadelAuthError)?.code == .loginRefused)
    #expect(!ZitadelAuthError.matches(Other()))
}

@Test private func WritesAProblemResponse() throws {
    let response = try ZitadelProblem(title: "Closed", status: 409).response()
    #expect(response.status == 409)
    #expect(response.headers["content-type"] == "application/problem+json")
    #expect(try ZitadelJSON.parse(response.body).object?.count == 2)
}

@Test private func RefusesTheStatus() {
    for status in [200, 600] {
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelProblem(title: "x", status: status) }
    }
}

@Test private func WritesTheExtensionsWhichCannotReplaceAMember() throws {
    var extensions = ZitadelJSONObject()
    extensions["status"] = ZitadelJSON(200)
    extensions["order"] = .string("1")
    let body = try ZitadelJSON.parse(
        try ZitadelProblem(title: "Closed", status: 409, extensions: extensions).response().body)
    #expect(canonical(body) == canonical(try ZitadelJSON.parse(#"{"title":"Closed","status":409,"order":"1"}"#)))
}

@Test private func ReadsWhatItWrites() {
    let made = ZitadelChallenge(realm: #"x "y""#, error: "insufficient_scope", scope: ["a"])
    #expect(ZitadelChallenge.parse(made.description) == made)
}

@Test private func ReadsEveryMemberThatItWrites() {
    let all = ZitadelChallenge(
        error: "insufficient_user_authentication", errorDescription: #"say "hi""#, scope: ["a", "b"],
        acrValues: ["mfa"], maxAgeSeconds: 300, resourceMetadata: "https://x/.well-known/oauth-protected-resource")
    #expect(ZitadelChallenge.parse(["Basic x", all.description]) == all)
}

@Test private func CannotAddAHeaderLine() {
    #expect(ZitadelChallenge(error: "a\r\nb").description == #"Bearer error="ab""#)
}

@Test private func CannotAddAHeaderLineThroughTheRealm() {
    #expect(!ZitadelChallenge(realm: "a\r\nX: y").description.contains { $0.isNewline })
}

@Test private func ReadsOnlyABearerOrDPoPChallenge() {
    #expect(ZitadelChallenge.parse("DPoP max_age=60")?.maxAgeSeconds == 60)
    #expect(ZitadelChallenge.parse(["Basic x", "Bearer"])?.description == "Bearer")
    #expect(ZitadelChallenge.parse("Basic x") == nil)
}

@Test private func ReadsQuickly() {
    for header in [
        "Bearer " + String(repeating: "-", count: 200_000), "Bearer " + String(repeating: "a=\"\\", count: 50_000),
    ] {
        let start = Date()
        #expect(ZitadelChallenge.parse(header)?.error == nil)
        #expect(Date().timeIntervalSince(start) < 1)
    }
}

@Test private func WritesThemAfterTheAddressOfTheMetadataAndReadsThemBack() {
    let challenge = ZitadelChallenge(scheme: "DPoP", resourceMetadata: "https://a.example/m", algs: ["ES256", "EdDSA"])
    #expect(challenge.description == #"DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA""#)
    #expect(ZitadelChallenge.parse([challenge.description])?.algs == ["ES256", "EdDSA"])
}
