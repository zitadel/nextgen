import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let shared: ZitadelJSON = [
    "callers": [
        "ada": ["team": "acme", "roles": [], "scopes": []],
        "boss": ["team": "acme", "roles": ["admin"], "scopes": ["todos:delete"]],
    ],
    "visibility": [
        "entries": [
            "open": ["public": true],
            "plain": .null,
            "admin": ["roles": ["admin"]],
            "admin_shown": ["roles": ["admin"], "visibleToEveryone": true],
            "admin_hidden": ["roles": ["admin"], "visibleToEveryone": false],
            "team_shown": ["team": ["required": true], "visibleToEveryone": true],
            "scoped": ["scopes": ["todos:delete"]],
            "plain_shown": ["visibleToEveryone": true],
        ]
    ],
    "policy": [
        "entries": [
            "open": ["rule": ["public": true]],
            "plain": [:],
            "mapped": ["mapped": true],
            "public_mapped": ["rule": ["public": true], "mapped": true],
            "mapped_shown": ["rule": ["visibleToEveryone": true], "mapped": true],
            "admin": ["rule": ["roles": ["admin"]]],
            "admin_shown": ["rule": ["roles": ["admin"], "visibleToEveryone": true]],
            "plain_hidden": ["rule": ["visibleToEveryone": false]],
        ]
    ],
]

