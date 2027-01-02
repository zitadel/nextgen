import Foundation
import Testing
import ZitadelAuth

@Test("ends the session in the application and at the server") private func EndsTheSessionInTheApplicationAndAtTheServer() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    let answer = try await app.send("/auth/logout", method: "POST", jar: app.jar)
    #expect(answer.location?.hasPrefix("\(app.server)/zitadel/endsession?") == true, "\(answer.status)")
    #expect(try await app.send("/orders", headers: [("accept", "text/html")], jar: app.jar).status == 302)
}

@Test("refuses a logout by a link") private func RefusesALogoutByALink() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    #expect(try await app.send("/auth/logout", headers: [("cookie", app.jar.header)]).status >= 400)
    #expect(try await app.get("/orders").text == "ada")
}

@Test("refuses an answer that no logout of the browser started") private func RefusesAnAnswerThatNoLogoutOfTheBrowserStarted() async throws {
    let app = try await App.start()
    #expect(try await app.send("/auth/logout/callback?state=unknown").status >= 400)
}
