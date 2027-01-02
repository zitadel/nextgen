import Foundation
import Testing
import ZitadelAuth

private func logoutToken() async throws -> String {
    let form = "grant_type=client_credentials&scope=logout&client_id=test-client&client_secret=test-client-secret"
    let answer = try await ZitadelURLSessionClient().send(
        ZitadelHttpRequest(
            method: "POST", url: "\(try await mock())/zitadel/token",
            headers: ["content-type": "application/x-www-form-urlencoded"], body: Data(form.utf8)))
    return try ZitadelJSON.parse(answer.body)["access_token"]?.string ?? ""
}

private func deliver(_ app: App, _ message: String) async throws -> Int {
    try await app.send(
        "/auth/backchannel-logout", method: "POST",
        headers: [("content-type", "application/x-www-form-urlencoded")], body: "logout_token=\(message)"
    ).status
}

@Test("refuses a message that was changed") private func RefusesAMessageThatWasChanged() async throws {
    let app = try await stored()
    try app.protect()
    #expect(try await app.get("/orders").text == "ada")
    let message = try await logoutToken()
    #expect(try await deliver(app, message + "x") == 400)
    #expect(try await app.send("/orders", jar: app.jar).status == 200)
}

@Test("refuses an access token as a message") private func RefusesAnAccessTokenAsAMessage() async throws {
    let app = try await stored()
    let access = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    #expect(try await deliver(app, access) == 400)
}

@Test("refuses a message that was received before") private func RefusesAMessageThatWasReceivedBefore() async throws {
    let app = try await stored()
    let message = try await logoutToken()
    #expect(try await deliver(app, message) == 200)
    #expect(try await deliver(app, message) == 400)
}

@Test("is not served when sessions cannot be found by user") private func IsNotServedWhenSessionsCannotBeFoundByUser() async throws {
    let app = try await App.start()
    #expect(try await deliver(app, logoutToken()) == 404)
}

@Test("ends the stored session") private func EndsTheStoredSession() async throws {
    let app = try await stored()
    try app.protect()
    #expect(try await app.get("/orders").text == "ada")
    #expect(try await deliver(app, logoutToken()) == 200)
    #expect(try await app.send("/orders", headers: [("accept", "text/html")], jar: app.jar).status == 302)
}
