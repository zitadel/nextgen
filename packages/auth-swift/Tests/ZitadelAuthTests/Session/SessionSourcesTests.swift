import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let lifetime = ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400)

@Test private func CookieVectorPayloadsAndChunks() async throws {
    let files: [(secret: String, payloads: [ZitadelJSON])] = [
        (
            "0123456789abcdef0123456789abcdef",
            [
                [
                    "name": "session",
                    "purpose": "session",
                    "sealed":
                        "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
                    "json": [
                        "id": "s1",
                        "user_id": "ada",
                        "server_session_id": "z1",
                        "team": "acme",
                        "auth_time": 1700000000,
                        "acr": "mfa",
                        "amr": ["pwd", "mfa"],
                        "claims": ["sub": "ada"],
                        "tokens": [
                            "access_token": "access-1",
                            "expires_at": 1700003600,
                            "refresh_token": "refresh-1",
                            "id_token": "id-1",
                        ],
                        "resources": [
                            "https://api.example.com": [
                                "access_token": "access-1",
                                "expires_at": 1700003600,
                                "refresh_token": "refresh-1",
                                "id_token": "id-1",
                            ]
                        ],
                        "created_at": 1700000000,
                        "last_used": 1700000000,
                    ],
                ],
                [
                    "name": "login attempts",
                    "purpose": "attempt",
                    "sealed":
                        "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
                    "json": [
                        [
                            "state": "state-1",
                            "nonce": "nonce-1",
                            "verifier": "verifier-1",
                            "return_to": "/home",
                            "scopes": ["openid", "offline_access"],
                            "created_at": 1700000000,
                            "team": "acme",
                            "assurance": ["mfa": true, "maxAgeSeconds": 300, "acrValues": ["mfa"]],
                        ]
                    ],
                ],
            ]
        ),
        (
            "0123456789abcdef0123456789abcdef",
            [
                [
                    "json": [
                        "id": "s1",
                        "user_id": "ada",
                        "tokens": ["access_token": "access-1", "expires_at": 1700003600, "refresh_token": "refresh-1"],
                        "resources": [
                            "https://api.example.com": ["access_token": "access-2", "expires_at": 1700003600],
                            "https://calendar.example.com": [:],
                            "https://payroll.example.com": ["project": "287456"],
                        ],
                        "created_at": 1700000000,
                        "last_used": 1700000000,
                    ],
                    "name": "session",
                    "purpose": "session",
                    "sealed":
                        "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
                ],
                [
                    "json": [
                        [
                            "state": "state-1",
                            "nonce": "nonce-1",
                            "verifier": "verifier-1",
                            "return_to": "/home",
                            "created_at": 1700000000,
                            "resources": ["https://calendar.example.com", "https://payroll.example.com"],
                            "projects": ["https://payroll.example.com": "287456"],
                        ]
                    ],
                    "name": "login attempts",
                    "purpose": "attempt",
                    "sealed":
                        "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
                ],
            ]
        ),
    ]
    for file in files {
        let sealer = try ZitadelSealer([try ZitadelSecret(file.secret)])
        for one in file.payloads {
            let plain = try #require(sealer.open(one["purpose"]!.string!, one["sealed"]!.string!))
            #expect(canonical(try ZitadelJSON.parse(plain)) == canonical(one["json"]), "\(one["name"]!.text())")
        }
    }
}

@Test private func CookieVectors() async throws {
    let payload: ZitadelJSON = [
        "now": 1700000000,
        "sealed":
            "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
    ]
    let source = ZitadelCookieSession(
        sealer: try ZitadelSealer([try ZitadelSecret("0123456789abcdef0123456789abcdef")]), lifetime: lifetime,
        clock: clockAt(payload["now"]))
    var head = ZitadelHeaders()
    head.set("cookie", "__Host-zitadel-session=\(payload["sealed"]!.string!)")
    let session = try #require(
        try await source.load(
            ZitadelHttpRequest(method: "GET", url: "https://app.example.com/", headers: head)))
    #expect(session.userId.value == "ada")
    #expect(session.team?.value == "acme")
    #expect(try session.accessToken().reveal() == "access-1")
}

