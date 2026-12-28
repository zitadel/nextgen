import Testing

@testable import ZitadelAuth

private let token: ZitadelJSON = ["sub": "u"]
private let params: ZitadelJSON = ["arguments": ["id": "7", "list": [1]]]

private let evaluation = ZitadelCoazEvaluation(
    action: "refund", resource: ZitadelCoazResource(type: "invoice", id: "$params.arguments.id"),
    context: ZitadelJSONObject([("agent", "$token.?client_id")]))

private func run(_ expression: String) throws -> ZitadelJSON? {
    try ZitadelCelSubset().evaluate(expression, token: token, params: params)
}

@Suite private struct CELSubset {
    @Test(arguments: [("$token.sub", "u"), ("$params.arguments.id", "7"), ("literal", "literal"), ("$$x", "$x")])
    func fills(_ expression: String, _ value: String) throws {
        #expect(try run(expression) == .string(value))
    }

    @Test func leavesAMissingOptionalKeyOut() throws {
        #expect(try run("$token.?client_id") == nil)
    }

    @Test(arguments: [
        "$token.missing", "$token.constructor", "$other.x", "$token.sub + 'x'", "$params.arguments.list[0]",
    ])
    func refuses(_ expression: String) {
        let error = #expect(throws: ZitadelAuthError.self) { _ = try run(expression) }
        #expect(error?.field == "expression")
    }

    @Test func buildsTheMetaKeyAndFillsTheQuestion() throws {
        let meta = try ZitadelPolicyMeta.create(ZitadelPolicy(coaz: [evaluation]))
        #expect(meta[zitadelCoazKey] != nil)
        let filled = try zitadelFillCoaz(evaluation, token: token, params: params)
        #expect(filled.subject == ZitadelEntity(type: "identity", id: "u"))
        #expect(filled.action == "refund")
        #expect(filled.resource == ZitadelEntity(type: "invoice", id: "7"))
        #expect(filled.context.keys.isEmpty)
    }

    @Test(arguments: [
        ZitadelCoazEvaluation(
            subject: ZitadelCoazResource(type: "identity", id: "someone"), action: "refund",
            resource: evaluation.resource),
        ZitadelCoazEvaluation(action: "refund", resource: ZitadelCoazResource(type: "x", id: "$a.b")),
    ])
    func refusesTheMapping(_ changed: ZitadelCoazEvaluation) {
        let error = #expect(throws: ZitadelAuthError.self) {
            _ = try ZitadelPolicyMeta.create(ZitadelPolicy(coaz: [changed]))
        }
        #expect(error?.field == "coaz")
    }

    @Test func refusesAMappingThatRepeatsOverAList() {
        let mapping: ZitadelJSON = [
            "evaluation": ["action": ["name": "a"], "resource": ["type": "t", "id": "1"], "for_each": "x"]
        ]
        let error = #expect(throws: ZitadelAuthError.self) { _ = try zitadelCoazQuestions(mapping) }
        #expect(error?.field == "coaz")
    }

    @Test(arguments: cases("coaz", "expressions"))
    func fillsTheSharedExpression(_ one: Vector) throws {
        let file = try vectors("coaz")
        let found = try ZitadelCelSubset().evaluate(
            "$" + (one["expression"]?.string ?? ""), token: try #require(file["token"]),
            params: try #require(file["params"]))
        if one["absent"]?.bool == true {
            #expect(found == nil)
        } else {
            #expect(canonical(found) == canonical(one["value"]))
        }
        try one.ran()
    }

    @Test(arguments: cases("coaz", "refused"))
    func refusesTheSharedExpression(_ one: Vector) throws {
        let file = try vectors("coaz")
        let token = try #require(file["token"])
        let params = try #require(file["params"])
        #expect(throws: (any Error).self) {
            _ = try ZitadelCelSubset().evaluate("$" + (one.value.string ?? ""), token: token, params: params)
        }
        try one.ran()
    }

    @Test func refusesASubjectInsideOneOfTheEvaluations() {
        let mapping: ZitadelJSON = [
            "evaluations": [["subject": ["type": "group", "id": "$token.sub"]]], "action": ["name": "a"],
            "resource": ["type": "t", "id": "1"],
        ]
        let error = #expect(throws: ZitadelAuthError.self) { _ = try zitadelCoazQuestions(mapping) }
        #expect(error?.field == "coaz")
    }
}
