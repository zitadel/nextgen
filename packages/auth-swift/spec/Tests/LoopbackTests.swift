import Foundation
import Testing
import ZitadelAuth

@Test("fails when no browser opens") private func FailsWhenNoBrowserOpens() async throws {
    let app = try await App.start()
    let login = ZitadelLoopbackLogin(app.auth.login)
    let code = await errorCode {
        _ = try await login.login { _ in throw URLError(.cannotOpenFile) }
    }
    #expect(code == .loginRefused)
}

@Test("reports a login that the server refused") private func ReportsALoginThatTheServerRefused() async throws {
    let app = try await App.start()
    let login = ZitadelLoopbackLogin(app.auth.login)
    let code = await errorCode {
        _ = try await login.login { address in
            let asked = try #require(ZitadelURL(address))
            let redirect = try #require(asked.queryValue("redirect_uri"))
            let back = try #require(ZitadelURL(redirect))
            let refusal = back.addingQuery([
                ("error", "access_denied"), ("state", asked.queryValue("state") ?? ""),
            ])
            Task { _ = try? await app.send(refusal.description) }
        }
    }
    #expect(code == .loginRefused)
}
