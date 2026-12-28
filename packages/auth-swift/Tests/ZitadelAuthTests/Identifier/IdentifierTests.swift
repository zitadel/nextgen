import Testing

@testable import ZitadelAuth

private let secure = [
    "https://acme.zitadel.cloud", "https://acme.zitadel.cloud/", "http://localhost:8080", "http://127.0.0.1",
    "http://[::1]:1",
]
private let insecure = ["", "acme.zitadel.cloud", "http://example.com", " https://a.example", "https://a.example#f"]

private func refuses(_ field: String, _ body: () throws -> Void) {
    let error = #expect(throws: ZitadelAuthError.self) { try body() }
    #expect(error?.code == .configInvalid)
    #expect(error?.field == field)
}

@Test private func ResourceURLAudienceKeepsText() throws {
    for value in secure { #expect(try ZitadelResourceUrl(value).value == value) }
    for (value, written) in [
        ("https://a.example:443", "https://a.example"), ("https://a.example:443/mcp", "https://a.example/mcp"),
        ("HTTPS://A.example:443/Mcp", "HTTPS://A.example/Mcp"), ("http://localhost:80/", "http://localhost/"),
        ("http://[::1]:80", "http://[::1]"), ("https://a.example:80", "https://a.example:80"),
        ("https://a.example:4430", "https://a.example:4430"), ("https://a.example/x:443", "https://a.example/x:443"),
    ] {
        #expect(try ZitadelResourceUrl(value).value == written)
    }
    for value in insecure { refuses("resourceUrl") { _ = try ZitadelResourceUrl(value) } }
    let address = try ZitadelResourceUrl("https://api.example.com/")
    #expect(try ZitadelAudience(address.value).value == "https://api.example.com/")
}

@Test private func StringsAndFromRoundTrip() throws {
    let types: [(any ZitadelIdentifier.Type, String)] = [
        (ZitadelAudience.self, "audience"), (ZitadelClientId.self, "clientId"), (ZitadelKeyId.self, "keyId"),
        (ZitadelProjectId.self, "projectId"), (ZitadelRole.self, "role"), (ZitadelScope.self, "scope"),
        (ZitadelServerSessionId.self, "serverSessionId"), (ZitadelSessionId.self, "sessionId"),
        (ZitadelTeamId.self, "teamId"), (ZitadelUserId.self, "userId"), (ZitadelIdpId.self, "idpId"),
    ]
    for (type, field) in types {
        let value = try type.from("abc/")
        #expect(value.value == "abc/" && "\(value)" == "abc/")
        refuses(field) { _ = try type.from("") }
    }
    for value in secure { #expect(try ZitadelIssuer(value).value == value) }
    for value in insecure { refuses("issuer") { _ = try ZitadelIssuer(value) } }
    refuses("scope") { _ = try ZitadelScope("a b") }
    #expect(try ZitadelRole("abc/") == ZitadelRole("abc/") && ZitadelRole("abc/") != ZitadelRole("abc"))
    #expect(try ZitadelScope("abc/") == ZitadelScope("abc/") && ZitadelScope("abc/") != ZitadelScope("abc"))
    #expect(try ["a", "b"].map { try ZitadelScope($0).value } == ["a", "b"])
}

@Test private func RefusesUserInfo() throws {
    for value in ["https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example"] {
        refuses("issuer") { _ = try ZitadelIssuer(value) }
        refuses("resourceUrl") { _ = try ZitadelResourceUrl(value) }
        let error = #expect(throws: ZitadelAuthError.self) { _ = try ZitadelResourceUrl(value) }
        #expect(!String(describing: error).contains("s3cret"))
    }
    #expect(try ZitadelIssuer("https://a.example/@x").value == "https://a.example/@x")
    #expect(try ZitadelResourceUrl("https://a.example/@x").value == "https://a.example/@x")
}
