import Foundation
import Testing

@testable import ZitadelAuth

private actor Recorder: ZitadelCoazEvaluator {
    var asked: [ZitadelEvaluation] = []
    func evaluate(_ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer] {
        asked += questions
        return questions.map { _ in ZitadelAnswer(allowed: true) }
    }
}

@Test private func CoazMappingVectors() async throws {
    let file = try vectors("coaz")
    let recorder = Recorder()
    let server = FixtureServer(tools: [.init(name: "refund", meta: file["mapping"])])
    let gate = try Gate(server, callers: ["ada": ["team": "acme"]]) { options, issuer in
        options.audiences = [try ZitadelAudience(mcpURL)]
        options.decider = recorder
    }
    let response = try await gate.call("ada", "tools/call", try #require(file["params"]?.object))
    #expect(response.status == 200)
    let want = try #require(file["evaluation"])
    let asked = await recorder.asked
    #expect(asked.count == 1)
    let got = try #require(asked.first)
    #expect(got.subject.id == want["subject"]?["id"]?.string)
    #expect(got.subject.type == want["subject"]?["type"]?.string)
    #expect(got.action == want["action"]?["name"]?.string)
    #expect(got.resource.id == want["resource"]?["id"]?.string)
    #expect(got.resource.type == want["resource"]?["type"]?.string)
    #expect(canonical(.object(got.context)) == canonical(want["context"]))
}