@Test private func ResourceVectorSession() async throws {
    let sealer = try ZitadelSealer([try ZitadelSecret("0123456789abcdef0123456789abcdef")])
    let one: ZitadelJSON = [
        "sealed":
            "AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ",
        "json": [
            "resources": [
                "https://api.example.com": ["access_token": "access-2", "expires_at": 1700003600],
                "https://calendar.example.com": [:],
                "https://payroll.example.com": ["project": "287456"],
            ]
        ],
    ]
    let plain = try #require(sealer.open("session", one["sealed"]!.string!))
    let session = try #require(ZitadelUserSession.decode(plain, clock: ZitadelFixedClock()))
    let again = try ZitadelJSON.parse(session.encoded())
    #expect(canonical(again["resources"]) == canonical(one["json"]?["resources"]))
}

@Test private func CookieNameVectors() async throws {
    let entries: [ZitadelJSON] = [
        ["project": "abc", "secure": true, "name": "__Host-zitadel_session_abc", "shared": "__Host-zitadel_session"],
        ["project": "abc", "secure": false, "name": "zitadel_session_abc", "shared": "zitadel_session"],
        [
            "project": "a b;c",
            "secure": true,
            "name": "__Host-zitadel_session_a%20b%3Bc",
            "shared": "__Host-zitadel_session",
        ],
    ]
    for one in entries {
        let source = try named(one["project"]!.string!, always(200, nil), insecure: one["secure"]?.bool == false)
        let names = source.cookies()
        #expect(names.own == one["name"]?.string)
        #expect(names.shared == one["shared"]?.string)
    }
}

@Test private func ProbeVectors() async throws {
    let probes: [ZitadelJSON] = [
        [
            "name": "live",
            "status": 200,
            "body": [
                "session_id": "s",
                "project_id": "abc",
                "user_id": "ada",
                "user": ["identifier": "ada@example.com", "identifier_property": "email", "display": "Ada"],
            ],
            "verdict": "live",
        ],
        ["name": "unauthorized", "status": 401, "body": ["code": "auth.unauthorized"], "verdict": "refused"],
        ["name": "session not found", "status": 404, "body": ["code": "sess.not_found"], "verdict": "refused"],
        ["name": "route not found", "status": 404, "body": ["code": "req.not_found"], "verdict": "undecided"],
        ["name": "bare not found", "status": 404, "body": [:], "verdict": "undecided"],
        ["name": "another project", "status": 403, "body": ["code": "sess.project_mismatch"], "verdict": "anonymous"],
        ["name": "forbidden", "status": 403, "body": ["code": "auth.forbidden"], "verdict": "undecided"],
        [
            "name": "answer of another project",
            "status": 200,
            "body": ["session_id": "s", "project_id": "abcd", "user_id": "ada"],
            "verdict": "anonymous",
        ],
        ["name": "no user", "status": 200, "body": ["session_id": "s", "project_id": "abc"], "verdict": "anonymous"],
        ["name": "not JSON", "status": 200, "body": "<html>", "verdict": "undecided"],
        ["name": "server error", "status": 500, "body": [:], "verdict": "undecided"],
        ["name": "rate limit", "status": 429, "body": [:], "verdict": "undecided"],
    ]
    for one in probes {
        let source = try named("abc", always(one["status"]!.int!, one["body"]))
        let own = source.cookies().own
        var head = ZitadelHeaders()
        head.set("cookie", "\(own)=tok")
        let verdict: String
        do {
            let opened = try await source.probe(
                ZitadelHttpRequest(method: "GET", url: "https://app.example.com/", headers: head))
            if opened.session?.userId.value == "ada" {
                verdict = "live"
            } else {
                verdict =
                    opened.cookies.first?.hasPrefix("\(own)=; Path=/; Max-Age=0") == true ? "refused" : "anonymous"
            }
        } catch let error as ZitadelAuthError where error.code == .serverUnavailable {
            verdict = "undecided"
        }
        #expect(verdict == one["verdict"]?.string, "\(one["name"]!.text())")
    }
}

private func named(_ project: String, _ http: any ZitadelHttpClient, insecure: Bool = false) throws
    -> ZitadelHostedSession
{
    ZitadelHostedSession(
        projectId: try ZitadelProjectId(project), projectSecret: try ZitadelSecret("x"), http: http
    ).forServer("https://zitadel.example.com", insecure: insecure)
}

