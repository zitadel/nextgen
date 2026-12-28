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
