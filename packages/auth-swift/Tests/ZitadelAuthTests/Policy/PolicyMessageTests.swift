import Foundation
import Testing

@testable import ZitadelAuth

@Test(arguments: [
    #"{"a":1,"a":2}"#,
    #"{"method":"x","Method":"y"}"#,
    #"{"params":{"NAME":"x"}}"#,
    #"{"params":{"arguments":{"Name":"a","name":"b"}}}"#,
    #"{"params":{"arguments":{"\u017fize":1}}}"#,
    #"{"params":{"Arguments":{}}}"#,
    String(repeating: "[", count: 65) + String(repeating: "]", count: 65),
    "{",
])
private func ParseAgreesWithTheServer(_ text: String) {
    #expect(throws: (any Error).self) { try zitadelParseStrict(text) }
}

@Suite private struct Parse {
    @Test func keepsTheCaseOfToolArguments() throws {
        let body =
            #"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}"#
        #expect(canonical(try zitadelParseStrict(body)) == canonical(try ZitadelJSON.parse(body)))
    }

    @Test(arguments: [
        #"[{"method":"ping"}]"#,
        #"{"method":"ping","method":"tools/call"}"#,
        #"{"method":"ping","Method":"tools/call"}"#,
        #"{"Method":"tools/call"}"#,
        #"{"method":"tools/call","params":{"Name":"x"}}"#,
        #"{"method":"tools/call","params":{"name":"a","arguments":{"t":1,"t":2}}}"#,
        #"{"method":1}"#,
        #"{"method":"ping"} {}"#,
        "",
    ])
    func refuses(_ bad: String) {
        #expect(throws: (any Error).self) { try zitadelParseStrict(bad) }
    }

    @Test func refusesAStringThatNeverEnds() {
        let started = Date()
        #expect(throws: (any Error).self) {
            try zitadelParseStrict("\"" + String(repeating: "\\\"", count: 100_000))
        }
        #expect(Date().timeIntervalSince(started) < 1)
    }
}
