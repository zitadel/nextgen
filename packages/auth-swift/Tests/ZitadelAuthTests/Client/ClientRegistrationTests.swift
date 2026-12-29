import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let address = "https://agent.example.com/client.json"
private let info = ZitadelClientInfo(name: "a", redirectURLs: ["https://a.example/cb"])

private func metadata(documents: Bool) throws -> ZitadelServerMetadata {
    let issuer = "https://issuer.example.com"
    return try ZitadelServerMetadata.parse(
        .object(
            ZitadelJSONObject([
                ("issuer", .string(issuer)), ("token_endpoint", .string("\(issuer)/token")),
                ("client_id_metadata_document_supported", .bool(documents)),
            ])), issuer: issuer)
}

@Suite private struct ClientDocument {
    @Test func servesItselfWithALifetime() async throws {
        let handle = try ZitadelClientDocument(url: address, info: info, cacheForSeconds: 600).handler()
        let response = try await handle(ZitadelHttpRequest(url: address))
        #expect(response.headers["cache-control"] == "public, max-age=600")
        let body = try ZitadelJSON.parse(response.body)
        #expect(body["client_id"]?.string == address)
        #expect(body["application_type"]?.string == "web")
        #expect(body["token_endpoint_auth_method"]?.string == "none")
        #expect(try await handle(ZitadelHttpRequest(method: "POST", url: address)).status == 405)
        let other = ZitadelHttpRequest(url: "https://agent.example.com/other")
        #expect(try await handle(other).status == 404)
    }

    @Test func saysNativeForLocalRedirectAddressesOnly() throws {
        let local = ZitadelClientInfo(name: "a", redirectURLs: ["http://127.0.0.1/cb"])
        let document = try ZitadelClientDocument(url: address, info: local)
        #expect(document.json["application_type"]?.string == "native")
    }

    @Test func listsThePublicKeyOfASigner() throws {
        let signer = zitadelFakeSigner()
        let document = try ZitadelClientDocument(url: address, info: info, signer: signer)
        #expect(document.json["token_endpoint_auth_method"]?.string == "private_key_jwt")
        let key = document.json["jwks"]?["keys"]?[0]
        #expect(key?["use"]?.string == "sig")
        #expect(key?["alg"]?.string == (try signer.publicKey().algorithm))
    }

    @Test("applies where the server reads documents") func appliesWhereTheServerReadsDocuments() async throws {
        let document = try ZitadelClientDocument(url: address, info: info)
        #expect(try await document.client(metadata(documents: false)) == nil)
        #expect(try await document.client(metadata(documents: true))?.clientId.value == address)
    }

    @Test("refuses %s", arguments: [
        "https://agent.example.com", "http://agent.example.com/c.json", "https://u@agent.example.com/c.json",
        "https://agent.example.com/c.json#x",
    ])
    func refusesAnAddress(_ bad: String) {
        #expect(throws: ZitadelAuthError.self) { try ZitadelClientDocument(url: bad, info: info) }
    }
}