private let sealer = try! ZitadelSealer([try! ZitadelSecret(String(repeating: "a", count: 32))])
private let short = ZitadelLifetime(idleSeconds: 600, maxSeconds: 3600)

private func request(_ cookies: [String]) -> ZitadelHttpRequest {
    let sent = cookies.filter { !$0.contains("Max-Age=0") }.map { String($0.prefix { $0 != ";" }) }
    return sending(sent.joined(separator: "; "))
}

private func sending(
    _ cookie: String, url: String = "https://app.example.com/", headers: [(String, String)] = []
) -> ZitadelHttpRequest {
    var all = ZitadelHeaders()
    all.set("cookie", cookie)
    for (name, value) in headers { all.set(name, value) }
    return ZitadelHttpRequest(url: url, headers: all)
}

private func cookieSource(secure: Bool = true) -> (ZitadelFixedClock, ZitadelCookieSession) {
    let clock = ZitadelFixedClock()
    return (clock, ZitadelCookieSession(sealer: sealer, lifetime: short, clock: clock, secure: secure))
}

private func storedSource(_ store: any ZitadelUserSessionStore) -> (ZitadelFixedClock, ZitadelStoredSession) {
    let clock = ZitadelFixedClock()
    return (clock, ZitadelStoredSession(store: store, sealer: sealer, lifetime: short, clock: clock))
}

private func user(_ clock: ZitadelFixedClock, big: Int = 0) throws -> ZitadelUserSession {
    var claims = ZitadelJSONObject()
    if big > 0 { claims["big"] = .string(String(repeating: "x", count: big)) }
    return try zitadelFakeUserSession(claims: claims, clock: clock)
}

private func refusal(_ work: () async throws -> Void) async -> ZitadelErrorCode? {
    do {
        try await work()
        return nil
    } catch {
        return (error as? ZitadelAuthError)?.code
    }
}

private struct DownStore: ZitadelUserSessionStore {
    struct Down: Error {}
    func create(_ record: ZitadelUserSessionRecord) async throws { throw Down() }
    func read(_ id: ZitadelSessionId) async throws -> ZitadelUserSessionRecord? { throw Down() }
    func updateIfPresent(_ record: ZitadelUserSessionRecord) async throws -> Bool { throw Down() }
    func delete(_ id: ZitadelSessionId) async throws { throw Down() }
}

@Suite private struct CookieChunksAndLimit {
    @Test func splitsALargeSessionAndClearsUnusedChunks() async throws {
        let (clock, source) = cookieSource()
        let large = try await source.save(try user(clock, big: 6000))
        #expect(large.filter { $0.contains(/session\.\d=[^;]/) }.count == 3)
        var loaded = try #require(try await source.load(request(large)))
        #expect(loaded.claims["big"]?.string?.count == 6000)
        loaded.claims = ZitadelClaims()
        let small = try await source.save(loaded)
        #expect(small.filter { $0.contains("Max-Age=0") }.count == 3)
    }

    @Test func clearsThePartsOfAnEarlierLogin() async throws {
        let (clock, source) = cookieSource()
        let login = try await source.save(try user(clock))
        #expect(login.filter { $0.contains(/session\.\d=;/) }.count == 9)
        let loaded = try #require(try await source.load(request(login)))
        #expect(try await source.end(loaded).count == 10)
    }

    @Test func refusesASessionThatIsTooLarge() async throws {
        let (clock, source) = cookieSource()
        let huge = try user(clock, big: 40_000)
        #expect(await refusal { _ = try await source.save(huge) } == .sessionTooLarge)
    }
}

@Suite private struct CookieEnds {
    @Test(arguments: [600.0, 3600.0]) func endsAfterTimeWithoutUse(_ seconds: Double) async throws {
        let (clock, source) = cookieSource()
        let cookies = try await source.save(try user(clock))
        clock.advance(seconds)
        #expect(try await source.load(request(cookies)) == nil)
    }

