import Foundation
import Testing
import ZitadelAuth

@Test private func LogoutEndsTheSessionInTheApplicationAndAtTheServer() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    let answer = try await app.send("/auth/logout", method: "POST", jar: app.jar)
    #expect(answer.location?.hasPrefix("\(app.server)/zitadel/endsession?") == true, "\(answer.status)")
    #expect(try await app.send("/orders", jar: app.jar).status == 302)
}

@Test private func ALogoutByALinkOrAStrangeReturnIsRefused() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    for path in ["/auth/logout", "/auth/logout/callback?state=unknown"] {
        #expect(try await app.send(path, headers: [("cookie", app.jar.header)]).status >= 400, "\(path)")
    }
    #expect(try await app.get("/orders").text == "ada")
}
