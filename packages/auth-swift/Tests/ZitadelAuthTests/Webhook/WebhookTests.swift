import Foundation
import Testing

@testable import ZitadelAuth

@Test private func WebhookVectors() async throws {
    let file = try vectors("webhook")
    let verifier = try ZitadelWebhookVerifier(
        try ZitadelSecret(file["secret"]!.string!), clock: clockAt(file["now"]),
        toleranceSeconds: file["toleranceSeconds"]!.int!)
    try await each("webhook", "cases") { one in
        var head = ZitadelHeaders()
        head.set(file["headerName"]!.string!, one["header"]!.string!)
        let request = ZitadelHttpRequest(
            method: "POST", url: "https://app.example.com/hook", headers: head,
            body: Data(one["body"]!.string!.utf8))
        let code = await errorCode { _ = try await verifier.verify(request) }
        #expect((code == nil) == one["valid"]?.bool, "\(one["name"]!.text()) \(code ?? "")")
    }
}