    @Test func treatsAChangedCookieAsNoSession() async throws {
        let source = cookieSource().1
        #expect(try await source.load(request(["__Host-zitadel-session=abc"])) == nil)
    }
}

@Suite private struct CookieRoundTrip {
    @Test func keepsTheSessionInOneProtectedCookie() async throws {
        let (clock, source) = cookieSource()
        let cookies = try await source.save(try user(clock))
        let first = try #require(cookies.first)
        #expect(
            first.wholeMatch(
                of: /__Host-zitadel-session=.*; Path=\/; Max-Age=3600; HttpOnly; SameSite=Lax; Secure/) != nil)
        #expect(try await source.load(request(cookies))?.userId.value == "user-1")
    }

    @Test func hasNoPrefixOverHttp() async throws {
        let (clock, source) = cookieSource(secure: false)
        let cookie = try #require(try await source.save(try user(clock)).first)
        #expect(cookie.hasPrefix("zitadel-session="))
        #expect(!cookie.contains("Secure"))
    }

    @Test func addsEachCookie() {
        let response = ZitadelHttpResponse(status: 204).adding(cookies: ["a=1", "b=2"])
        #expect(response.headers.values("set-cookie") == ["a=1", "b=2"])
    }

    @Test func roundTripsTheSealedFormAndHidesTheTokensWhenPrinted() throws {
        var session = try zitadelFakeUserSession(team: "t")
        session.amr = ["mfa"]
        let again = try #require(ZitadelUserSession.decode(session.encoded(), clock: ZitadelFixedClock()))
        let written = try ZitadelJSON.parse(session.encoded())
        #expect(canonical(try ZitadelJSON.parse(again.encoded())) == canonical(written))
        #expect(!"\(session)".contains("fake-access-token"))
        var dumped = ""
        dump(session, to: &dumped)
        #expect(!dumped.contains("fake-access-token"))
        #expect(ZitadelUserSession.decode("junk", clock: ZitadelFixedClock()) == nil)
    }
}

@Suite private struct StoredSession {
    @Test func keepsOnlyTheIdInTheCookieAndNeverRevivesADeletedSession() async throws {
        let store = ZitadelMemoryStore()
        let (clock, source) = storedSource(store)
        let session = try user(clock)
        let cookies = try await source.save(session)
        #expect((cookies.first?.count ?? 999) < 200)
        #expect(try await source.load(request(cookies))?.userId.value == "user-1")
        await store.deleteByUser(session.userId)
        #expect(try await source.load(request(cookies)) == nil)
        #expect(await refusal { _ = try await source.save(session) } == .loginRequired)
    }

    @Test func deletesTheRecordAtTheEnd() async throws {
        let store = ZitadelMemoryStore()
        let (clock, source) = storedSource(store)
        let session = try user(clock)
        _ = try await source.save(session)
        _ = try await source.end(session)
        #expect(await store.read(session.id) == nil)
    }

    @Test func mapsAFailingStore() async throws {
        let (clock, source) = storedSource(DownStore())
        let session = try user(clock)
        #expect(await refusal { _ = try await source.save(session) } == .storeUnavailable)
    }

    @Test func offersTheIndexOfItsStore() {
        #expect(storedSource(ZitadelMemoryStore()).1.index != nil)
    }

    @Test func removesAnExpiredRecordWhenARecordIsCreated() async throws {
        let store = ZitadelMemoryStore()
        let expired = ZitadelUserSessionRecord(
            id: try ZitadelSessionId("expired"), userId: try ZitadelUserId("ada"), data: "sealed",
            expiresAt: Date(timeIntervalSince1970: 1))
        let live = ZitadelUserSessionRecord(
            id: try ZitadelSessionId("live"), userId: try ZitadelUserId("grace"), data: "sealed",
            expiresAt: Date(timeIntervalSince1970: 4_000_000_000))
        try await store.create(expired)
        try await store.create(live)
        #expect(await store.read(expired.id) == nil)
        #expect(await store.read(live.id) != nil)
    }

