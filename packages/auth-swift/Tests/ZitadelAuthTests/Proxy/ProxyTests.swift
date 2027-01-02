import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let exchange = "/__nextgen/api/v1/projects/abc/sessions/exchange"
private let probe = "/__nextgen/api/v1/projects/abc/sessions/me"
private let own = "__Host-zitadel_session_abc"
private let shared = "__Host-zitadel_session"
private let session = #"{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z"}"#

private final class Log: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [ZitadelHttpRequest] = []
    var all: [ZitadelHttpRequest] { lock.withLock { found } }
    func add(_ request: ZitadelHttpRequest) { lock.withLock { found.append(request) } }
    func clear() { lock.withLock { found = [] } }
}

// A ZITADEL behind a proxy.
private struct World {
    let proxy: ZitadelHostedProxy
    let log = Log()

    // With `app` nil the address of the application is read from each request.
    init(
        app: String? = "https://app.example.com/auth/callback", loginPath: String? = nil, trust: Bool = false,
        timeout: Double = 5, peer: String? = nil, project: String = "abc",
        reply: @escaping @Sendable (ZitadelHttpRequest) async throws -> ZitadelHttpResponse = { _ in
            ZitadelHttpResponse(status: 200, body: Data("ok".utf8))
        }
    ) throws {
        let log = log
        let hosted = ZitadelHostedSession(
            projectId: try ZitadelProjectId(project), projectSecret: try ZitadelSecret("project-secret"),
            http: ZitadelClosureHttpClient {
                log.add($0)
                return try await reply($0)
            },
            perRequestOrigin: app == nil, trustForwardedHeaders: trust, timeout: timeout
        ).forServer("https://zitadel.example.com", insecure: false)
        proxy = try ZitadelHostedProxy(
            hosted: hosted, server: "https://zitadel.example.com", app: app, loginPath: loginPath ?? "/login",
            clientAddress: { _ in peer })
    }

    @discardableResult
    func call(_ method: String, _ path: String, _ headers: ZitadelHeaders = [:], body: String? = nil) async
        -> ZitadelHttpResponse
    {
        log.clear()
        let sent = body ?? (method == "GET" ? "" : "{}")
        return await proxy.fetch(
            ZitadelHttpRequest(
                method: method, url: "http://app.internal\(path)", headers: headers, body: Data(sent.utf8)))
    }

    func sent(_ name: String) -> String? { log.all.first?.headers[name] }
}

@Suite private struct ProxyPathVectors {
    @Test("passes %s on", arguments: [
        Vector(id: "/__nextgen/api/v1/projects/abc/sessions/me", value: "/__nextgen/api/v1/projects/abc/sessions/me"),
        Vector(id: "/__nextgen/idp/google/callback", value: "/__nextgen/idp/google/callback"),
        Vector(id: "/__nextgen/oauth/abc", value: "/__nextgen/oauth/abc"),
        Vector(id: "/__nextgen/oauth/abc/token", value: "/__nextgen/oauth/abc/token"),
        Vector(
            id: "/__nextgen/oauth/abc/.well-known/openid-configuration",
            value: "/__nextgen/oauth/abc/.well-known/openid-configuration"),
        Vector(
            id: "/__nextgen/.well-known/oauth-authorization-server/oauth/abc",
            value: "/__nextgen/.well-known/oauth-authorization-server/oauth/abc"),
        Vector(
            id: "/__nextgen/.well-known/openid-configuration/oauth/abc",
            value: "/__nextgen/.well-known/openid-configuration/oauth/abc"),
        Vector(
            id: "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
            value: "/.well-known/oauth-authorization-server/__nextgen/oauth/abc"),
    ])
    func passesOn(_ one: Vector) async throws {
        let world = try World()
        #expect(await world.call("GET", one.value.string!).status == 200)
        #expect(world.log.all.count == 1)
    }

