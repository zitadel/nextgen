import Foundation
import Testing

@testable import ZitadelAuth

@Suite private struct PinnedTransport {
    @Test func connectsToThePinnedAddressWithTheNameOfTheURL() async throws {
        let server = try OneAnswer("HTTP/1.1 200 OK\r\ncontent-length: 2\r\nset-cookie: a=1\r\n\r\nok")
        let answer = try await ZitadelURLSessionClient().send(pinned(server))
        #expect(answer.status == 200)
        #expect(answer.body == Data("ok".utf8))
        #expect(answer.headers.values("set-cookie") == ["a=1"])
        #expect(server.request().contains("Host: mcp.invalid:\(server.port)\r\n"))
    }

    @Test func followsNoRedirect() async throws {
        let server = try OneAnswer("HTTP/1.1 302 Found\r\nlocation: http://127.0.0.1:1/\r\ncontent-length: 0\r\n\r\n")
        #expect(try await ZitadelURLSessionClient().send(pinned(server)).status == 302)
    }

    @Test func givesNoBodyWhereThereIsNone() async throws {
        let server = try OneAnswer("HTTP/1.1 204 No Content\r\ncontent-length: 0\r\n\r\n")
        #expect(try await ZitadelURLSessionClient().send(pinned(server)).body.isEmpty)
    }

    @Test func refusesAnAnswerThatIsTooLarge() async throws {
        let server = try OneAnswer(
            "HTTP/1.1 200 OK\r\ncontent-length: 100\r\n\r\n" + String(repeating: "x", count: 100))
        await #expect(throws: (any Error).self) {
            _ = try await ZitadelURLSessionClient(maxBytes: 50).send(pinned(server))
        }
    }
}