    @Test func dropsTheOldestRecordOfAUserWhoHoldsOneHundred() async throws {
        let store = ZitadelMemoryStore()
        let owner = try ZitadelUserId("ada")
        let far = Date(timeIntervalSince1970: 4_000_000_000)
        for index in 0...100 {
            try await store.create(
                ZitadelUserSessionRecord(
                    id: try ZitadelSessionId("session-\(index)"), userId: owner, data: "sealed", expiresAt: far))
        }
        #expect(await store.read(try ZitadelSessionId("session-0")) == nil)
        for index in 1...100 {
            #expect(await store.read(try ZitadelSessionId("session-\(index)")) != nil)
        }
    }

    @Test func refusesACreateOverTheTotalAndRemovesNothingLive() async throws {
        let store = ZitadelMemoryStore()
        let far = Date(timeIntervalSince1970: 4_000_000_000)
        for index in 0..<100_000 {
            try await store.create(
                ZitadelUserSessionRecord(
                    id: try ZitadelSessionId("session-\(index)"), userId: try ZitadelUserId("user-\(index)"),
                    data: "sealed", expiresAt: far))
        }
        let extra = ZitadelUserSessionRecord(
            id: try ZitadelSessionId("extra"), userId: try ZitadelUserId("extra-user"), data: "sealed",
            expiresAt: far)
        #expect(await refusal { try await store.create(extra) } == .storeUnavailable)
        var missing = 0
        for index in 0..<100_000 {
            let id = try ZitadelSessionId("session-\(index)")
            if await store.read(id) == nil { missing += 1 }
        }
        #expect(missing == 0)
        #expect(await store.read(extra.id) == nil)
    }
}

private let own = "__Host-zitadel_session_abc"
private let shared = "__Host-zitadel_session"
private let live =
    #"{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z","#
    + #""user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}}"#

private final class Calls: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var all: [String] { lock.withLock { found } }
    func add(_ call: String) { lock.withLock { found.append(call) } }
}

