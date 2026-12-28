import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let lifetime = ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400)

@Test private func CookieVectorPayloadsAndChunks() async throws {
    for name in ["cookie", "resources"] {
        let file = try vectors(name)
        let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
        try await each(name, "payloads") { one in
            let plain = try #require(sealer.open(one["purpose"]!.string!, one["sealed"]!.string!))
            #expect(canonical(try ZitadelJSON.parse(plain)) == canonical(one["json"]), "\(one["name"]!.text())")
        }
    }
}

@Test private func CookieVectors() async throws {
    let file = try vectors("cookie")
    let payload = try #require(try list(file["payloads"]).first { $0["name"]?.string == "session" })
    let source = ZitadelCookieSession(
        sealer: try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)]), lifetime: lifetime,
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
    let file = try vectors("resources")
    let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
    let one = try #require(try list(file["payloads"]).first { $0["purpose"]?.string == "session" })
    let plain = try #require(sealer.open("session", one["sealed"]!.string!))
    let session = try #require(ZitadelUserSession.decode(plain, clock: ZitadelFixedClock()))
    let again = try ZitadelJSON.parse(session.encoded())
    #expect(canonical(again["resources"]) == canonical(one["json"]?["resources"]))
}

private func hosted(_ project: String, _ http: any ZitadelHttpClient, insecure: Bool = false) throws
    -> ZitadelHostedSession
{
    ZitadelHostedSession(
        projectId: try ZitadelProjectId(project), projectSecret: try ZitadelSecret("x"), http: http
    ).forServer("https://zitadel.example.com", insecure: insecure)
}

@Test private func CookieNameVectors() async throws {
    try await each("hosted", "cookieNames") { one in
        let source = try hosted(one["project"]!.string!, always(200, nil), insecure: one["secure"]?.bool == false)
        let names = source.cookies()
        #expect(names.own == one["name"]?.string)
        #expect(names.shared == one["shared"]?.string)
    }
}

@Test private func ProbeVectors() async throws {
    try await each("hosted", "probe") { one in
        let source = try hosted("abc", always(one["status"]!.int!, one["body"]))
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
