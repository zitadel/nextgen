import Foundation
import Testing
import ZitadelAuth

private let info = ZitadelClientInfo(name: "Orders", redirectURLs: ["https://app.example.com/callback"])

@Test("is served at its own address") private func IsServedAtItsOwnAddress() async throws {
    let address = "https://app.example.com/oauth/client.json"
    let document = try ZitadelClientDocument(url: address, info: info)
    let app = try await App.start()
    let handler = document.handler()
    app.page("/oauth/client.json", raw { try await handler($0) })
    let answer = try await app.get("/oauth/client.json")
    #expect(answer.status == 200)
    #expect(try ZitadelJSON.parse(Data(answer.text.utf8))["client_id"]?.string == address)
}

@Test("serves the document only for reading") private func ServesTheDocumentOnlyForReading() async throws {
    let address = "https://app.example.com/oauth/client.json"
    let document = try ZitadelClientDocument(url: address, info: info)
    let app = try await App.start()
    let handler = document.handler()
    app.page("/oauth/client.json", raw { await handler($0) })
    #expect(try await app.send("/oauth/client.json", method: "POST").status >= 400)
}

@Test(
    "cannot use %s as client ID",
    arguments: ["http://app.example.com/client.json", "https://app.example.com"])
private func CannotUseAsClientID(_ address: String) {
    let error = #expect(throws: ZitadelAuthError.self) {
        _ = try ZitadelClientDocument(url: address, info: info)
    }
    #expect(error?.code == .configInvalid)
}
