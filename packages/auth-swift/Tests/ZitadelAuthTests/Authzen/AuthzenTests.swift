import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let endpoint = "https://pdp.example/v1/one"

private func entity(_ type: String, _ id: String) -> ZitadelEntity { ZitadelEntity(type: type, id: id) }

private let question = ZitadelEvaluation(
    subject: entity("identity", "u:1"), action: "read", resource: entity("doc", "1"))
private let two = [
    question, ZitadelEvaluation(subject: question.subject, action: "write", resource: question.resource),
]

private func asked() throws -> ZitadelQuestion {
    let claims = ZitadelJSONObject([("sub", "ada"), ("sid", "s")])
    return ZitadelQuestion(
        principal: try ZitadelV4Dialect().principal(claims, token: nil),
        subject: .action(try ZitadelAction("read")), object: try ZitadelObjectRef("doc", "1"))
}

private final class Log: @unchecked Sendable {
    private let lock = NSLock()
    private var seen: [ZitadelHttpRequest] = []
    var requests: [ZitadelHttpRequest] { lock.withLock { seen } }
    func add(_ request: ZitadelHttpRequest) { lock.withLock { seen.append(request) } }
    var body: ZitadelJSON? { requests.first.flatMap { try? ZitadelJSON.parse($0.body) } }
}

private func text(_ value: String, status: Int = 200) -> ZitadelHttpResponse {
    ZitadelHttpResponse(status: status, body: Data(value.utf8))
}

private func decisions(_ values: Bool...) -> String {
    "{\"evaluations\":[\(values.map { "{\"decision\":\($0)}" }.joined(separator: ","))]}"
}

private func setup(
    _ answer: @escaping @Sendable (ZitadelHttpRequest, Int) -> ZitadelHttpResponse, maxEvaluations: Int = 20,
    idEncoding: ZitadelIdEncoding = .none, tokenSource: (any ZitadelTokenSource)? = nil
) throws -> (ZitadelAuthZenDecider, Log) {
    let log = Log()
    let http = ZitadelClosureHttpClient { request in
        log.add(request)
        return answer(request, log.requests.count)
    }
    let decider = try ZitadelAuthZenDecider(
        ZitadelAuthZenSource(issuer: "https://a.example", services: ZitadelServices(http: http)),
        ZitadelAuthZenConfig(
            endpoint: "https://pdp.example", tokenSource: tokenSource, maxEvaluations: maxEvaluations,
            idEncoding: idEncoding))
    return (decider, log)
}

private func setup(
    _ answer: String, maxEvaluations: Int = 20, idEncoding: ZitadelIdEncoding = .none
) throws -> (ZitadelAuthZenDecider, Log) {
    try setup({ _, _ in text(answer) }, maxEvaluations: maxEvaluations, idEncoding: idEncoding)
}

