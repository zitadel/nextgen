import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let refundEntry: FixtureServer.Entry = {
    func one(_ action: String) -> ZitadelCoazEvaluation {
        ZitadelCoazEvaluation(
            action: action, resource: ZitadelCoazResource(type: "invoice", id: "$params.arguments.team_id"),
            context: ZitadelJSONObject([("by", ["agent": "$token.?missing", "sub": "$token.sub"])]))
    }
    let made = try? ZitadelPolicyMeta.create(ZitadelPolicy(coaz: [one("refund"), one("audit")]))
    return FixtureServer.Entry(name: "refund", meta: .object(made ?? ZitadelJSONObject()))
}()

private func decided(_ pdp: Pdp) throws -> McpApp {
    var server = FixtureServer()
    server.tools = [
        entry("plain"), refundEntry,
        FixtureServer.Entry(name: "policy", meta: ["net.openid.authzen/coaz-mcp": [:]]),
    ]
    return try McpApp(server) { options, _ in options.decider = pdp }
}

private func hard(_ pdp: Pdp, _ change: (inout ZitadelMcpEndpointOptions) -> Void = { _ in }) throws -> McpApp {
    try McpApp { options, _ in
        options.decider = pdp
        change(&options)
    }
}

private func errorOf(_ response: ZitadelHttpResponse) throws -> ZitadelJSON? {
    try ZitadelJSON.parse(response.body)["error"]
}

@Suite private struct Coaz {
    @Test func asksTheDeclaredMappingOfAToolFilledFromTheCall() async throws {
        let pdp = Pdp()
        #expect(try await decided(pdp).call("refund", [:], ["team_id": "i1"]).status == 200)
        let questions = try #require(pdp.batches.first)
        #expect(questions.map(\.action) == ["refund", "audit"])
        #expect(questions.map(\.resource.id) == ["i1", "i1"])
        let want: ZitadelJSON = ["by": ["sub": .string(questions[0].subject.id)]]
        #expect(canonical(.object(questions[0].context)) == canonical(want))
    }

    @Test(arguments: [
        ("tools/call", "plain", "tool", "plain"),
        ("tools/list", "", "mcp_server", ""),
        ("prompts/get", "$token.sub", "prompt", "$token.sub"),
    ])
    func asksTheDefaultQuestionOf(_ method: String, _ name: String, _ type: String, _ id: String) async throws {
        let pdp = Pdp()
        _ = try await decided(pdp).request(method, name.isEmpty ? [:] : ["name": .string(name)], [:])
        // There is no such prompt, so the rule check refuses it first.
        guard method != "prompts/get" else {
            #expect(pdp.asked.isEmpty)
            return
        }
        let question = try #require(pdp.asked.first)
        #expect(question.action == method)
        #expect(question.resource.type == type)
        if !id.isEmpty { #expect(question.resource.id == id) }
    }

    @Test(arguments: [false, true])
    func answersWith(_ down: Bool) async throws {
        struct Down: Error {}
        let pdp = Pdp { _, questions in
            if down { throw Down() }
            return questions.map { _ in ZitadelAnswer(allowed: false) }
        }
        let response = try await decided(pdp).call("plain", [:])
        let want: ZitadelJSON = [
            "code": ZitadelJSON(down ? -32603 : -32001), "message": "permission_missing",
        ]
        #expect(canonical(try errorOf(response)) == canonical(want))
    }

    @Test func answersAMappingThatCannotBeFilledWith32602() async throws {
        let pdp = Pdp()
        let response = try await decided(pdp).call("refund", [:], [:])
        #expect(try errorOf(response)?["code"]?.int == -32602)
        #expect(pdp.asked.isEmpty)
    }

    @Test func refusesAMethodThatTheBindingDoesNotNameAndSkipsPings() async throws {
        let pdp = Pdp()
        let app = try decided(pdp)
        #expect(try errorOf(try await app.request("other/thing", [:], [:]))?["code"]?.int == -32001)
        _ = try await app.request("ping", [:], [:])
        _ = try await app.request("tools/list")
        #expect(pdp.asked.isEmpty)
    }

    @Test func refusesAMalformedMapping() async throws {
        #expect(try await decided(Pdp()).call("policy", [:]).status == 500)
    }

    @Test func asksAboutTheURIThatTheSDKServes() async throws {
        let pdp = Pdp()
        _ = try await hard(pdp).request("resources/read", ["uri": "https://files.example/a b"], [:])
        #expect(pdp.asked.map(\.resource.id) == ["https://files.example/a%20b"])
    }

    @Test func asksAboutBothFormsOfASubscribedURI() async throws {
        let pdp = Pdp()
        _ = try await hard(pdp).request("resources/subscribe", ["uri": "https://files.example/a b"], [:])
        #expect(pdp.asked.map(\.resource.id) == ["https://files.example/a b", "https://files.example/a%20b"])
    }

    @Test func declaresAMappingWithTheCallerAsTheSubject() throws {
        let made = try ZitadelPolicyMeta.coaz("read", "doc", "1")
        #expect(made[zitadelCoazKey]?["evaluation"]?["subject"]?["id"]?.string == "$token.sub")
    }

    @Test func refusesAMappingThatHasNoResource() {
        #expect(throws: ZitadelAuthError.self) {
            try zitadelCoazQuestions(["evaluation": ["action": ["name": "read"]]])
        }
    }
}

