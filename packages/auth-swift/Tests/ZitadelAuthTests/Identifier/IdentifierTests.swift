import Foundation
import Testing

@testable import ZitadelAuth

private let secure = [
    "https://acme.zitadel.cloud", "https://acme.zitadel.cloud/", "http://localhost:8080", "http://127.0.0.1",
    "http://[::1]:1",
]
private let insecure = ["", "acme.zitadel.cloud", "http://example.com", " https://a.example", "https://a.example#f"]
private let userInfo = ["https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example"]
private let identifiers: [(any ZitadelIdentifier.Type, String)] = [
    (ZitadelAudience.self, "audience"), (ZitadelClientId.self, "clientId"), (ZitadelKeyId.self, "keyId"),
    (ZitadelProjectId.self, "projectId"), (ZitadelRole.self, "role"), (ZitadelScope.self, "scope"),
    (ZitadelServerSessionId.self, "serverSessionId"), (ZitadelSessionId.self, "sessionId"),
    (ZitadelTeamId.self, "teamId"), (ZitadelUserId.self, "userId"),
]

private func refuses(_ field: String, _ body: () throws -> Void) {
    let error = #expect(throws: ZitadelAuthError.self) { try body() }
    #expect(error?.code == .configInvalid)
    #expect(error?.field == field)
}

private func json(_ value: some Encodable) throws -> String {
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.withoutEscapingSlashes]
    return String(decoding: try encoder.encode(value), as: UTF8.self)
}

@Test("keeps the text of %s", arguments: secure)
private func KeepsTheTextOfASecureAddress(_ value: String) throws {
    #expect(try ZitadelResourceUrl(value).value == value)
    #expect(try ZitadelIssuer(value).value == value)
}

@Test("writes %s as %s")
private func WritesAResourceUrlAsItsCanonicalForm() throws {
    for (value, written) in [
        ("https://a.example:443", "https://a.example"), ("https://a.example:443/mcp", "https://a.example/mcp"),
        ("HTTPS://A.example:443/Mcp", "HTTPS://A.example/Mcp"), ("http://localhost:80/", "http://localhost/"),
        ("http://[::1]:80", "http://[::1]"), ("https://a.example:80", "https://a.example:80"),
        ("https://a.example:4430", "https://a.example:4430"), ("https://a.example/x:443", "https://a.example/x:443"),
    ] {
        #expect(try ZitadelResourceUrl(value).value == written)
    }
}

@Test("refuses %s", arguments: insecure)
private func RefusesAnInsecureAddress(_ value: String) {
    refuses("issuer") { _ = try ZitadelIssuer(value) }
    refuses("resourceUrl") { _ = try ZitadelResourceUrl(value) }
}

@Test("refuses %s", arguments: userInfo)
private func RefusesUserInfoInAnAddress(_ value: String) {
    refuses("issuer") { _ = try ZitadelIssuer(value) }
    refuses("resourceUrl") { _ = try ZitadelResourceUrl(value) }
}

@Test private func UserInfoStaysOutOfTheError() {
    for value in userInfo {
        let error = #expect(throws: ZitadelAuthError.self) { _ = try ZitadelResourceUrl(value) }
        #expect(!String(describing: error).contains("s3cret"))
    }
}

@Test("keeps an at sign in the path")
private func KeepsAnAtSignInThePath() throws {
    #expect(try ZitadelIssuer("https://a.example/@x").value == "https://a.example/@x")
    #expect(try ZitadelResourceUrl("https://a.example/@x").value == "https://a.example/@x")
}

@Test("keeps the slash as an audience")
private func KeepsTheSlashAsAnAudience() throws {
    let address = try ZitadelResourceUrl("https://api.example.com/")
    #expect(try ZitadelAudience(address.value).value == "https://api.example.com/")
}

@Test("keeps the text")
private func KeepsTheTextOfEachIdentifier() throws {
    for (type, _) in identifiers {
        #expect(try type.from("abc/").value == "abc/")
    }
    #expect(try ZitadelIdpId.from("123").value == "123")
}

@Test("keeps the text")
private func KeepsTheTextOfARoleAndAScope() throws {
    let role = try ZitadelRole.from("abc/")
    #expect(role.description == "abc/")
    #expect(try role == ZitadelRole.from("abc/"))
    #expect(try role != ZitadelRole.from("abc"))
    #expect(try json(role) == "\"abc/\"")
    let scope = try ZitadelScope.from("abc/")
    #expect(scope.description == "abc/")
    #expect(try scope == ZitadelScope.from("abc/"))
    #expect(try scope != ZitadelScope.from("abc"))
    #expect(try json(scope) == "\"abc/\"")
}

@Test("refuses an invalid value")
private func RefusesAnEmptyIdentifier() {
    for (type, field) in identifiers {
        refuses(field) { _ = try type.from("") }
    }
    refuses("idpId") { _ = try ZitadelIdpId.from("") }
}

@Test("refuses an invalid value")
private func RefusesAScopeWithASpace() {
    refuses("scope") { _ = try ZitadelScope("a b") }
}

@Test("writes back the scopes that it read")
private func WritesBackTheScopesThatItRead() throws {
    #expect(try ["a", "b"].map { try ZitadelScope($0).description } == ["a", "b"])
}

@Test private func StringsAndFromRoundTrip() throws {
    for (type, field) in identifiers {
        let value = try type.from("abc/")
        #expect(value.value == "abc/" && "\(value)" == "abc/")
        refuses(field) { _ = try type.from("") }
    }
    refuses("idpId") { _ = try ZitadelIdpId.from("") }
    #expect(try ZitadelIdpId.from("abc/").value == "abc/")
    for value in secure { #expect(try ZitadelIssuer(value).value == value) }
    for value in insecure { refuses("issuer") { _ = try ZitadelIssuer(value) } }
    refuses("scope") { _ = try ZitadelScope("a b") }
    #expect(try ZitadelRole("abc/") == ZitadelRole("abc/") && ZitadelRole("abc/") != ZitadelRole("abc"))
    #expect(try ZitadelScope("abc/") == ZitadelScope("abc/") && ZitadelScope("abc/") != ZitadelScope("abc"))
    #expect(try ["a", "b"].map { try ZitadelScope($0).value } == ["a", "b"])
}
