import Testing

@testable import ZitadelAuth

@Test private func JWTVectors() async throws {
    let file = try vectors("jwt")
    let clock = clockAt(file["now"])
    let set = ZitadelKeySet(
        url: "\(file["issuer"]!.string!)/keys",
        services: ZitadelServices(http: always(200, file["jwks"]), clock: clock))
    let verifier = ZitadelLocalVerifier(
        keys: { { try await set.keys($0) } }, dialect: ZitadelV4Dialect(), clock: clock)
    let want = ZitadelExpectation(
        issuer: try ZitadelIssuer(file["issuer"]!.string!),
        audiences: [try ZitadelAudience(file["audience"]!.string!)])
    try await each("jwt", "cases") { one in
        let code = await errorCode {
            _ = try await verifier.verify(try ZitadelAccessToken(one["token"]!.string!), expecting: want)
        }
        #expect(code == one["error"]?.string, "\(one["name"]!.text())")
    }
}
