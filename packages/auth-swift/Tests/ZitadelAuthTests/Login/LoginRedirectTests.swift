import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func ReturnToVectors() async throws {
    let file = try vectors("return_to")
    let origin = file["origin"]!.string!
    try await each("return_to", "safe") { one in
        let got = ZitadelReturnTo.resolve(one["value"]?.string, redirectURL: origin, fallback: "/fallback")
        #expect(ZitadelURL("https://app.example.com\(got)")?.path == one["path"]?.string, "\(one.text())")
    }
    try await each("return_to", "refused") { one in
        let got = ZitadelReturnTo.resolve(one.string, redirectURL: origin, fallback: "/fallback")
        #expect(got == "/fallback", "\(one.text())")
    }
}

@Test private func LoginPageVectors() async throws {
    try await each("hosted", "loginRedirects") { one in
        let request = try #require(ZitadelURL("https://app.example.com\(one["request"]!.string!)"))
        let options = one["options"]
        let page = loginPageURL(
            one["loginPath"]!.string!, request,
            ZitadelSignInOptions(
                accountName: options?["accountName"]?.string, flowPurpose: options?["flowPurpose"]?.string,
                teamId: options?["teamId"]?.string))
        let got = try #require(ZitadelURL("https://app.example.com\(page)"))
        #expect(got.path == one["path"]?.string)
        var query = ZitadelJSONObject()
        for (name, value) in got.queryItems { query[name] = .string(value) }
        #expect(canonical(.object(query)) == canonical(one["query"]), "\(one["name"]!.text())")
    }
}

@Test private func PendingSignInVectors() async throws {
    for (name, pending) in [("pending", true), ("none", false)] {
        try await each("hosted", "pendingSignIn.\(name)") { one in
            let url = try #require(ZitadelURL("https://app.example.com/login?\(one.string!)"))
            #expect(pendingSignIn(url) == pending, "\(one.text())")
        }
    }
}

@Test private func AttemptVectors() async throws {
    for name in ["cookie", "resources"] {
        let file = try vectors(name)
        let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
        for one in try list(file["payloads"]) where one["purpose"]?.string == "attempt" {
            var head = ZitadelHeaders()
            head.set("cookie", "__Host-zitadel-attempt=\(one["sealed"]!.string!)")
            let found = ZitadelAttemptCookie(sealer: sealer, clock: clockAt(one["now"])).read(
                ZitadelHttpRequest(method: "GET", url: "https://app.example.com/", headers: head))
            #expect(found.map(\.state) == (try list(one["json"])).map { $0["state"]!.string! })
        }
    }
}

private let callbackURL = "https://app.example.com/auth/callback"
private let sealer = try! ZitadelSealer([try! ZitadelSecret(String(repeating: "a", count: 32))])

// The attempts of the cookie of a vector, over http, at the time of the vector.
private func read(_ secret: String, _ payload: ZitadelJSON) throws -> [LoginAttempt] {
    let cookies = ZitadelAttemptCookie(
        sealer: try ZitadelSealer([try ZitadelSecret(secret)]), clock: clockAt(payload["now"]), secure: false)
    var headers = ZitadelHeaders()
    headers.set("cookie", "zitadel-attempt=\(payload["sealed"]?.string ?? "")")
    return cookies.read(ZitadelHttpRequest(url: "http://localhost/", headers: headers))
}

private func attempt(_ state: String = "s", createdAt: Int, assurance: ZitadelAssurance? = nil) -> LoginAttempt {
    LoginAttempt(
        state: state, nonce: "n", verifier: "v", returnTo: "/", createdAt: createdAt, assurance: assurance)
}

private func request(_ cookie: String) -> ZitadelHttpRequest {
    var headers = ZitadelHeaders()
    headers.set("cookie", String(cookie.prefix { $0 != ";" }))
    return ZitadelHttpRequest(url: callbackURL, headers: headers)
}

private var now: Int { Int(Date().timeIntervalSince1970) }

