import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let returnOrigin = "https://app.example.com/auth/callback"

private let safeReturnTo: [Vector] = [
    Vector(id: "/", value: ["value": "/", "path": "/"]),
    Vector(id: "/orders", value: ["value": "/orders", "path": "/orders"]),
    Vector(id: "/orders?page=2#top", value: ["value": "/orders?page=2#top", "path": "/orders"]),
    Vector(
        id: "https://app.example.com/orders",
        value: ["value": "https://app.example.com/orders", "path": "/orders"]),
]

private let refusedReturnTo: [String] = [
    "", "orders", "https://evil.example.com/", "//evil.com", "/\\evil.com", "\\\\evil.com", "/%5Cevil.com",
    "/\tevil.com", "/\n/evil.com", " /orders", "https://user@app.example.com/", "javascript:alert(1)",
    "http://app.example.com/orders", "/%2F%2Fevil.com",
]

@Test(arguments: safeReturnTo) private func AcceptsTheValue(_ one: Vector) throws {
    let got = ZitadelReturnTo.resolve(one["value"]?.string, redirectURL: returnOrigin, fallback: "/fallback")
    #expect(ZitadelURL("https://app.example.com\(got)")?.path == one["path"]?.string)
}

@Test(arguments: refusedReturnTo) private func RefusesTheValue(_ value: String) {
    #expect(ZitadelReturnTo.resolve(value, redirectURL: returnOrigin, fallback: "/fallback") == "/fallback")
}

@Test private func LoginPageVectors() async throws {
    let redirects: [ZitadelJSON] = [
        [
            "name": "next holds the path and the query",
            "loginPath": "/login",
            "request": "/reports?tab=open",
            "options": [:],
            "path": "/login",
            "query": ["next": "/reports?tab=open"],
        ],
        [
            "name": "sign-in options go beside next",
            "loginPath": "/login",
            "request": "/a",
            "options": ["accountName": "ada@example.com", "flowPurpose": "reauth", "teamId": "acme"],
            "path": "/login",
            "query": ["next": "/a", "account_name": "ada@example.com", "flow_purpose": "reauth", "team_id": "acme"],
        ],
        [
            "name": "an earlier next is not nested",
            "loginPath": "/login",
            "request": "/a?next=%2Fb&x=1",
            "options": [:],
            "path": "/login",
            "query": ["next": "/a?x=1"],
        ],
        [
            "name": "the login path keeps its query but not its next",
            "loginPath": "/login?lang=de&next=%2Fz",
            "request": "/a",
            "options": [:],
            "path": "/login",
            "query": ["lang": "de", "next": "/a"],
        ],
    ]
    for one in redirects {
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

@Test private func neverNamesAnotherHostInNext() throws {
    let request = try #require(ZitadelURL("https://app.example.com//evil.example"))
    let page = loginPageURL("/login", request, ZitadelSignInOptions())
    let parsed = try #require(ZitadelURL("https://app.example.com" + page))
    #expect(parsed.path == "/login")
    #expect(parsed.queryValue("next") == "/evil.example")
}

private let pendingQueries: [String] = [
    "auth_request=1", "flow=abc", "flow=", "flow_purpose=profiling", "flow_purpose=reauth", "flow_purpose=link_account",
]

private let plainQueries: [String] = [
    "", "flow_purpose=login", "flow_purpose=register", "flow_purpose=recovery", "next=%2Fa",
]

@Test(arguments: pendingQueries) private func HasWorkFor(_ query: String) throws {
    let url = try #require(ZitadelURL("https://app.example.com/login?\(query)"))
    #expect(pendingSignIn(url) == true)
}

@Test(arguments: plainQueries) private func HasNoneFor(_ query: String) throws {
    let url = try #require(ZitadelURL("https://app.example.com/login?\(query)"))
    #expect(pendingSignIn(url) == false)
}

@Test private func ReadsTheAttemptOfAnotherLibrary() throws {
    let found = try read(
        "0123456789abcdef0123456789abcdef",
        ["now": 1700000000, "sealed": "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX"])
    #expect(found.count == 1)
    #expect(found.first?.state == "state-1")
    #expect(found.first?.verifier == "verifier-1")
    #expect(found.first?.assurance == ZitadelAssurance(mfa: true, maxAgeSeconds: 300, acr: ["mfa"]))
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

private let unsafeReturnTo: [String?] = [
    nil, "https://evil.example", "//evil.example", "/\\evil.com", "\\\\evil.com", "/%5Cevil.com", "/a\tb",
    "/a\nb", "orders", "http://app.example.com/a", "/%2F%2Fevil", "javascript:alert(1)", "/a\n", " /a", "",
    "https://u@app.example.com/a", "https://app.example.com//evil",
]

private let assuranceWires: [(String, ZitadelAssurance?)] = [
    ("{}", nil),
    (#"{"mfa":true,"maxAgeSeconds":3,"acrValues":["x"]}"#, ZitadelAssurance(mfa: true, maxAgeSeconds: 3, acr: ["x"])),
]

@Suite private struct ParseReturnTo {
    private func resolve(_ value: String?) -> String {
        ZitadelReturnTo.resolve(value, redirectURL: callbackURL, fallback: "/d")
    }

    @Test(arguments: ["/orders?a=1#b", "/"]) func keeps(_ value: String) {
        #expect(resolve(value) == value)
    }

    @Test(arguments: unsafeReturnTo) func refuses(_ value: String?) {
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

    @Test(arguments: assuranceWires)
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

@Test private func ReadsTheResourcesAndProjectsOfAnotherLibrary() throws {
    let payload: ZitadelJSON = [
        "now": 1700000000,
        "sealed":
            "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
    ]
    let found = try read("0123456789abcdef0123456789abcdef", payload)
    #expect(found.count == 1)
    #expect(found.first?.state == "state-1")
    #expect(found.first?.resources?.count == 2)
    #expect(found.first?.projects?["https://payroll.example.com"] == "287456")
}
