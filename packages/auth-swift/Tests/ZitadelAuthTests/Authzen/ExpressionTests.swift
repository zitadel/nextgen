import Testing

@testable import ZitadelAuth

@Test private func CELSubset() async throws {
    let file = try vectors("coaz")
    let token = try #require(file["token"])
    let params = try #require(file["params"])
    try await each("coaz", "expressions") { one in
        let expression = "$" + one["expression"]!.string!
        let found = try ZitadelCelSubset().evaluate(expression, token: token, params: params)
        if one["absent"]?.bool == true {
            #expect(found == nil, "\(expression)")
        } else {
            #expect(canonical(found) == canonical(one["value"]), "\(expression)")
        }
    }
    try await each("coaz", "refused") { one in
        let expression = "$" + one.string!
        #expect(throws: (any Error).self, "\(expression)") {
            _ = try ZitadelCelSubset().evaluate(expression, token: token, params: params)
        }
    }
}