    @Test("answers %s with 404 and calls nothing", arguments: [
        Vector(id: "/__nextgen/oauth", value: "/__nextgen/oauth"),
        Vector(id: "/__nextgen/oauth/abcd", value: "/__nextgen/oauth/abcd"),
        Vector(id: "/__nextgen/oauth/abcd/token", value: "/__nextgen/oauth/abcd/token"),
        Vector(id: "/__nextgen/oauth/ab", value: "/__nextgen/oauth/ab"),
        Vector(
            id: "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd",
            value: "/__nextgen/.well-known/oauth-authorization-server/oauth/abcd"),
        Vector(
            id: "/__nextgen/.well-known/openid-configuration/oauth/abcd",
            value: "/__nextgen/.well-known/openid-configuration/oauth/abcd"),
        Vector(
            id: "/__nextgen/.well-known/oauth-authorization-server/oauth",
            value: "/__nextgen/.well-known/oauth-authorization-server/oauth"),
        Vector(
            id: "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd",
            value: "/.well-known/oauth-authorization-server/__nextgen/oauth/abcd"),
        Vector(
            id: "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x",
            value: "/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x"),
        Vector(
            id: "/.well-known/oauth-authorization-server/__nextgen/oauth",
            value: "/.well-known/oauth-authorization-server/__nextgen/oauth"),
        Vector(id: "/__nextgen/%6Fauth/abc/token", value: "/__nextgen/%6Fauth/abc/token"),
        Vector(id: "/__nextgen/oauth/abc/../abcd/token", value: "/__nextgen/oauth/abc/../abcd/token"),
        Vector(id: "/__nextgen/oauth/abc%2F..%2Fabcd", value: "/__nextgen/oauth/abc%2F..%2Fabcd"),
        Vector(id: "/__nextgen/admin", value: "/__nextgen/admin"),
    ])
    func answers404AndCallsNothing(_ one: Vector) async throws {
        let world = try World()
        #expect(await world.call("GET", one.value.string!).status == 404)
        #expect(world.log.all.isEmpty)
    }

    @Test("answers %s with 404", arguments: ["/other", "/__nextgen", "/__nextgen/api%2fv1/x", "/__nextgen/api/v1/%zz"])
    func answers404(_ path: String) async throws {
        #expect(try await World().call("GET", path).status == 404)
    }
}

@Test private func answersAsZitadelDoes() async throws {
    let response = try await World().call("GET", "/__nextgen/oauth/abcd/token")
    #expect(response.headers["cache-control"] == "no-store")
    let body = try ZitadelJSON.parse(response.body)
    #expect(body["error"]?.string == "invalid_request")
    #expect(body["error_description"]?.string == "no authorization server at this issuer")
}

