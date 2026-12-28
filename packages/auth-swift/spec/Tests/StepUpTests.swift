import Foundation
import Testing
import ZitadelAuth

@Test private func ARiskyActionAsksForAStrongerLogin() async throws {
    let app = try await App.start()
    _ = try await app.get("/auth/login")
    try app.protect("/pay", app.auth.guards.stepUp(ZitadelAssurance(mfa: true)))
    let answer = try await app.send("/pay", jar: app.jar)
    #expect(answer.status == 302)
    #expect(answer.location?.contains("acr_values=mfa") == true)
}

@Test private func ALoginThatIsWeakerThanAskedIsRefused() async throws {
    let app = try await App.start()
    let login = app.auth.login
    app.page(
        "/start",
        raw { request in
            try await login.start(
                ZitadelLoginStartOptions(assurance: ZitadelAssurance(mfa: true)), request: request
            ).response
        })
    #expect(try await app.get("/start").status >= 400)
}
