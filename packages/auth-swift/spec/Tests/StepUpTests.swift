import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

@Test private func ARiskyActionAsksForAStrongerLogin() async throws {
    let app = try await App.start()
    _ = try await app.get("/auth/login")
    try app.protect("/pay", app.auth.guards.stepUp(ZitadelAssurance(mfa: true)))
    let answer = try await app.send("/pay", jar: app.jar)
    #expect(answer.status == 302)
    #expect(answer.location?.contains("acr_values=mfa") == true)
}

@Test private func ALoginThatIsTooOldIsSentToTheLoginPage() async throws {
    let clock = ZitadelFixedClock(Date())
    let app = try await App.start(options: ZitadelAuthOptions(services: ZitadelServices(clock: clock)))
    _ = try await app.get("/auth/login")
    try app.protect("/safe", app.auth.guards.stepUp(ZitadelAssurance(maxAgeSeconds: 60)))
    clock.advance(180)
    let answer = try await app.send("/safe", jar: app.jar)
    #expect(answer.location?.contains("max_age=60") == true)
}

@Test private func AnAPICallerIsAskedForAStrongerLogin() async throws {
    let app = try await App.start()
    let resource = try app.auth.resource(ZitadelResourceUrl(api))
    try app.protect("/api", app.auth.guards.stepUp(ZitadelAssurance(mfa: true), first: resource.guard()))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let answer = try await app.send("/api", headers: [("authorization", "Bearer \(token)")])
    #expect(answer.headers["www-authenticate"]?.contains("insufficient_user_authentication") == true)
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