@Suite private struct ParseReturnTo {
    private func resolve(_ value: String?) -> String {
        ZitadelReturnTo.resolve(value, redirectURL: callbackURL, fallback: "/d")
    }

    @Test(arguments: ["/orders?a=1#b", "/"]) func keeps(_ value: String) {
        #expect(resolve(value) == value)
    }

    @Test(arguments: [
        nil, "https://evil.example", "//evil.example", "/\\evil.com", "\\\\evil.com", "/%5Cevil.com", "/a\tb",
        "/a\nb", "orders", "http://app.example.com/a", "/%2F%2Fevil", "javascript:alert(1)", "/a\n", " /a", "",
        "https://u@app.example.com/a", "https://app.example.com//evil",
    ])
    func refuses(_ value: String?) {
        #expect(resolve(value) == "/d")
    }

    @Test func keepsOnlyThePathOfAnAddressOfItsOwnOrigin() {
        #expect(resolve("https://app.example.com/a") == "/a")
    }
}

@Suite private struct AttemptCookie {
    private let attempts = ZitadelAttemptCookie(sealer: sealer)

    @Test func writesTheAssuranceInTheFormThatAllLibrariesShare() throws {
        let header = try attempts.write([
            attempt(createdAt: now, assurance: ZitadelAssurance(mfa: true, maxAgeSeconds: 2, acr: ["x"]))
        ])
        let value = String(header.prefix { $0 != ";" }.drop { $0 != "=" }.dropFirst())
        let written = try ZitadelJSON.parse(try #require(sealer.open("attempt", value)))
        #expect(
            canonical(written.array?.first?["assurance"])
                == canonical(try ZitadelJSON.parse(#"{"mfa":true,"maxAgeSeconds":2,"acrValues":["x"]}"#)))
    }

    @Test(arguments: [
        ("{}", nil),
        (
            #"{"mfa":true,"maxAgeSeconds":3,"acrValues":["x"]}"#,
            ZitadelAssurance(mfa: true, maxAgeSeconds: 3, acr: ["x"])
        ),
    ])
    func readsTheAssurance(_ wire: String, _ expected: ZitadelAssurance?) throws {
        let plain =
            #"[{"state":"s","nonce":"n","verifier":"v","return_to":"/","created_at":\#(now),"assurance":\#(wire)}]"#
        let value = try sealer.seal("attempt", plain)
        let found = attempts.read(request("__Host-zitadel-attempt=\(value)"))
        #expect(found.count == 1)
        #expect(found.first?.assurance == expected)
    }

    @Test func isAProtectedCookieWithTheHostPrefix() throws {
        let header = try attempts.write([attempt(createdAt: now)])
        #expect(header.hasPrefix("__Host-zitadel-attempt="))
        #expect(header.contains("Secure"))
        #expect(header.contains("HttpOnly"))
    }

    @Test func keepsTheNewestFiveAttempts() throws {
        let many = "abcdefg".map { attempt(String($0), createdAt: now) }
        let found = attempts.read(request(try attempts.write(many)))
        #expect(found.map(\.state).joined() == "cdefg")
    }

    @Test func forgetsAnAttemptAfterTenMinutes() throws {
        let clock = ZitadelFixedClock()
        let timed = ZitadelAttemptCookie(sealer: sealer, clock: clock)
        let cookie = try timed.write([attempt(createdAt: Int(clock.now().timeIntervalSince1970))])
        clock.advance(11 * 60)
        #expect(timed.read(request(cookie)).isEmpty)
    }

    @Test func clearsTheCookieForAnEmptyList() throws {
        #expect(try attempts.write([]).contains("Max-Age=0"))
    }
}

@Test private func ResourceVectorAttempt() throws {
    let file = try vectors("resources")
    let payload = try #require(try list(file["payloads"]).dropFirst().first)
    let found = try read(file["secret"]?.string ?? "", payload)
    #expect(found.count == 1)
    #expect(found.first?.resources?.count == 2)
    #expect(found.first?.projects?["https://payroll.example.com"] == "287456")
}
