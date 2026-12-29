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

private let mappingChanges: [ZitadelCoazEvaluation] = [
    ZitadelCoazEvaluation(
        subject: ZitadelCoazResource(type: "identity", id: "someone"), action: "refund", resource: evaluation.resource),
    ZitadelCoazEvaluation(action: "refund", resource: ZitadelCoazResource(type: "x", id: "$a.b")),
]

private let coazToken: ZitadelJSON = ["sub": "ada", "aud": ["x"]]
private let coazParams: ZitadelJSON = ["name": "refund", "arguments": ["invoiceId": "7", "amount": 2]]

private let coazExpressionCases: [Vector] = [
    Vector(id: "token.sub", value: ["expression": "token.sub", "value": "ada"]),
    Vector(id: "params.arguments.invoiceId", value: ["expression": "params.arguments.invoiceId", "value": "7"]),
    Vector(id: "params.arguments.amount", value: ["expression": "params.arguments.amount", "value": 2]),
    Vector(id: "params.name", value: ["expression": "params.name", "value": "refund"]),
    Vector(id: "'text'", value: ["expression": "'text'", "value": "text"]),
    Vector(id: "12", value: ["expression": "12", "value": 12]),
    Vector(id: "true", value: ["expression": "true", "value": true]),
    Vector(id: "token.?client_id", value: ["expression": "token.?client_id", "absent": true]),
]

private let coazRefusedCases: [Vector] = [
    Vector(id: "token.client_id", value: "token.client_id"),
    Vector(id: "size(token.sub)", value: "size(token.sub)"),
    Vector(id: "token.sub + 'a'", value: "token.sub + 'a'"),
    Vector(id: "other.x", value: "other.x"),
    Vector(id: "token", value: "token"),
    Vector(id: "params.arguments.invoiceId.more", value: "params.arguments.invoiceId.more"),
]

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

    @Test(arguments: mappingChanges) func refusesTheMapping(_ changed: ZitadelCoazEvaluation) {
        let error = #expect(throws: ZitadelAuthError.self) {
            _ = try ZitadelPolicyMeta.create(ZitadelPolicy(coaz: [changed]))
        }
        #expect(error?.field == "coaz")
    }

    @Test func refusesTheMappingThatRepeatsOverAList() {
        let mapping: ZitadelJSON = [
            "evaluation": ["action": ["name": "a"], "resource": ["type": "t", "id": "1"], "for_each": "x"]
        ]
        let error = #expect(throws: ZitadelAuthError.self) { _ = try zitadelCoazQuestions(mapping) }
        #expect(error?.field == "coaz")
    }

    @Test(arguments: coazExpressionCases)
    func fillsTheSharedExpression(_ one: Vector) throws {
        let found = try ZitadelCelSubset().evaluate(
            "$" + (one["expression"]?.string ?? ""), token: coazToken, params: coazParams)
        if one["absent"]?.bool == true {
            #expect(found == nil)
        } else {
            #expect(canonical(found) == canonical(one["value"]))
        }
    }

    @Test(arguments: coazRefusedCases)
    func refusesTheSharedExpression(_ one: Vector) throws {
        #expect(throws: (any Error).self) {
            _ = try ZitadelCelSubset().evaluate("$" + (one.value.string ?? ""), token: coazToken, params: coazParams)
        }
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
