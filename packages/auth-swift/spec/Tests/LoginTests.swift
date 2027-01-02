import Foundation
import Testing
import ZitadelAuth

@Test("logs a user without a session in") private func LogsAUserWithoutASessionIn() async throws {
    let app = try await App.start()
    try app.protect()
    let answer = try await app.get("/orders")
    #expect(answer.status == 200)
    #expect(answer.text == "ada")
    #expect(URL(string: answer.url)?.path == "/orders")
}

@Test("logs a command-line tool in") private func LogsACommandLineToolIn() async throws {
    let app = try await App.start()
    let login = ZitadelLoopbackLogin(app.auth.login)
    let tokens = try await login.login { address in
        Task { _ = try? await app.send(address, follow: true) }
    }
    #expect(!tokens.accessToken.reveal().isEmpty)
    #expect(tokens.idToken != nil)
}

@Test("sends the browser to the login server with PKCE") private func SendsTheBrowserToTheLoginServerWithPKCE() async throws {
    let app = try await App.start()
    try app.protect()
    let answer = try await app.send("/orders", jar: app.jar)
    #expect(query(answer.location ?? "", "code_challenge_method") == "S256")
}

@Test("refuses a callback that no login of the browser started") private func RefusesACallbackThatNoLoginOfTheBrowserStarted() async throws {
    let app = try await App.start()
    #expect(try await app.send("/auth/callback?code=c&state=unknown").status == 400)
}

@Test private func RefusesACallbackFromAnotherBrowser() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = try await app.callback()
    #expect(try await app.send(callback).status == 400)
}

@Test("refuses a callback that was used before") private func RefusesACallbackThatWasUsedBefore() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = try await app.callback()
    let held = [("cookie", app.jar.header)]
    #expect(try await app.send(callback, headers: held).status < 400)
    #expect(try await app.send(callback, headers: held).status == 400)
}

@Test("never returns to another site") private func NeverReturnsToAnotherSite() async throws {
    let app = try await App.start()
    let answer = try await app.send("/auth/login?return_to=https://evil.example.com/", follow: true, jar: app.jar)
    #expect(answer.url.hasPrefix(app.url))
}

@Test("refuses a login that the login server refused") private func RefusesALoginThatTheLoginServerRefused() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = changed(try await app.callback(), ["code": nil, "error": "access_denied"])
    #expect(try await app.send(callback, jar: app.jar).status == 403)
}

@Test("refuses a cookie that was changed") private func RefusesACookieThatWasChanged() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    let changed = app.jar.cookies.value.map { "\($0.key)=x\($0.value)" }.joined(separator: "; ")
    #expect(try await app.send("/orders", headers: [("cookie", changed), ("accept", "text/html")]).status == 302)
}
