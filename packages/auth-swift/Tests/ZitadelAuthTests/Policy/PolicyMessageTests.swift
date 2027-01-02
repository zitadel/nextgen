import Foundation
import Testing

@testable import ZitadelAuth

@Suite private struct ParseAgreesWithTheServer {
    @Test("refuses %s", arguments: [
        #"{"a":1,"a":2}"#,
        #"{"method":"x","Method":"y"}"#,
        #"{"params":{"NAME":"x"}}"#,
        #"{"params":{"arguments":{"Name":"a","name":"b"}}}"#,
        #"{"params":{"arguments":{"\u017fize":1}}}"#,
        #"{"params":{"Arguments":{}}}"#,
        String(repeating: "[", count: 65) + String(repeating: "]", count: 65),
        "{",
    ])
    func refuses(_ text: String) {
        #expect(throws: (any Error).self) { try zitadelParseStrict(text) }
    }
}

@Suite private struct Parse {
    @Test func keepsTheCaseOfToolArguments() throws {
        let body =
            #"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"team_id":"a","Name":"data"}}}"#
        #expect(canonical(try zitadelParseStrict(body)) == canonical(try ZitadelJSON.parse(body)))
    }

    @Test("refuses %j", arguments: [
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

    @Test("refuses the argument number %s", arguments: [
        "9007199254740993", "9007199254740993.0", "1.00000000000000001", "1e-400", "1.5e-9223372036854775808",
    ])
    func refusesTheArgumentNumber(_ number: String) {
        #expect(throws: (any Error).self) {
            try zitadelParseStrict(#"{"params":{"arguments":{"n":\#(number)}}}"#)
        }
    }

    @Test("refuses the fraction that loses digits %s", arguments: [
        "1.0000000000000001", "0.1000000000000000000001", "1.5000000000000001e0",
    ])
    func refusesTheFractionThatLosesDigits(_ number: String) {
        #expect(throws: (any Error).self) {
            try zitadelParseStrict(#"{"params":{"arguments":{"n":\#(number)}}}"#)
        }
    }

    @Test func refusesANumberThatLosesDigitsOutsideTheArguments() {
        #expect(throws: (any Error).self) { try zitadelParseStrict(#"{"params":{"_meta":{"id":9007199254740993}}}"#) }
    }

    @Test func refusesATaskIdThatIsANumber() {
        #expect(throws: (any Error).self) {
            try zitadelParseStrict(#"{"method":"tasks/get","params":{"taskId":1}}"#)
        }
    }

    @Test func keepsExactArgumentNumbers() throws {
        let body = #"{"params":{"arguments":{"n":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}"#
        #expect(canonical(try zitadelParseStrict(body)) == canonical(try ZitadelJSON.parse(body)))
    }

    @Test func refusesAStringThatNeverEnds() {
        let started = Date()
        #expect(throws: (any Error).self) {
            try zitadelParseStrict("\"" + String(repeating: "\\\"", count: 100_000))
        }
        #expect(Date().timeIntervalSince(started) < 1)
    }
}
