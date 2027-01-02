import Testing

@testable import ZitadelAuth

private let policyCases: [Vector] = [
    Vector(
        id: "roles",
        value: [
            "name": "roles",
            "helper": ["roles": ["admin"]],
            "meta": ["com.zitadel/access": ["roles": ["admin"]]],
        ]),
    Vector(
        id: "scopes",
        value: [
            "name": "scopes",
            "helper": ["scopes": ["todos:read", "todos:write"]],
            "meta": ["com.zitadel/access": ["scopes": ["todos:read", "todos:write"]]],
        ]),
    Vector(
        id: "create public",
        value: [
            "name": "create public",
            "create": ["public": true],
            "meta": ["com.zitadel/access": ["public": true]],
        ]),
    Vector(
        id: "create with callers and visibility",
        value: [
            "name": "create with callers and visibility",
            "create": [
                "scopes": ["a"],
                "callers": ["user"],
                "visibleToEveryone": true,
            ],
            "meta": [
                "com.zitadel/access": [
                    "scopes": ["a"],
                    "callers": ["user"],
                    "visibleToEveryone": true,
                ]
            ],
        ]),
    Vector(
        id: "create with nothing",
        value: [
            "name": "create with nothing",
            "create": [:],
            "meta": [:],
        ]),
]

@Test private func PolicyVectors() async throws {
    for one in policyCases {
        let name = one["name"]!.text()
        let made: ZitadelJSONObject
        if let helper = one["helper"]?.object {
            let key = helper.keys[0]
            let args = helper[key]!.array!.map { $0.string! }
            let policy = key == "roles" ? ZitadelPolicy(roles: args) : ZitadelPolicy(scopes: args)
            made = try ZitadelPolicyMeta.create(policy)
        } else {
            let fields = try #require(one["create"]?.object)
            let policy = fields.keys.isEmpty ? ZitadelPolicy() : try parseZitadelPolicy(.object(fields))
            made = try ZitadelPolicyMeta.create(policy)
        }
        #expect(canonical(.object(made)) == canonical(one["meta"]), "\(name)")
    }
}

@Test private func writesTheWireForm() throws {
    let made = try ZitadelPolicyMeta.create(
        ZitadelPolicy(roles: ["admin"], team: ZitadelTeamRule(argument: "team_id")))
    #expect(
        canonical(.object(made))
            == canonical(["com.zitadel/access": ["roles": ["admin"], "team": ["argument": "team_id"]]]))
}

@Test("refuses the malformed rule %j", arguments: [
    #"{"public":true,"scopes":["a"]}"#, #"{"visibleToEveryone":"yes"}"#,
    #"{"public":true,"visibleToEveryone":true}"#, #"{"public":"false"}"#, #"{"other":1}"#, #"{"scopes":[""]}"#,
    #"{"callers":[]}"#, #"{"callers":["robot"]}"#, #"{"login":{"maxAgeSeconds":0}}"#, #"{"team":{"name":"x"}}"#,
    #""text""#,
])
private func refusesTheMalformedRule(_ text: String) throws {
    let value = try ZitadelJSON.parse(text)
    #expect { try parseZitadelPolicy(value) } throws: { ($0 as? ZitadelAuthError)?.field == "access" }
}

@Suite private struct RuleWritesTheProof {
    @Test func writesAndReadsIt() throws {
        let written = try ZitadelPolicyMeta.create(ZitadelPolicy(proof: .dpop))
        #expect(canonical(.object(written)) == canonical(["com.zitadel/access": ["proof": "dpop"]]))
        #expect(try parseZitadelPolicy(written[zitadelAccessKey]!) == ZitadelPolicy(proof: .dpop))
    }

    @Test("refuses the proof %j", arguments: [#""mtls""#, #""""#, #""DPoP""#, "true", "null"]) func refusesTheProof(_ proof: String) throws {
        let value = try ZitadelJSON.parse("{\"proof\":\(proof)}")
        #expect(throws: ZitadelAuthError.self) { try parseZitadelPolicy(value) }
    }

    @Test func refusesAPublicRuleWithAProof() {
        #expect(throws: ZitadelAuthError.self) { try parseZitadelPolicy(["public": true, "proof": "dpop"]) }
    }
}
