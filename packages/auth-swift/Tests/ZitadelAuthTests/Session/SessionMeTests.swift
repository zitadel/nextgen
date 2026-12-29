import Foundation
import Testing

@testable import ZitadelAuth

private final class Server: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    private var code = 200
    var calls: [String] { lock.withLock { found } }
    var status: Int {
        get { lock.withLock { code } }
        set { lock.withLock { code = newValue } }
    }
    func add(_ call: String) { lock.withLock { found.append(call) } }
    func forget() { lock.withLock { found = [] } }
}

private func source(_ server: Server) throws -> ZitadelHostedSession {
    ZitadelHostedSession(
        projectId: try ZitadelProjectId("abc"), projectSecret: try ZitadelSecret("x"),
        http: ZitadelClosureHttpClient { sent in
            let url = ZitadelURL(sent.url)
            let query = url?.query.map { $0.isEmpty ? "" : "?\($0)" } ?? ""
            server.add("\(sent.method) \(url?.path ?? "")\(query) \(sent.headers["cookie"] ?? "")")
            let body = #"{"session_id":"s","project_id":"abc","user_id":"ada"}"#
            return ZitadelHttpResponse(status: server.status, body: Data(body.utf8))
        }
    ).forServer("https://zitadel.example.com", insecure: false)
}

// The reads of a signed-in user.
private func reads(_ server: Server) async throws -> ZitadelMe {
    let source = try source(server)
    var headers = ZitadelHeaders()
    headers.set("cookie", "__Host-zitadel_session_abc=tok")
    let session = try await source.load(ZitadelHttpRequest(url: "https://app.example.com/", headers: headers))
    server.forget()
    return try #require(source.me(session))
}

private let meReads: [Read] = [
    Read(name: "profile", path: "/api/v1/projects/abc/users/me"),
    Read(name: "userSchema", path: "/api/v1/projects/abc/users/me/schema"),
    Read(name: "sessionDetails", path: "/api/v1/projects/abc/sessions/me"),
    Read(name: "sessions", path: "/api/v1/projects/abc/users/me/sessions"),
    Read(name: "passkeys", path: "/api/v1/projects/abc/users/me/passkeys"),
    Read(name: "identityLinks", path: "/api/v1/projects/abc/users/me/identity_links"),
    Read(name: "consents", path: "/api/v1/projects/abc/users/me/consents"),
    Read(name: "passwordState", path: "/api/v1/projects/abc/users/me/password"),
    Read(name: "accessTokens", path: "/api/v1/platform/users/me/personal_access_tokens"),
    Read(name: "teams", path: "/api/v1/projects/abc/users/me/teams"),
]

private struct Read: Sendable {
    let name: String
    let path: String
}

private func read(_ me: ZitadelMe, _ name: String) async throws -> ZitadelJSON? {
    switch name {
    case "profile": return try await me.profile()
    case "userSchema": return try await me.userSchema()
    case "sessionDetails": return try await me.sessionDetails()
    case "sessions": return try await me.sessions()
    case "passkeys": return try await me.passkeys()
    case "identityLinks": return try await me.identityLinks()
    case "consents": return try await me.consents()
    case "passwordState": return try await me.passwordState()
    case "accessTokens": return try await me.accessTokens()
    case "teams": return try await me.teams()
    default: return nil
    }
}

@Suite private struct MeReadVectors {
    @Test func coversEveryRead() {
        #expect(meReads.count == 10)
    }

    @Test("reads %s", arguments: meReads) func readsOne(_ one: Read) async throws {
        let server = Server()
        let me = try await reads(server)
        let answer = try await read(me, one.name)
        #expect(answer?["user_id"]?.string == "ada")
        #expect(server.calls == ["GET \(one.path) __Host-zitadel_session=tok"])
    }
}

@Test private func namesTheOtherProjectInThePath() async throws {
    let server = Server()
    let me = try await reads(server)
    _ = try await me.sessions([("limit", "2"), ("project_id", "other")])
    #expect(server.calls.first?.contains("GET /api/v1/projects/other/users/me/sessions?limit=2 ") == true)
}

@Test("maps %i to %s", arguments: [(401, ZitadelErrorCode.serverRefused), (502, .serverUnavailable)])
private func mapsTo(_ status: Int, _ want: ZitadelErrorCode) async throws {
    let server = Server()
    let me = try await reads(server)
    server.status = status
    do {
        _ = try await me.profile()
        Issue.record("accepted")
    } catch let error as ZitadelAuthError {
        #expect(error.code == want)
    }
}

@Test private func hasNoReadsWithoutOne() throws {
    #expect(try source(Server()).me(nil) == nil)
}
