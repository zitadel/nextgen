import Testing

@testable import ZitadelAuth

@Test private func jsonReadsAnObjectAndWritesItBack() throws {
    let value = try ZitadelJSON.parse(#"{"a":[1,true,null],"b":"x"}"#)
    #expect(value["b"] == .string("x"))
    #expect(try ZitadelJSON.parse(value.text()) == value)
}

@Test private func jsonReadsScalars() throws {
    #expect(try ZitadelJSON.parse("null") == .null)
    #expect(try ZitadelJSON.parse("1.5") == .number(1.5))
}

@Test private func jsonRefusesADuplicateKey() {
    #expect(throws: (any Error).self) { try ZitadelJSON.parse(#"{"a":1,"a":2}"#) }
}
