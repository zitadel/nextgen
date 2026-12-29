import Testing

@testable import ZitadelAuth

// The vectors write an argument as {"arg": name}.
private func text(_ value: ZitadelJSON) -> String {
    value.string ?? ZitadelPolicyMeta.arg(value["arg"]!.string!)
}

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
        id: "coaz with arg",
        value: [
            "name": "coaz with arg",
            "helper": ["coaz": ["can_delete", "list", ["arg": "listId"]]],
            "meta": [
                "net.openid.authzen/coaz-mcp": [
                    "evaluation": [
                        "subject": ["type": "identity", "id": "$token.sub"],
                        "action": ["name": "can_delete"],
                        "resource": ["type": "list", "id": "$params.arguments.listId"],
                    ]
                ]
            ],
        ]),
    Vector(
        id: "coaz with a literal ID",
        value: [
            "name": "coaz with a literal ID",
            "helper": ["coaz": ["can_read", "list", "groceries"]],
            "meta": [
                "net.openid.authzen/coaz-mcp": [
                    "evaluation": [
                        "subject": ["type": "identity", "id": "$token.sub"],
                        "action": ["name": "can_read"],
                        "resource": ["type": "list", "id": "groceries"],
                    ]
                ]
            ],
        ]),
    Vector(
        id: "create with roles and coaz",
        value: [
            "name": "create with roles and coaz",
            "create": [
                "roles": ["admin"],
                "coaz": [
                    [
                        "action": "can_delete",
                        "resource": ["type": "list", "id": ["arg": "listId"]],
                    ]
                ],
            ],
            "meta": [
                "com.zitadel/access": ["roles": ["admin"]],
                "net.openid.authzen/coaz-mcp": [
                    "evaluation": [
                        "subject": ["type": "identity", "id": "$token.sub"],
                        "action": ["name": "can_delete"],
                        "resource": ["type": "list", "id": "$params.arguments.listId"],
                    ]
                ],
            ],
        ]),
    Vector(
        id: "create with context",
        value: [
            "name": "create with context",
            "create": [
                "coaz": [
                    [
                        "action": "can_delete",
                        "resource": ["type": "list", "id": ["arg": "listId"]],
                        "context": ["reason": "cleanup"],
                    ]
                ]
            ],
            "meta": [
                "net.openid.authzen/coaz-mcp": [
                    "evaluation": [
                        "subject": ["type": "identity", "id": "$token.sub"],
                        "action": ["name": "can_delete"],
                        "resource": ["type": "list", "id": "$params.arguments.listId"],
                        "context": ["reason": "cleanup"],
                    ]
                ]
            ],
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
        id: "create with two questions",
        value: [
            "name": "create with two questions",
            "create": [
                "coaz": [
                    [
                        "action": "can_read",
                        "resource": ["type": "list", "id": ["arg": "listId"]],
                    ],
                    [
                        "action": "can_delete",
                        "resource": ["type": "list", "id": ["arg": "listId"]],
                    ],
                ]
            ],
            "meta": [
                "net.openid.authzen/coaz-mcp": [
                    "subject": ["type": "identity", "id": "$token.sub"],
                    "evaluations": [
                        [
                            "action": ["name": "can_read"],
                            "resource": ["type": "list", "id": "$params.arguments.listId"],
                        ],
                        [
                            "action": ["name": "can_delete"],
                            "resource": ["type": "list", "id": "$params.arguments.listId"],
                        ],
                    ],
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
