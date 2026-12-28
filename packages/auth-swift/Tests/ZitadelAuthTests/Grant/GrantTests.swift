import Testing

@testable import ZitadelAuth

@Test func RefreshVectors() async throws {
    for one in try list(vectors("refresh")["cases"]) {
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