@Suite private struct ANumericIdIsAuthorizedOnlyAsTheHandlerReadsIt {
    private func call(_ id: String, _ pdp: Pdp) async throws {
        _ = try await decided(pdp).call("refund", [:], ["team_id": .number(Double(id) ?? 0)])
    }

    @Test(arguments: ["42", "-7", "9007199254740991"])
    func authorizesTheWholeNumber(_ id: String) async throws {
        let pdp = Pdp()
        try await call(id, pdp)
        #expect(try #require(pdp.batches.first).first?.resource.id == id)
    }

    @Test(arguments: ["1.5", "1e-7", "9007199254740992", "1e21", "1e30"])
    func refusesTheNumber(_ id: String) async throws {
        let pdp = Pdp()
        try await call(id, pdp)
        #expect(pdp.batches.isEmpty)
    }
}

@Suite private struct AnonymousCallersDoNotSkipThePolicy {
    @Test func needsATokenForAMappedToolWhenADecisionPointDecides() async throws {
        #expect(try await hard(Pdp(allowed: false)).call("pubmapped").status == 401)
    }

    @Test(arguments: [
        ("tools/list", "name", ["plain", "pub"]),
        ("prompts/list", "name", []),
        // The template of the admins matches the only resource.
        ("resources/list", "uri", []),
        ("resources/templates/list", "uriTemplate", ["https://files.example/{+path}", "note://{+rest}"]),
    ])
    func answersWithoutATokenNextToADecisionPoint(_ method: String, _ key: String, _ expected: [String])
        async throws
    {
        let pdp = Pdp(allowed: false)
        #expect(try listed(try await hard(pdp).request(method), key) == expected)
        #expect(pdp.asked.isEmpty)
    }

    @Test func listsToACallerWithoutATokenAlsoWhatIsVisibleToEveryone() async throws {
        let app = try hard(Pdp(allowed: false)) { $0.visibleToEveryone = true }
        #expect(
            try listed(try await app.request("tools/list")) == [
                "admin", "machine", "mapped", "owner_team", "plain", "pub", "pubmapped", "scoped",
            ])
    }

    @Test func needsATokenForAListWhenAnonymousListingIsOffNextToADecisionPoint() async throws {
        let app = try hard(Pdp()) { $0.anonymousListing = false }
        #expect(try await app.request("tools/list").status == 401)
    }

    @Test func letsAPublicToolWithoutAMappingStayOpenNextToADecisionPoint() async throws {
        let response = try await hard(Pdp(allowed: false)).call("pub")
        #expect(response.text.contains("pub by nobody"))
    }
}

private func subscriptions(_ count: Int) -> ZitadelJSON {
    [
        "notifications": [
            "resourceSubscriptions": .array((0..<count).map { .string("todo://\($0)") })
        ]
    ]
}

