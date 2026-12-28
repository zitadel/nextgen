import Testing

@testable import ZitadelAuth

// The vectors write an argument as {"arg": name}.
private func text(_ value: ZitadelJSON) -> String {
    value.string ?? ZitadelPolicyMeta.arg(value["arg"]!.string!)
}

@Test private func PolicyVectors() async throws {
    try await each("policy", "cases") { one in
        let name = one["name"]!.text()
        let made: ZitadelJSONObject
        if let helper = one["helper"]?.object {
            let key = helper.keys[0]
            let args = helper[key]!.array!
            switch key {
            case "roles": made = try ZitadelPolicyMeta.create(ZitadelPolicy(roles: args.map(text)))
            case "scopes": made = try ZitadelPolicyMeta.create(ZitadelPolicy(scopes: args.map(text)))
            default: made = try ZitadelPolicyMeta.coaz(text(args[0]), text(args[1]), text(args[2]))
            }
        } else {
            var fields = try #require(one["create"]?.object)
            let coaz = fields["coaz"]?.array
            var rest = ZitadelJSONObject()
            for (key, value) in fields where key != "coaz" { rest[key] = value }
            fields = rest
            var policy = fields.keys.isEmpty ? ZitadelPolicy() : try parseZitadelPolicy(.object(fields))
            policy.coaz = coaz?.map { entry in
                ZitadelCoazEvaluation(
                    action: entry["action"]!.string!,
                    resource: ZitadelCoazResource(
                        type: entry["resource"]!["type"]!.string!, id: text(entry["resource"]!["id"]!)),
                    context: entry["context"]?.object)
            }
            made = try ZitadelPolicyMeta.create(policy)
        }
        #expect(canonical(.object(made)) == canonical(one["meta"]), "\(name)")
    }
}

@Test private func RuleWritesTheVisibility() throws {
    let made = try ZitadelPolicyMeta.create(
        ZitadelPolicy(roles: ["admin"], team: ZitadelTeamRule(argument: "team_id")))
    #expect(
        canonical(.object(made))
            == canonical(["com.zitadel/access": ["roles": ["admin"], "team": ["argument": "team_id"]]]))
}

@Test(arguments: [
    #"{"public":true,"scopes":["a"]}"#, #"{"visibleToEveryone":"yes"}"#,
    #"{"public":true,"visibleToEveryone":true}"#, #"{"public":"false"}"#, #"{"other":1}"#, #"{"scopes":[""]}"#,
    #"{"callers":[]}"#, #"{"callers":["robot"]}"#, #"{"login":{"maxAgeSeconds":0}}"#, #"{"team":{"name":"x"}}"#,
    #""text""#,
])
private func ParseRule(_ text: String) throws {
    let value = try ZitadelJSON.parse(text)
    #expect { try parseZitadelPolicy(value) } throws: { ($0 as? ZitadelAuthError)?.field == "access" }
}

@Suite private struct RuleWritesTheProof {
    @Test func writesAndReadsIt() throws {
        let written = try ZitadelPolicyMeta.create(ZitadelPolicy(proof: .dpop))
        #expect(canonical(.object(written)) == canonical(["com.zitadel/access": ["proof": "dpop"]]))
        #expect(try parseZitadelPolicy(written[zitadelAccessKey]!) == ZitadelPolicy(proof: .dpop))
    }

    @Test(arguments: [#""mtls""#, #""""#, #""DPoP""#, "true", "null"]) func refusesTheProof(_ proof: String) throws {
        let value = try ZitadelJSON.parse("{\"proof\":\(proof)}")
        #expect(throws: ZitadelAuthError.self) { try parseZitadelPolicy(value) }
    }

    @Test func refusesAPublicRuleWithAProof() {
        #expect(throws: ZitadelAuthError.self) { try parseZitadelPolicy(["public": true, "proof": "dpop"]) }
    }
}