// A hosted session whose server answers each probe with the status and body.
private func hosted(
    _ status: Int = 200, _ body: String = live, perRequestOrigin: Bool = false, trust: Bool = false
) throws -> (source: ZitadelHostedSession, calls: Calls) {
    let calls = Calls()
    let http = ZitadelClosureHttpClient { sent in
        let path = ZitadelURL(sent.url)?.path ?? ""
        calls.add("\(sent.method) \(path)")
        if path.hasSuffix("/csrf") {
            return ZitadelHttpResponse(status: 200, body: Data(#"{"csrf_token":"c"}"#.utf8))
        }
        if sent.method == "DELETE" {
            return ZitadelHttpResponse(status: sent.headers["x-zitadel-csrf"] == "c" ? 204 : 403)
        }
        return ZitadelHttpResponse(status: status, body: Data(body.utf8))
    }
    let source = ZitadelHostedSession(
        projectId: try ZitadelProjectId("abc"), projectSecret: try ZitadelSecret("x"), http: http,
        perRequestOrigin: perRequestOrigin, trustForwardedHeaders: trust
    ).forServer("https://zitadel.example.com", insecure: false)
    return (source, calls)
}

private func open(_ source: ZitadelHostedSession, _ cookie: String) async throws -> ZitadelOpenedSession {
    try await ZitadelSessions(source: source).open(sending(cookie))
}

@Test private func AHostedSessionNamesItsUser() async throws {
    let opened = try await open(try hosted().source, "\(own)=tok")
    let session = try #require(opened.session)
    #expect(opened.cookies.isEmpty)
    #expect(session.userId.value == "ada")
    #expect(session.identifier == "ada@example.com")
    #expect(session.identifierProperty == "email")
    #expect(session.display == "Ada")
    #expect(try session.accessToken().reveal() == "tok")
}

@Test private func AServerThatIsNotReachedDecidesNothing() async throws {
    struct Down: Error {}
    let source = try named("abc", ZitadelClosureHttpClient { _ in throw Down() })
    #expect(await refusal { _ = try await open(source, "\(own)=tok") } == .serverUnavailable)
}

@Test private func ASessionOfAnotherProjectIsAskedOnce() async throws {
    let (source, calls) = try hosted(403, #"{"code":"sess.project_mismatch"}"#)
    let copy = source.forServer("https://zitadel.example.com", insecure: false)
    for one in [source, copy, source] {
        let opened = try await open(one, "\(shared)=console")
        #expect(opened.session == nil)
        #expect(opened.cookies.isEmpty)
    }
    #expect(calls.all.count == 1)
}

@Suite private struct ASharedSessionIsCopiedToTheCookieOfTheApplication {
    @Test func keepsTheCookieUntilTheSessionEnds() async throws {
        let opened = try await open(try hosted().source, "\(shared)=tok")
        #expect(opened.session?.userId.value == "ada")
        #expect(opened.cookies.count == 1)
        let cookie = try #require(opened.cookies.first)
        #expect(
            cookie.wholeMatch(
                of: /__Host-zitadel_session_abc=tok; Path=\/; Max-Age=[1-9]\d*; HttpOnly; SameSite=Lax; Secure/)
                != nil)
    }

    @Test func isACookieOfTheBrowserSessionWithoutAnEnd() async throws {
        let endless = live.replacingOccurrences(of: #""expires_at":"2100-01-01T00:00:00Z","#, with: "")
        let opened = try await open(try hosted(200, endless).source, "\(shared)=tok")
        #expect(opened.cookies == ["\(own)=tok; Path=/; HttpOnly; SameSite=Lax; Secure"])
    }
}

@Test private func OnlyARefusedSharedCookieIsCleared() async throws {
    let opened = try await open(try hosted(401).source, "\(shared)=dead")
    #expect(opened.cookies == ["\(shared)=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"])
}

@Suite private struct TheCookieNameFollowsTheRequest {
    @Test(arguments: [
        ("http://localhost:3000/", "", false, "zitadel_session_abc"),
        ("http://app.example.com/", "", false, own),
        ("http://localhost:3000/", "https", false, "zitadel_session_abc"),
        ("http://localhost:3000/", "https", true, own),
        ("http://127.0.0.2:3000/", "", false, "zitadel_session_abc"),
    ])
    func namesTheCookie(_ url: String, _ proto: String, _ trust: Bool, _ want: String) throws {
        let source = try hosted(perRequestOrigin: true, trust: trust).source
        let headers = proto.isEmpty ? [] : [("x-forwarded-proto", proto)]
        #expect(source.cookies(sending("", url: url, headers: headers)).own == want)
    }
}

@Suite private struct SignOutEndsTheSessionWithItsCSRFToken {
    @Test func endsItAtZitadelAndClearsTheCookie() async throws {
        let (source, calls) = try hosted()
        let cookies = try await source.signOut(sending("\(own)=tok"))
        #expect(cookies == ["\(own)=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"])
        #expect(calls.all.contains("DELETE /api/v1/projects/abc/sessions/me"))
    }

    @Test func doesTheSameForASessionThatItLoaded() async throws {
        let (source, calls) = try hosted()
        let session = try #require(try await source.load(sending("\(own)=tok")))
        let cookies = try await source.end(session)
        #expect(cookies.first?.contains("\(own)=; Path=/; Max-Age=0") == true)
        #expect(calls.all.contains("DELETE /api/v1/projects/abc/sessions/me"))
        #expect(try await source.save(session).isEmpty)
    }
}

private let jwt = "eyJhbGciOiJSUzI1NiJ9.e30.sig"

@Test(arguments: [
    (200, live, "other", 2), (401, "{}", "other", 2), (403, #"{"code":"sess.project_mismatch"}"#, "other", 1),
    (500, "{}", "other", 1), (401, "{}", jwt, 1),
])
private func SignOutRetiresTheSharedSessionOfTheProject(
    _ status: Int, _ body: String, _ token: String, _ cleared: Int
) async throws {
    let source = try hosted(status, body).source
    let cookies = try await source.signOut(sending("\(own)=tok; \(shared)=\(token)"))
    #expect(cookies.count == cleared)
}

// The initializer takes each setting as a value of its type. Only the server can be missing.
@Test private func AHostedSessionNeedsItsSettings() async throws {
    let source = ZitadelHostedSession(
        projectId: try ZitadelProjectId("abc"), projectSecret: try ZitadelSecret("x"), http: always(200, nil))
    do {
        _ = try await source.probe(sending("\(own)=tok"))
        Issue.record("accepted")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .configInvalid)
        #expect(error.field == "server")
    }
}
