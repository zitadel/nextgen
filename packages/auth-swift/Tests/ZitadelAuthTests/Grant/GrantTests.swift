import Testing

@testable import ZitadelAuth

@Test private func RefreshVectors() async throws {
    try await each("refresh", "cases") { one in
        let services = ZitadelServices(http: always(one["status"]!.int!, one["body"]))
        let metadata = try ZitadelServerMetadata.parse(
            [
                "issuer": "https://id.example", "authorization_endpoint": "https://id.example/authorize",
                "token_endpoint": "https://id.example/token", "jwks_uri": "https://id.example/keys",
            ], issuer: "https://id.example")
        let client = try ZitadelTokenClient(
            metadata: { metadata }, credential: ZitadelPublicCredential(try ZitadelClientId("app")),
            services: services, clientId: try ZitadelClientId("app"))
        let renewer = ZitadelTokenRenewer(
            client: client, sealer: try ZitadelSealer([try ZitadelSecret(String(repeating: "a", count: 32))]),
            services: services)
        let code = await errorCode {
            _ = try await renewer.renew(
                ZitadelTokenSet(
                    accessToken: try ZitadelAccessToken("old"), refreshToken: try ZitadelRefreshToken("r1")))
        }
        #expect(code == one["error"]?.string, "\(one["name"]!.text())")
    }
}

@Test private func Send() async throws {
    // A lifetime that is not a bounded number is not read.
    for (value, read) in [("60", true), ("\"60\"", true), ("1e300", false), ("\"inf\"", false), ("\"nan\"", false)] {
        let body = try ZitadelJSON.parse("{\"access_token\":\"a\",\"token_type\":\"Bearer\",\"expires_in\":\(value)}")
        let services = ZitadelServices(http: always(200, body))
        let metadata = try ZitadelServerMetadata.parse(
            [
                "issuer": "https://id.example", "authorization_endpoint": "https://id.example/authorize",
                "token_endpoint": "https://id.example/token", "jwks_uri": "https://id.example/keys",
            ], issuer: "https://id.example")
        let client = try ZitadelTokenClient(
            metadata: { metadata }, credential: ZitadelPublicCredential(try ZitadelClientId("app")),
            services: services, clientId: try ZitadelClientId("app"))
        let set = try await client.request(ZitadelServiceGrant())
        #expect((set.expiresAt != nil) == read, "\(value)")
    }
}
