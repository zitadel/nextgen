import Foundation
import Testing
import ZitadelAuth

@Test private func AUserWithoutASessionLogsIn() async throws {
    let app = try await App.start()
    try app.protect()
    let answer = try await app.get("/orders")
    #expect(answer.status == 200)
    #expect(answer.text == "ada")
    #expect(URL(string: answer.url)?.path == "/orders")
}

@Test private func ACallbackWorksOnceAndOnlyForTheBrowserThatStarted() async throws {
    let app = try await App.start()
    try app.protect()
    let callback = try await app.callback()
    let held = [("cookie", app.jar.header)]
    #expect(try await app.send(callback).status == 400, "another browser")
    #expect(try await app.send(callback, headers: held).status < 400, "first")
    #expect(try await app.send(callback, headers: held).status == 400, "second")
}
