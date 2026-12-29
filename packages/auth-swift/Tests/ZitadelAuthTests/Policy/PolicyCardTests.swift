import Foundation
import Testing

@testable import ZitadelAuth

private let card = ZitadelServerCard(name: "com.example/todos", version: "1", description: "Todos.")

private func get(_ handler: ZitadelHandler, _ method: String = "GET") async -> ZitadelHttpResponse {
    await handler(ZitadelHttpRequest(method: method, url: "\(mcpURL)/server-card"))
}

@Suite private struct ServerCardAndCatalog {
    @Test func describesTheEndpointAndNothingAboutItsTools() async throws {
        let response = await get(try zitadelServerCard(mcpURL, card))
        #expect(response.headers["access-control-allow-origin"] == "*")
        let want: ZitadelJSON = [
            "name": "com.example/todos", "version": "1", "description": "Todos.",
            "remotes": [
                [
                    "type": "streamable-http", "url": .string(mcpURL),
                    "supportedProtocolVersions": ZitadelJSON(zitadelProtocolVersions),
                ]
            ],
        ]
        #expect(canonical(try ZitadelJSON.parse(response.body)) == canonical(want))
    }

    // The core has no MCP SDK, so the versions of the official Swift SDK are written here.
    @Test func namesVersionsThatTheSDKServes() {
        let sdk = ["2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"]
        #expect(zitadelProtocolVersions.filter { $0 != "2026-07-28" }.allSatisfy(sdk.contains))
    }

    @Test func takesOnlyGETAndHEAD() async throws {
        #expect(await get(try zitadelServerCard(mcpURL, card), "POST").status == 405)
    }

    @Test("needs a %s", arguments: ["name", "version", "description"]) func needsA(_ field: String) {
        var broken = card
        if field == "name" { broken.name = "" }
        if field == "version" { broken.version = "" }
        if field == "description" { broken.description = "" }
        #expect { try zitadelServerCard(mcpURL, broken) } throws: {
            ($0 as? ZitadelAuthError)?.field == "serverCard"
        }
    }

    @Test func listsTheCards() async throws {
        let response = await get(zitadelAiCatalog(["\(mcpURL)/server-card"]))
        let body = try ZitadelJSON.parse(response.body)
        #expect(body["entries"]?[0]?["url"]?.string == "\(mcpURL)/server-card")
    }
}
