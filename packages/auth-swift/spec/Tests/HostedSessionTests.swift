import Foundation
import Testing
import ZitadelAuth

// A small client stands for the session server, which the mock does not have.
private func load(_ project: String) async throws -> ZitadelUserSession? {
    let server = ZitadelClosureHttpClient { _ in
        ZitadelHttpResponse.json(
            .object(
                ZitadelJSONObject([
                    ("session_id", "s1"), ("project_id", .string(project)), ("user_id", "ada"),
                ])))
    }
    let hosted = ZitadelHostedSession(
        projectId: try ZitadelProjectId("p1"), projectSecret: try ZitadelSecret(seal), http: server
    ).forServer("http://127.0.0.1:9", insecure: true)
    return try await hosted.load(
        ZitadelHttpRequest(url: "http://127.0.0.1/", headers: ["cookie": "zitadel_session_p1=token"]))
}

@Test("asks the server who the user is") private func AsksTheServerWhoTheUserIs() async throws {
    #expect(try await load("p1")?.userId.value == "ada")
}

@Test private func ASessionOfAnotherProjectIsRefused() async throws {
    #expect(try await load("p2") == nil)
}