@Test private func asksForTheMetadataOfTheProject() async throws {
    let world = try World()
    await world.call("GET", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc")
    let asked = try #require(world.log.all.first?.address)
    #expect(asked.path == "/.well-known/oauth-authorization-server/oauth/abc")
}

@Test private func replacesWhatTheCallerSays() async throws {
    let world = try World(loginPath: "/sign-in?lang=de")
    await world.call(
        "GET", probe,
        [
            "x-zitadel-login-path": "/evil", "x-zitadel-user": "admin", "x-forwarded-host": "evil.example",
            "x-zitadel-csrf": "c",
        ])
    #expect(world.sent("x-zitadel-login-path") == "/sign-in")
    #expect(world.sent("x-zitadel-user") == nil && world.sent("x-zitadel-csrf") == "c")
    #expect(world.sent("x-forwarded-prefix") == "/__nextgen")
    #expect(world.sent("x-forwarded-host") == "app.example.com" && world.sent("x-forwarded-proto") == "https")
}

@Test private func tellsZitadelLogin() async throws {
    let world = try World()
    await world.call("GET", probe)
    #expect(world.sent("x-zitadel-login-path") == "/login")
}

@Test("reads headers that are %s", arguments: [
    ("not trusted", false, "app.internal", "http"), ("trusted", true, "app.example.com", "https"),
])
private func readsHeadersThatAre(_ name: String, _ trust: Bool, _ host: String, _ proto: String) async throws {
    let world = try World(app: nil, trust: trust)
    await world.call("GET", probe, ["x-forwarded-host": "app.example.com", "x-forwarded-proto": "https"])
    #expect(world.sent("x-forwarded-host") == host && world.sent("x-forwarded-proto") == proto)
}

@Test("sends the chain: $name", arguments: [
    Vector(
        id: "not trusted",
        value: [
            "trust": false,
            "peer": "192.0.2.1",
            "sent": "203.0.113.9",
            "forwarded": "192.0.2.1",
        ]),
    Vector(
        id: "trusted",
        value: [
            "trust": true,
            "peer": "192.0.2.1",
            "sent": "203.0.113.9",
            "forwarded": "203.0.113.9, 192.0.2.1",
        ]),
    Vector(
        id: "trusted without a chain",
        value: [
            "trust": true,
            "peer": "192.0.2.1",
            "sent": "",
            "forwarded": "192.0.2.1",
        ]),
])
private func sendsTheChain(_ one: Vector) async throws {
    let world = try World(trust: one["trust"]?.bool ?? false, peer: one["peer"]?.string)
    var headers = ZitadelHeaders()
    if let sent = one["sent"]?.string, !sent.isEmpty { headers.set("x-forwarded-for", sent) }
    await world.call("GET", probe, headers)
    #expect((world.sent("x-forwarded-for") ?? "") == (one["forwarded"]?.string ?? ""))
}

@Suite private struct TheExchangeGetsTheSecretOfTheProject {
    @Test(arguments: [("sec-fetch-site", "same-origin"), ("origin", "https://app.example.com"), ("", "")])
    func addsIt(_ name: String, _ value: String) async throws {
        let world = try World()
        await world.call("POST", exchange, name.isEmpty ? [:] : ZitadelHeaders([(name, value)]))
        #expect(world.sent("authorization") == "Bearer project-secret")
    }

    @Test func addsItForAProjectIDThatAPathEscapes() async throws {
        let world = try World(project: "a b")
        await world.call("POST", "/__nextgen/api/v1/projects/a%20b/sessions/exchange")
        #expect(world.sent("authorization") == "Bearer project-secret")
    }
}

@Test(arguments: [
    ("POST", exchange, "sec-fetch-site", "cross-site"), ("POST", exchange, "origin", "https://evil.example"),
    ("GET", exchange, "", ""), ("POST", probe, "", ""),
    ("POST", "/__nextgen/api/v1/projects/abcd/sessions/exchange", "sec-fetch-site", "same-origin"),
])
private func OtherCallsDoNotGetTheSecret(_ method: String, _ path: String, _ name: String, _ value: String)
    async throws
{
    let world = try World()
    await world.call(method, path, name.isEmpty ? [:] : ZitadelHeaders([(name, value)]))
    #expect(world.log.all.count == 1 && world.sent("authorization") == nil)
}

@Test("keeps it on %s", arguments: [exchange, "/__nextgen/oauth/abc/token"])
private func TheAuthorizationOfTheCallerPasses(_ path: String) async throws {
    let world = try World()
    await world.call("POST", path, ["authorization": "Bearer mine", "proxy-authorization": "Basic eA=="])
    #expect(world.sent("authorization") == "Bearer mine" && world.sent("proxy-authorization") == nil)
}

@Test private func passesNoCookieOrHeaderThatMustNotReachZitadel() async throws {
    let world = try World()
    await world.call(
        "POST", exchange,
        [
            "connection": "x-foo", "x-foo": "hop",
            "cookie":
                "\(own)=tok; \(shared)=planted; __Host-zitadel-session=lib; zitadel_session_x=1; app=1; __Host-_zsso=s",
        ])
    #expect(world.sent("x-foo") == nil)
    #expect(world.sent("cookie") == "__Host-_zsso=s; \(shared)=tok")
}

@Test("handles %s", arguments: [
    (probe, "__Host-zitadel_session=console" as String?), ("/__nextgen/api/v1/projects/abc/users/me", nil),
])
private func TheSharedCookieGoesUpWithTheSessionProbeOnly(_ path: String, _ want: String?) async throws {
    let world = try World()
    await world.call("GET", path, ["cookie": "\(shared)=console"])
    #expect(world.sent("cookie") == want)
}

@Test private func renamesItAndKeepsItOutOfCaches() async throws {
    let world = try World { _ in
        ZitadelHttpResponse(
            status: 200,
            headers: ZitadelHeaders([
                ("set-cookie", "__Host-zitadel_session=new; Path=/x; Domain=id.example.com; Max-Age=60"),
                ("set-cookie", "zitadel_session_other=x"),
            ]))
    }
    let response = await world.call("POST", exchange)
    #expect(response.headers.values("set-cookie") == ["\(own)=new; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure"])
    #expect(response.headers["cache-control"] == "private, no-store")
}

@Test private func leavesTheAnswerCacheable() async throws {
    let world = try World { _ in
        ZitadelHttpResponse(status: 200, headers: ["cache-control": "public, max-age=60"], body: Data("x".utf8))
    }
    let response = await world.call("GET", "/__nextgen/api/v1/x")
    #expect(response.headers["cache-control"] == "public, max-age=60")
}

@Test private func answers502AndCopiesNothing() async throws {
    let world = try World { _ in ZitadelHttpResponse(status: 200, body: Data(count: (1 << 20) + 1)) }
    let response = await world.call("GET", probe, ["cookie": "\(shared)=tok"])
    #expect(response.status == 502)
    #expect(response.headers.values("set-cookie").isEmpty)
}

@Test private func copiesTheSessionAndPassesTheAnswerOn() async throws {
    let world = try World { _ in ZitadelHttpResponse(status: 200, body: Data(session.utf8)) }
    let response = await world.call("GET", probe, ["cookie": "\(shared)=tok"])
    let cookie = try #require(response.headers.values("set-cookie").first)
    #expect(cookie.hasPrefix("\(own)=tok; ") && cookie.contains(/Max-Age=[1-9]/))
    #expect(response.headers["cache-control"] == "private, no-store")
    #expect(response.text == session)
}

@Test("handles %s", arguments: [
    ("sign in", "POST", exchange, "abc", true, false), ("sign out", "DELETE", probe, "abc", true, true),
    ("sign out of another project", "DELETE", probe, "abcd", false, false),
])
private func SigningInOrOutRetiresTheSharedSession(
    _ name: String,
    _ method: String, _ path: String, _ project: String, _ cleared: Bool, _ revoked: Bool
) async throws {
    let world = try World { request in
        if request.method == "POST" {
            return ZitadelHttpResponse(status: 200, headers: ["set-cookie": "__Host-zitadel_session=new"])
        }
        if request.method == "DELETE" { return ZitadelHttpResponse(status: 204) }
        return request.url.hasSuffix("/csrf")
            ? .json(["csrf_token": "c"]) : .json(["project_id": .string(project), "user_id": "ada"])
    }
    let response = await world.call(method, path, ["cookie": "\(shared)=old"])
    let gone = response.headers.values("set-cookie").contains { $0.hasPrefix("\(shared)=; Path=/; Max-Age=0") }
    #expect(gone == cleared)
    #expect(world.log.all.dropFirst().contains { $0.method == "DELETE" } == revoked)
}

@Suite private struct ARedirectStaysOnTheApplication {
    @Test("moves the redirect %j", arguments: [
        ("https://evil.example.com//x?a=1", "/x?a=1" as String?),
        ("next?flow=1", "/__nextgen/idp/google/next?flow=1"), ("javascript:alert(1)", nil), ("", nil),
    ])
    func movesTheRedirect(_ location: String, _ want: String?) async throws {
        let world = try World { _ in ZitadelHttpResponse(status: 200, headers: ["location": location]) }
        let response = await world.call("GET", "/__nextgen/idp/google/callback")
        #expect(response.headers["location"] == want)
    }

    @Test func movesARedirectOfTheHeadersAlone() throws {
        let headers = ZitadelProxyHeaders(appCookie: own, app: "https://a.example")
        let moved = headers.response(
            ["location": "https://evil.example/ui/login?a=1"],
            request: try #require(ZitadelURL("https://a.example/__nextgen/api/v1/x")))
        #expect(moved["location"] == "/ui/login?a=1")
    }
}

@Suite private struct ASlowServerIsCutOff {
    // The HTTP client cuts off at the time limit of the request.
    @Test func answers502AfterTheTimeLimit() async throws {
        let log = Log()
        let world = try World(timeout: 0.01) { request in
            log.add(request)
            try await Task.sleep(for: .seconds(request.timeout))
            throw CancellationError()
        }
        #expect(await world.call("GET", probe).status == 502)
        #expect(log.all.map(\.timeout) == [0.01])
    }

    @Test func answers502WhenZitadelCannotBeReachedAnd413ForALargeBody() async throws {
        let world = try World { _ in throw CancellationError() }
        #expect(await world.call("GET", "/__nextgen/api/v1/x").status == 502)
        let body = String(repeating: "x", count: (1 << 20) + 1)
        #expect(await world.call("POST", "/__nextgen/api/v1/x", body: body).status == 413)
    }
}
