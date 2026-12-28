import Testing

@testable import ZitadelAuth

@Test func ErrorVectors() async throws {
    let codes = try list(vectors("errors")["codes"])
    #expect(Set(codes.map { $0["code"]!.string! }) == Set(ZitadelErrorCode.allCases.map(\.rawValue)))
    try await each("errors", "codes") { one in
        let code = try #require(ZitadelErrorCode(rawValue: one["code"]!.string!))
        let error = ZitadelAuthError(code)
        #expect(error.temporary == one["temporary"]?.bool, "\(code.rawValue)")
        #expect(error.httpStatus == one["httpStatus"]?.int, "\(code.rawValue)")
    }
}

@Test func ChallengeVectors() async throws {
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