@Suite private struct SubscriptionsFollowTheMappings {
    @Test func takes19SubscriptionsWithTheNotificationsAndTheMappingInTheQuestions() async throws {
        let pdp = Pdp()
        let params = subscriptions(19)
        _ = try await hard(pdp).request("subscriptions/listen", params, [:])
        let asked = pdp.asked
        #expect(asked.map(\.action) == ["subscriptions/listen"] + Array(repeating: "watch", count: 19))
        #expect(canonical(asked.first?.context["notifications"]) == canonical(params["notifications"]))
        #expect(asked.dropFirst().allSatisfy { $0.context["notifications"] == nil })
    }

    @Test func refuses20SubscriptionsOfOneCallAndAsksNothing() async throws {
        let pdp = Pdp()
        let response = try await hard(pdp).request("subscriptions/listen", subscriptions(20), [:])
        #expect(response.status == 400)
        #expect(pdp.asked.isEmpty)
    }
}

private let coazToken: ZitadelJSON = ["sub": "ada", "aud": ["x"]]
private let coazParams: ZitadelJSON = ["name": "refund", "arguments": ["invoiceId": "7", "amount": 2]]

private func evaluated(_ expression: String) throws -> ZitadelJSON? {
    try ZitadelCelSubset().evaluate("$\(expression)", token: coazToken, params: coazParams)
}

@Suite private struct CoazVectors {
    @Test func fillsTheSharedExpressions() async throws {
        let cases: [Vector] = [
            Vector(id: "token.sub", value: ["expression": "token.sub", "value": "ada"]),
            Vector(
                id: "params.arguments.invoiceId", value: ["expression": "params.arguments.invoiceId", "value": "7"]),
            Vector(id: "params.arguments.amount", value: ["expression": "params.arguments.amount", "value": 2]),
            Vector(id: "params.name", value: ["expression": "params.name", "value": "refund"]),
            Vector(id: "'text'", value: ["expression": "'text'", "value": "text"]),
            Vector(id: "12", value: ["expression": "12", "value": 12]),
            Vector(id: "true", value: ["expression": "true", "value": true]),
            Vector(id: "token.?client_id", value: ["expression": "token.?client_id", "absent": true]),
        ]
        for one in cases {
            let expression = try #require(one["expression"]?.string)
            let found = try evaluated(expression)
            let absent = one["absent"]?.bool == true
            #expect((found == nil) == absent, "\(expression)")
            if !absent { #expect(canonical(found) == canonical(one["value"]), "\(expression)") }
        }
    }

    @Test func refuses() async throws {
        let refused = [
            "token.client_id", "size(token.sub)", "token.sub + 'a'", "other.x", "token",
            "params.arguments.invoiceId.more",
        ]
        for expression in refused {
            #expect(throws: (any Error).self, "\(expression)") { try evaluated(expression) }
        }
    }
}

@Test private func asksTheDecisionPointAsTheSharedMappingSays() async throws {
    let mapping: ZitadelJSON = [
        "net.openid.authzen/coaz-mcp": [
            "evaluation": [
                "subject": ["type": "identity", "id": "$token.sub"],
                "action": ["name": "can_refund"],
                "resource": ["type": "invoice", "id": "$params.arguments.invoiceId"],
                "context": [
                    "agent": "$token.?nothing",
                    "amount": "$params.arguments.amount",
                    "literal": "$$5",
                ],
            ]
        ]
    ]
    let want: ZitadelJSON = [
        "subject": ["type": "identity", "id": "ada"],
        "action": ["name": "can_refund"],
        "resource": ["type": "invoice", "id": "7"],
        "context": ["amount": 2, "literal": "$5"],
    ]
    let pdp = Pdp()
    let server = FixtureServer(tools: [.init(name: "refund", meta: mapping)])
    let app = try McpApp(server) { options, _ in options.decider = pdp }
    let response = try await app.request("tools/call", coazParams, ["sub": "ada"])
    #expect(response.status == 200)
    #expect(pdp.asked.count == 1)
    let got = try #require(pdp.asked.first)
    #expect(got.subject.id == want["subject"]?["id"]?.string)
    #expect(got.subject.type == want["subject"]?["type"]?.string)
    #expect(got.action == want["action"]?["name"]?.string)
    #expect(got.resource.id == want["resource"]?["id"]?.string)
    #expect(got.resource.type == want["resource"]?["type"]?.string)
    #expect(canonical(.object(got.context)) == canonical(want["context"]))
}
