import Foundation
import Testing
import ZitadelAuth

@Test private func ARefusedLoginIsForbidden() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = changed(try await app.callback(), ["code": nil, "error": "access_denied"])
    #expect(try await app.send(callback, jar: app.jar).status == 403)
}

@Test("does not log the user in") private func DoesNotLogTheUserIn() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    try app.protect()
    let callback = try await app.callback()
    faults.state.change { $0.refuse = true }
    let answer = try await app.send(callback, headers: [("cookie", app.jar.header)])
    #expect(answer.status >= 400)
    #expect(!app.jar.header.contains("session"))
}

@Test private func ARefusedCodeIsSentOnce() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    try app.protect()
    let callback = try await app.callback()
    faults.state.change { $0.refuse = true }
    let held = [("cookie", app.jar.header)]
    #expect(try await app.send(callback, headers: held).status >= 400)
    #expect(try await app.send(callback, headers: held).status == 400)
}