private let visibilityLists: [Vector] = [
    Vector(
        id: "visibleToEveryone false, no caller",
        value: [
            "visibleToEveryone": false, "caller": .null,
            "names": ["admin_shown", "open", "plain", "plain_shown", "team_shown"],
        ]),
    Vector(
        id: "visibleToEveryone false, ada",
        value: [
            "visibleToEveryone": false, "caller": "ada",
            "names": ["admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        ]),
    Vector(
        id: "visibleToEveryone false, boss",
        value: [
            "visibleToEveryone": false, "caller": "boss",
            "names": ["admin", "admin_hidden", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        ]),
    Vector(
        id: "visibleToEveryone true, no caller",
        value: [
            "visibleToEveryone": true, "caller": .null,
            "names": ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        ]),
    Vector(
        id: "visibleToEveryone true, ada",
        value: [
            "visibleToEveryone": true, "caller": "ada",
            "names": ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        ]),
    Vector(
        id: "visibleToEveryone true, boss",
        value: [
            "visibleToEveryone": true, "caller": "boss",
            "names": ["admin", "admin_hidden", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        ]),
]

private let visibilityCalls: [Vector] = [
    Vector(id: "no caller admin_shown", value: ["caller": .null, "tool": "admin_shown", "status": 401]),
    Vector(id: "no caller plain_shown", value: ["caller": .null, "tool": "plain_shown", "status": 401]),
    Vector(id: "ada admin_shown", value: ["caller": "ada", "tool": "admin_shown", "status": 403]),
    Vector(id: "ada admin", value: ["caller": "ada", "tool": "admin", "status": 403]),
    Vector(id: "ada plain_shown", value: ["caller": "ada", "tool": "plain_shown", "status": 200]),
    Vector(id: "boss admin_shown", value: ["caller": "boss", "tool": "admin_shown", "status": 200]),
]

private let visibilityMalformed: [Vector] = [
    Vector(id: "visibleToEveryone is a string", value: ["visibleToEveryone": "yes"]),
    Vector(id: "visibleToEveryone is null", value: ["visibleToEveryone": .null]),
    Vector(id: "visibleToEveryone with public", value: ["public": true, "visibleToEveryone": true]),
]

private let policyAnonymousLists: [Vector] = [
    Vector(
        id: "visibleToEveryone false",
        value: ["visibleToEveryone": false, "names": ["admin_shown", "mapped_shown", "open", "plain"]]),
    Vector(
        id: "visibleToEveryone true",
        value: [
            "visibleToEveryone": true,
            "names": ["admin", "admin_shown", "mapped", "mapped_shown", "open", "plain", "public_mapped"],
        ]),
]

private let policyAnonymousCalls: [Vector] = [
    Vector(id: "plain", value: ["name": "plain", "status": 401]),
    Vector(id: "mapped", value: ["name": "mapped", "status": 401]),
    Vector(id: "public_mapped", value: ["name": "public_mapped", "status": 401]),
    Vector(id: "mapped_shown", value: ["name": "mapped_shown", "status": 401]),
    Vector(id: "open", value: ["name": "open", "status": 200]),
]

private func ruled(_ value: ZitadelJSON?) -> [FixtureServer.Entry] {
    (value?.object ?? ZitadelJSONObject()).map { entry($0.0, $0.1) }
}

private func broken(_ name: String, _ rule: ZitadelJSON) -> FixtureServer.Entry {
    FixtureServer.Entry(name: name, meta: .object(ZitadelJSONObject([(zitadelAccessKey, rule)])))
}

/// An endpoint of the shared gate fixture, and the token claims of its callers.
private struct SharedGate {
    let app: McpApp
    let callers: ZitadelJSON

    init(_ server: FixtureServer, _ change: (inout ZitadelMcpEndpointOptions) -> Void = { _ in }) throws {
        app = try McpApp(server) { options, _ in change(&options) }
        callers = try #require(shared["callers"])
    }

    func claims(_ caller: ZitadelJSON?) throws -> ZitadelJSON? {
        guard let name = caller?.string else { return nil }
        let who = try #require(callers[name])
        let team = who["team"]!.string!
        return [
            "sub": .string(name), "urn:zitadel:iam:user:resourceowner:id": .string(team),
            "urn:zitadel:iam:org:project:roles": .object(
                ZitadelJSONObject(
                    (who["roles"]?.strings ?? []).map { ($0, .object(ZitadelJSONObject([(team, "x")]))) })),
            "scope": .string((who["scopes"]?.strings ?? []).joined(separator: " ")),
        ]
    }

    func call(_ caller: ZitadelJSON?, _ name: ZitadelJSON?) async throws -> Int {
        try await app.request("tools/call", ["name": name ?? .null], claims(caller)).status
    }
}

private func sharedEntries() throws -> FixtureServer {
    FixtureServer(tools: ruled(shared["visibility"]?["entries"]))
}

@Test private func listsWithTheGateTo() async throws {
    for one in visibilityLists {
        let gate = try SharedGate(try sharedEntries()) { $0.visibleToEveryone = one["visibleToEveryone"]!.bool! }
        let names = try listed(try await gate.app.request("tools/list", [:], gate.claims(one["caller"])))
        #expect(names == one["names"]!.strings!.sorted(), "\(one.value.text())")
    }
}

@Test private func answersACallOfByWith() async throws {
    let gate = try SharedGate(try sharedEntries()) { $0.visibleToEveryone = true }
    for one in visibilityCalls {
        let status = try await gate.call(one["caller"], one["tool"])
        #expect(status == one["status"]?.int, "\(one.value.text())")
    }
}

@Test private func answersTheBrokenRuleWith500() async throws {
    for one in visibilityMalformed {
        let gate = try SharedGate(FixtureServer(tools: [broken("broken", one.value)]))
        #expect(try await gate.call("ada", "broken") == 500, "\(one.value.text())")
    }
}

@Test private func listsWithTheGateToACallerWithoutAToken() async throws {
    let policy = try #require(shared["policy"])
    var server = FixtureServer()
    for (name, one) in try #require(policy["entries"]?.object) {
        var meta = ZitadelJSONObject()
        if let rule = one["rule"] { meta[zitadelAccessKey] = rule }
        if one["mapped"]?.bool == true {
            for (key, value) in try ZitadelPolicyMeta.coaz("use", "entry", name) { meta[key] = value }
        }
        server.tools.append(.init(name: name, meta: .object(meta)))
    }
    for one in policyAnonymousLists {
        let pdp = Pdp()
        let gate = try SharedGate(server) {
            $0.decider = pdp
            $0.visibleToEveryone = one["visibleToEveryone"]!.bool!
        }
        let names = try listed(try await gate.app.request("tools/list"))
        #expect(names == one["names"]!.strings!.sorted(), "\(one.value.text())")
        for call in policyAnonymousCalls {
            let status = try await gate.call(nil, call["name"])
            #expect(status == call["status"]?.int, "\(call.value.text())")
        }
        #expect(pdp.asked.isEmpty)
    }
}

private func app(
    _ server: any ZitadelMcpHandler = hardServer(), _ change: (inout ZitadelMcpEndpointOptions) -> Void = { _ in }
) throws -> McpApp {
    try McpApp(server) { options, _ in change(&options) }
}

private let listMethods: [(String, String)] = [
    ("tools/list", "name"), ("prompts/list", "name"), ("resources/list", "uri"),
    ("resources/templates/list", "uriTemplate"),
]

/// Three entries of each kind: visible to everyone, hidden, and left to the gate.
private func visibleServer() -> FixtureServer {
    var server = FixtureServer()
    for (name, everyone) in [("shown", true), ("hidden", false), ("unset", nil)] as [(String, Bool?)] {
        var rule = ZitadelJSONObject([("roles", ["admin"])])
        if let everyone { rule["visibleToEveryone"] = .bool(everyone) }
        server.tools.append(entry(name, .object(rule)))
        server.prompts.append(entry(name, .object(rule)))
        server.resources.append(entry("note://\(name)", .object(rule)))
        server.templates.append(entry("\(name)://{id}", .object(rule)))
    }
    return server
}

private func shown(_ name: String, _ method: String) -> String {
    switch method {
    case "resources/list": "note://\(name)"
    case "resources/templates/list": "\(name)://{id}"
    default: name
    }
}

// A resource and a template that matches it.
private func overlap(_ own: Bool?, _ template: Bool?) -> FixtureServer {
    func rule(_ everyone: Bool?) -> ZitadelJSON {
        var out = ZitadelJSONObject([("roles", ["admin"])])
        if let everyone { out["visibleToEveryone"] = .bool(everyone) }
        return .object(out)
    }
    return FixtureServer(
        resources: [entry("note://one", rule(own))], templates: [entry("note://{id}", rule(template))])
}

/// A server that answers every list with one of `answer`, and the rules with its entries.
private func listAnswer(_ answer: String, _ type: String = "application/json") -> ClosureMcpHandler {
    let inner = todos()
    return ClosureMcpHandler { request, authInfo in
        // The endpoint reads the rules with its own ids, the client uses 77.
        guard try ZitadelJSON.parse(request.body)["id"]?.int == 77 else {
            return try await inner.fetch(request, authInfo: authInfo)
        }
        var headers = ZitadelHeaders()
        headers.set("content-type", type)
        return ZitadelHttpResponse(status: 200, headers: headers, body: Data(answer.utf8))
    }
}

private func todos() -> FixtureServer {
    FixtureServer(
        tools: [entry("plain"), entry("secret", ["roles": ["admin"]])],
        resources: [entry("note://vault", ["roles": ["admin"]])], templates: [entry("note://{+path}")])
}

private func stream(_ messages: [ZitadelJSON]) -> ZitadelHttpResponse {
    var headers = ZitadelHeaders()
    headers.set("content-type", "text/event-stream")
    let body = messages.map { "event: message\r\ndata: \($0.text())\r\n\r\n" }.joined()
    return ZitadelHttpResponse(status: 200, headers: headers, body: Data(body.utf8))
}

private let todosList: ZitadelJSON = ["tools": [["name": "plain"], ["name": "secret"]]]

/// A stateful server: it replays its stored list on a stream, and can announce a change.
private func stateful() -> ClosureMcpHandler {
    let inner = todos()
    return ClosureMcpHandler { request, authInfo in
        guard request.method == "GET" else {
            var answer = try await inner.fetch(request, authInfo: authInfo)
            if (try? ZitadelJSON.parse(request.body))?["method"]?.string == "initialize" {
                answer.headers.set("mcp-session-id", "sess-1")
            }
            return answer
        }
        if request.headers["last-event-id"] != nil {
            var list = todosList.object!
            list["tools"] = [
                ["name": "plain"], ["name": "secret", "_meta": ["com.zitadel/access": ["roles": ["admin"]]]],
            ]
            return stream([["jsonrpc": "2.0", "id": 2, "result": .object(list)]])
        }
        return stream([["jsonrpc": "2.0", "method": "notifications/tools/list_changed"]])
    }
}

private let session = ["mcp-session-id": "sess-1", "mcp-protocol-version": "2025-11-25"]

private func opened() async throws -> McpApp {
    let gate = try app(stateful())
    _ = try await gate.request("initialize", [:], [:])
    return gate
}

/// Answers every tool list page with the next cursor, up to `count` pages.
private func pages(_ count: Int, _ seen: Box<[String?]> = Box([])) -> ClosureMcpHandler {
    let fields = [
        "tools/list": "tools", "prompts/list": "prompts", "resources/list": "resources",
        "resources/templates/list": "resourceTemplates",
    ]
    return ClosureMcpHandler { request, _ in
        let asked = try ZitadelJSON.parse(request.body)
        let id = asked["id"] ?? .null
        guard let field = fields[asked["method"]?.string ?? ""] else {
            return .json(["jsonrpc": "2.0", "id": id, "result": ["tools": [["name": "t0"]], "nextCursor": "1"]])
        }
        let cursor = asked["params"]?["cursor"]?.string
        let at = Int(cursor ?? "0") ?? 0
        if id.int == 2 { seen.change { $0.append(cursor) } }
        let last = field != "tools" || at + 1 >= count
        var result = ZitadelJSONObject()
        result[field] = field == "tools" ? [["name": .string("t\(at)")]] : []
        result["nextCursor"] = last ? .null : .string(String(at + 1))
        return .json(["jsonrpc": "2.0", "id": id, "result": .object(result)])
    }
}

@Suite private struct ListsShowWhatTheCallerCanCall {
    @Test func leavesAnEntryWithABrokenRuleOutOfItsList() async throws {
        let gate = try app(hardServer(extraTools: [broken("broken", .null)]))
        #expect(try listed(try await gate.request("tools/list", [:], [:])) == ["plain", "pub", "scoped"])
    }

    @Test(arguments: [false, true])
    func lists(_ signedIn: Bool) async throws {
        let gate = try app { $0.visibleToEveryone = true }
        let claims: ZitadelJSON? = signedIn ? [:] : nil
        #expect(
            try listed(try await gate.request("tools/list", [:], claims)) == [
                "admin", "machine", "owner_team", "plain", "pub", "scoped",
            ])
        #expect(try await gate.call("admin", claims).status == (signedIn ? 403 : 401))
    }

    @Test func listsNothingWithoutATokenWhenAnonymousListingIsOff() async throws {
        let gate = try app {
            $0.anonymousListing = false
            $0.visibleToEveryone = true
        }
        #expect(try await gate.request("tools/list").status == 401)
    }

    @Test(arguments: listMethods)
    func letsOneEntryOfBeVisibleToEveryone(_ method: String, _ key: String) async throws {
        let gate = try app(visibleServer())
        #expect(try listed(try await gate.request(method), key) == [shown("shown", method)])
        #expect(try listed(try await gate.request(method, [:], [:]), key) == [shown("shown", method)])
    }

    @Test(arguments: listMethods)
    func letsOneEntryOfStayHiddenFromTheRest(_ method: String, _ key: String) async throws {
        let gate = try app(visibleServer()) { $0.visibleToEveryone = true }
        let found = try listed(try await gate.request(method), key)
        #expect(found.count == 2)
        #expect(!found.contains(shown("hidden", method)))
    }

    @Test(
        arguments: [
            (false, true, true, true), (false, true, false, false), (false, true, nil, false),
            (false, nil, true, false),
            (false, nil, nil, false), (true, nil, false, false), (true, false, nil, false), (true, nil, nil, true),
        ] as [(Bool, Bool?, Bool?, Bool)])
    func listsAResourceWithTheGateItsRuleAndItsTemplate(_ gate: Bool, _ own: Bool?, _ template: Bool?, _ expected: Bool) async throws {
        let built = try app(overlap(own, template)) { $0.visibleToEveryone = gate }
        let found = try listed(try await built.request("resources/list", [:], [:]), "uri")
        #expect(found == (expected ? ["note://one"] : []))
    }

    @Test func hidesAnEntryWithAMappingThatNoDecisionPointCanCheck() async throws {
        let gate = try app { $0.visibleToEveryone = true }
        let found = try listed(try await gate.request("tools/list"))
        #expect(!found.contains("mapped"))
        #expect(!found.contains("pubmapped"))
    }

    @Test(arguments: [
        ("tools/call", "name", "shown"), ("prompts/get", "name", "shown"),
        ("resources/read", "uri", "note://shown"),
    ])
    func neverLetsRunBecauseTheEntryIsVisible(_ method: String, _ key: String, _ value: String) async throws {
        let gate = try app(visibleServer()) { $0.visibleToEveryone = true }
        let params = ZitadelJSON.object(ZitadelJSONObject([(key, .string(value))]))
        #expect(try await gate.request(method, params).status == 401)
        #expect(try await gate.request(method, params, [:]).status == 403)
    }

    @Test(
        arguments: [
            ("nobody", nil, ["plain", "pub"]),
            ("a user without roles", [:], ["plain", "pub", "scoped"]),
            ("an admin", adminInTeam, ["admin", "owner_team", "plain", "pub", "scoped"]),
        ] as [(String, ZitadelJSON?, [String])])
    func listsToOnlyTheToolsThatItCanCall(_ name: String, _ claims: ZitadelJSON?, _ tools: [String])
        async throws
    {
        #expect(try listed(try await app().request("tools/list", [:], claims)) == tools)
    }

    @Test(arguments: [
        ("prompts/list", "name", [], ["ask"]),
        ("resources/list", "uri", [], ["note://hidden"]),
        (
            "resources/templates/list", "uriTemplate", ["https://files.example/{+path}", "note://{+rest}"],
            ["https://files.example/{+path}", "note://{+rest}", "note://{id}"]
        ),
    ])
    func filters(_ method: String, _ key: String, _ plain: [String], _ admin: [String]) async throws {
        let gate = try app()
        let found = try listed(try await gate.request(method, [:], [:]), key)
        // The template of the mapped resource needs a decision point.
        #expect(found == plain)
        #expect(try listed(try await gate.request(method, [:], adminInTeam), key) == admin)
    }

    @Test func filtersAListThatAStatefulTransportReplays() async throws {
        let gate = try await opened()
        let first = try await gate.request("tools/list", [:], [:], headers: session)
        #expect(first.text.contains("\"plain\""))
        #expect(!first.text.contains("\"secret\""))
        let replay = try await gate.http(
            "GET", claims: [:], headers: session.merging(["last-event-id": "s_1"]) { $1 })
        #expect(replay.text.contains("\"plain\""))
        #expect(!replay.text.contains("\"secret\""))
    }

    @Test func passesANotificationOnAStream() async throws {
        let gate = try await opened()
        let answer = try await gate.http("GET", claims: [:], headers: session)
        #expect(answer.text.contains("list_changed"))
    }

    @Test(arguments: [false, true])
    func filtersAListThatAnswersAnotherMethod(_ json: Bool) async throws {
        let inner = todos()
        // Answers a ping with the whole list of the server, as a reused id can.
        let misrouted = ClosureMcpHandler { request, authInfo in
            if try ZitadelJSON.parse(request.body)["method"]?.string != "ping" {
                return try await inner.fetch(request, authInfo: authInfo)
            }
            let hidden: ZitadelJSON = ["name": "secret", "_meta": ["com.zitadel/access": ["roles": ["admin"]]]]
            let answer: ZitadelJSON = [
                "jsonrpc": "2.0", "id": 1,
                "result": ["tools": [["name": "plain"], hidden], "nextCursor": "secret"],
            ]
            return json ? .json(answer) : stream([answer])
        }
        let response = try await app(misrouted).request("ping", [:], [:])
        #expect(response.status == 200)
        #expect(!response.text.contains("secret"))
    }

    @Test(arguments: [
        ("secret", "application/json"),
        (#"{"jsonrpc":"2.0","id":77,"result":{"x":"secret"}}"#, "application/json"),
        (#"{"jsonrpc":"2.0","id":77,"result":{"tools":"secret"}}"#, "application/json"),
        ("secret", "text/plain"),
    ])
    func neverPassesAsAList(_ answer: String, _ type: String) async throws {
        let gate = try app(listAnswer(answer, type))
        let response = try await gate.request("tools/list", [:], [:], id: 77)
        #expect(!response.text.contains("secret"))
        #expect(response.text.contains("-32603"))
    }
}

@Test private func listsOnlyWhatTheDecisionPointAllowsAndAsksNothingAboutArguments() async throws {
    let pdp = Pdp { _, questions in questions.map { ZitadelAnswer(allowed: $0.resource.id != "plain") } }
    let gate = try app { $0.decider = pdp }
    #expect(
        try listed(try await gate.request("tools/list", [:], [:])) == ["mapped", "pub", "pubmapped", "scoped"])
}

@Test private func answersAListWithAnErrorWhenTheDecisionPointIsDown() async throws {
    struct Down: Error {}
    let pdp = Pdp { call, questions in
        if call > 1 { throw Down() }
        return questions.map { _ in ZitadelAnswer(allowed: true) }
    }
    let gate = try app { $0.decider = pdp }
    let response = try await gate.request("tools/list", [:], [:])
    #expect(response.text.contains(#""code":-32603"#))
}

@Suite private struct AFilteredListIsOnePageWithoutACursor {
    @Test func returnsEveryPageOfAListAsOneWithoutACursor() async throws {
        let paged = ClosureMcpHandler { request, _ in
            let asked = try ZitadelJSON.parse(request.body)
            let method = asked["method"]?.string ?? ""
            var result: ZitadelJSON = [:]
            if method == "tools/list" {
                result =
                    asked["params"]?["cursor"] == nil
                    ? ["tools": [["name": "a"]], "nextCursor": "hidden-name"] : ["tools": [["name": "b"]]]
            }
            let field = [
                "prompts/list": "prompts", "resources/list": "resources",
                "resources/templates/list": "resourceTemplates",
            ][method]
            if let field { result = .object(ZitadelJSONObject([(field, [])])) }
            return .json(["jsonrpc": "2.0", "id": asked["id"] ?? .null, "result": result])
        }
        let response = try await app(paged).request("tools/list", [:], [:])
        #expect(!response.text.contains("hidden-name"))
        #expect(try listed(response) == ["a", "b"])
    }

    @Test func doesNotPassTheCursorOfAClientToTheServer() async throws {
        let seen = Box<[String?]>([])
        _ = try await app(pages(2, seen)).request("tools/list", ["cursor": "1"], [:], id: 2)
        // The rules are read with other ids, so only the request of the client is seen.
        #expect(seen.value == [nil])
    }
}

@Test private func filtersListsThatAreAskedForAtOnceOnAFreshStatefulGate() async throws {
    let gate = try app(stateful())
    let answers = try await withThrowingTaskGroup(of: String.self) { group in
        for id in [5, 6] {
            group.addTask { try await gate.request("tools/list", [:], [:], id: id).text }
        }
        return try await group.reduce(into: []) { $0.append($1) }
    }
    #expect(answers.count == 2)
    for text in answers {
        #expect(text.contains("\"plain\""))
        #expect(!text.contains("\"secret\""))
    }
}

@Suite private struct AtMost100PagesAreRead {
    @Test(arguments: [(101, 503), (100, 200)])
    func hasNoRulesWhenTheServerHasMorePagesThanTheGateReads(_ count: Int, _ status: Int) async throws {
        let answer = try await app(pages(count)).call("t0", [:])
        #expect(answer.status == status, "\(answer.status) \(answer.text.prefix(300))")
    }

    @Test func readsAllPagesOfAListThatAnswersAnotherMethod() async throws {
        #expect(try listed(try await app(pages(2)).request("ping", [:], [:])) == ["t0", "t1"])
    }
}

@Test private func listsTheEntriesAfterADeniedOne() async throws {
    // A decision point that stops at its first no must not hide what comes after.
    let pdp = Pdp { _, questions in
        let stop = questions.firstIndex { ["b", "d"].contains($0.resource.id) }
        return questions.indices.map { at in ZitadelAnswer(allowed: stop.map { at < $0 } ?? true) }
    }
    let server = FixtureServer(tools: ["a", "b", "c", "d", "e"].map { entry($0) })
    let gate = try app(server) { $0.decider = pdp }
    #expect(try listed(try await gate.request("tools/list", [:], [:])) == ["a", "c", "e"])
}
