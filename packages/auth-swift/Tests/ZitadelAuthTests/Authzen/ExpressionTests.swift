import Testing

@testable import ZitadelAuth

@Test func CELSubset() throws {
    let file = try vectors("coaz")
    let token = try #require(file["token"])
    let params = try #require(file["params"])
    for one in try list(file["expressions"]) {
        let expression = "$" + one["expression"]!.string!
        let found = try ZitadelCelSubset().evaluate(expression, token: token, params: params)
        if one["absent"]?.bool == true {
            #expect(found == nil, "\(expression)")
        } else {
            #expect(canonical(found) == canonical(one["value"]), "\(expression)")
        }
    }
    for one in try list(file["refused"]) {
        let expression = "$" + one.string!
        #expect(throws: (any Error).self, "\(expression)") {
            _ = try ZitadelCelSubset().evaluate(expression, token: token, params: params)
        }
    }
}