private func discovery(_ issuer: String, _ document: String) throws -> (ZitadelAuthZenDecider, Log) {
    let log = Log()
    let http = ZitadelClosureHttpClient { request in
        log.add(request)
        return text(request.url.contains("authzen-configuration") ? document : #"{"decision":true}"#)
    }
    let decider = try ZitadelAuthZenDecider(
        ZitadelAuthZenSource(issuer: issuer, services: ZitadelServices(http: http)))
    return (decider, log)
}

private func code(_ work: () async throws -> Void) async -> String? {
    await errorCode { try await work() }
}

private func allowed(_ answers: [ZitadelAnswer]) -> [Bool] { answers.map(\.allowed) }

private let longerAnswers = [decisions(true, true, false), decisions(true, true, true)]

private let failingAnswers: [(String, Int)] = [
    ("{}", 500), ("", 302), (#"{"decision":true}"#, 201), ("{}", 200), (#"{"decision":"true"}"#, 200),
    ("yes", 200),
]

private let discoveryCases: [(String, String)] = [
    ("https://a.example", "https://a.example/.well-known/authzen-configuration"),
    ("https://a.example/", "https://a.example/.well-known/authzen-configuration"),
    ("https://a.example/tenant1", "https://a.example/.well-known/authzen-configuration/tenant1"),
    ("https://a.example/tenant1/", "https://a.example/.well-known/authzen-configuration/tenant1"),
]

private let metadataDocuments: [String] = [
    "{\"policy_decision_point\":\"https://other.example\",\"access_evaluation_endpoint\":\"\(endpoint)\"}",
    #"{"policy_decision_point":"https://a.example"}"#,
    #"{"policy_decision_point":"https://a.example","access_evaluation_endpoint":"http://pdp.example"}"#,
]

private let longAnswers: [String] = [
    #"{"decision":true}{"decision":false}"#,
    "{\"decision\":true,\"context\":\"\(String(repeating: "a", count: 2 << 20))\"}",
    "{\"decision\":true}\(String(repeating: " ", count: 2 << 20))x",
]

@Suite private struct Evaluate {
    @Test func asksOneQuestionAndReadsTheDecision() async throws {
        let (decider, log) = try setup(#"{"decision":true}"#)
        #expect(allowed(try await decider.evaluate([question])) == [true])
        #expect(log.requests.first?.url == "https://pdp.example/access/v1/evaluation")
    }

    @Test func asksSeveralQuestionsInOneCall() async throws {
        let (decider, log) = try setup(decisions(true, false))
        #expect(allowed(try await decider.evaluate(two)) == [true, false])
        #expect(log.requests.first?.url == "https://pdp.example/access/v1/evaluations")
    }

    @Test func encodesIDsForOpenFGA() async throws {
        let (decider, log) = try setup(#"{"decision":false}"#, idEncoding: .openfga)
        // U+FEFF is encoded and U+0085 is not, as in the other libraries.
        _ = try await decider.evaluate([
            ZitadelEvaluation(
                subject: entity("identity", "a b\u{FEFF}c\u{85}d"), action: "read", resource: entity("list", "1"))
        ])
        #expect(log.body?["subject"]?["id"]?.string == "a%20b%EF%BB%BFc\u{85}d")
        let (other, seen) = try setup(#"{"decision":false}"#, idEncoding: .openfga)
        _ = try await other.evaluate([question])
        #expect(seen.body?["subject"]?["id"]?.string == "u%3A1")
    }

    @Test func asksOneByOneWhereTheServerHasNoPluralAddress() async throws {
        let (decider, log) = try setup({ _, call in
            call == 1 ? text("", status: 404) : text(#"{"decision":true}"#)
        })
        #expect(allowed(try await decider.evaluate(two)) == [true, true])
        #expect(log.requests.count == 3)
    }

    // OpenFGA answers only the questions up to the first no.
    @Test func readsAYesAndThenANoAsARefusalOfTheRest() async throws {
        let (decider, _) = try setup(decisions(true, false))
        #expect(allowed(try await decider.evaluate(two + [question])) == [true, false, false])
    }
}

@Suite private struct EvaluateFailsClosed {
    @Test func failsOnAnythingButABooleanDecision() async throws {
        let (decider, _) = try setup(#"{"evaluations":[{"decision":"true"},{"decision":true}]}"#)
        #expect(await code { _ = try await decider.evaluate([question, question]) } == "server_unavailable")
    }

    @Test(arguments: [#"{"evaluations":[]}"#, #""x""#])
    func failsOnTheAnswer(_ answer: String) async throws {
        let (decider, _) = try setup(answer)
        await #expect(throws: ZitadelAuthError.self) { _ = try await decider.evaluate([question, question]) }
    }

    @Test func limitsTheNumberOfQuestionsAndRequiresHttps() async throws {
        let (decider, _) = try setup("{}", maxEvaluations: 1)
        #expect(await code { _ = try await decider.evaluate([question, question]) } == "config_invalid")
        let error = #expect(throws: ZitadelAuthError.self) {
            _ = try ZitadelAuthZenDecider(
                ZitadelAuthZenSource(issuer: "https://a.example"),
                ZitadelAuthZenConfig(endpoint: "http://pdp.example"))
        }
        #expect(error?.field == "endpoint")
    }

    @Test(arguments: longerAnswers) func refusesTheLongerAnswer(_ answer: String) async throws {
        let (decider, _) = try setup(answer)
        #expect(await code { _ = try await decider.evaluate([question, question]) } == "server_unavailable")
    }

    @Test(arguments: failingAnswers) func failsClosedFor(_ body: String, _ status: Int) async throws {
        let (decider, _) = try setup({ _, _ in text(body, status: status) })
        await #expect(throws: ZitadelAuthError.self) { _ = try await decider.evaluate([question]) }
    }
}

@Suite private struct DecideAsksForEveryAnswerAndFindsTheDecisionPoint {
    @Test func takesAShortAnswerThatEndsWithANoOnlyForMCPCalls() async throws {
        let (decider, log) = try setup(decisions(false))
        #expect(allowed(try await decider.evaluate(two)) == [false, false])
        #expect(log.body?["options"]?["evaluations_semantic"]?.string == "deny_on_first_deny")
    }

    @Test func asksForEveryAnswerOfADecision() async throws {
        let (decider, log) = try setup(decisions(true, false))
        #expect(allowed(try await decider.decide([try asked(), try asked()])) == [true, false])
        #expect(log.body?["options"]?["evaluations_semantic"]?.string == "execute_all")
    }

    @Test func refusesAShortAnswerToADecision() async throws {
        let (decider, _) = try setup(decisions(false))
        await #expect(throws: ZitadelAuthError.self) {
            _ = try await decider.decide([try asked(), try asked()])
        }
    }

    @Test func refusesADecisionWithoutAnObject() async throws {
        let (decider, _) = try setup(#"{"decision":true}"#)
        var bare = try asked()
        bare.object = nil
        #expect(await code { _ = try await decider.decide([bare]) } == "config_invalid")
    }

    @Test func failsWithoutADecisionPoint() async throws {
        let (decider, _) = try discovery("https://a.example", "{}")
        await #expect(throws: ZitadelAuthError.self) { _ = try await decider.evaluate([question]) }
    }
}

@Suite private struct DiscoveryOfTheDecisionPoint {
    @Test(arguments: discoveryCases) func findsTheEndpointsOf(_ issuer: String, _ address: String) async throws {
        let (decider, log) = try discovery(
            issuer, "{\"policy_decision_point\":\"\(issuer)\",\"access_evaluation_endpoint\":\"\(endpoint)\"}")
        #expect(log.requests.isEmpty)
        _ = try await decider.evaluate([question])
        _ = try await decider.evaluate([question, question])
        // The document is read once. Without a plural endpoint, each question goes alone.
        #expect(log.requests.map(\.url) == [address, endpoint, endpoint, endpoint])
    }

    @Test(arguments: metadataDocuments) func refusesTheMetadata(_ document: String) async throws {
        let (decider, log) = try discovery("https://a.example", document)
        #expect(await code { _ = try await decider.evaluate([question]) } == "config_invalid")
        #expect(log.requests.count == 1)
    }

    @Test(arguments: ["http://localhost:x@evil.example.com", "https://a@pdp.example"])
    func refusesTheEndpoint(_ address: String) {
        let error = #expect(throws: ZitadelAuthError.self) {
            _ = try ZitadelAuthZenDecider(
                ZitadelAuthZenSource(issuer: "https://a.example"), ZitadelAuthZenConfig(endpoint: address))
        }
        #expect(error?.field == "endpoint")
    }
}

@Suite private struct AnAnswerThatIsTooLongIsNoAnswer {
    @Test(arguments: longAnswers) func refusesAnAnswerThatIs(_ answer: String) async throws {
        let (decider, _) = try setup(answer)
        #expect(await code { _ = try await decider.evaluate([question]) } == "server_unavailable")
    }
}

@Suite private struct EvaluateAllAsksForEveryAnswer {
    @Test func asksForEveryAnswer() async throws {
        let (decider, log) = try setup(decisions(true, false))
        #expect(allowed(try await decider.evaluateAll(two)) == [true, false])
        #expect(log.body?["options"]?["evaluations_semantic"]?.string == "execute_all")
    }
}

private struct BoundTokens: ZitadelTokenSource {
    let proof: (any ZitadelProofSender)?
    func token() async throws -> ZitadelAccessToken { try ZitadelAccessToken("at") }
}

@Suite private struct ABoundTokenGoesWithAProof {
    @Test func sendsTheDPoPSchemeAndAProof() async throws {
        let source = BoundTokens(proof: try ZitadelDPoPSender(zitadelFakeSigner()))
        let (decider, log) = try setup({ _, _ in text(#"{"decision":true}"#) }, tokenSource: source)
        #expect(allowed(try await decider.decide([try asked()])) == [true])
        #expect(log.requests.first?.headers["authorization"] == "DPoP at")
        #expect(log.requests.first?.headers["dpop"] != nil)
    }
}
