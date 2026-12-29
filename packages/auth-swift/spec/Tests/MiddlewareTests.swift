import Foundation
import Testing
import ZitadelAuth

private func application() async throws -> App {
    let app = try await App.start()
    let sessions = try app.auth.middleware()
    app.page(
        "/who",
        raw { request in
            await sessions.handle(request) { _, caller in
                ZitadelHttpResponse(status: 200, body: Data("user=\(caller.session?.userId.value ?? "")".utf8))
            }
        })
    return app
}

@Test private func TheMiddlewareKeepsTheSessionOfARequest() async throws {
    let app = try await application()
    #expect(try await app.get("/who").text == "user=")
    _ = try await app.get("/auth/login")
    #expect(try await app.get("/who").text == "user=ada")
}

@Test private func TheMiddlewareLogsInGivesTheSessionAndLogsOut() async throws {
    let app = try await application()
    #expect(try await app.get("/who").text == "user=")
    _ = try await app.get("/auth/login")
    #expect(try await app.get("/who").text == "user=ada")
    #expect(try await app.send("/auth/logout", method: "POST", jar: app.jar).status == 303)
    #expect(try await app.get("/who").text == "user=")
}

@Test private func TheMiddlewareTreatsAChangedCookieAsAGuest() async throws {
    let app = try await application()
    _ = try await app.get("/auth/login")
    let changed = app.jar.cookies.value.map { "\($0.key)=x\($0.value)" }.joined(separator: "; ")
    #expect(try await app.send("/who", headers: [("cookie", changed)]).text == "user=")
}
