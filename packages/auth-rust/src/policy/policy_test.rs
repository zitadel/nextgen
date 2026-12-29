use super::*;
use serde_json::json;

mod parse_rule {
    use super::*;

    #[test]
    fn a_rule_is_read_as_it_is_written() {
        let access = ZitadelPolicy::new()
            .scopes(["todos:delete"])
            .roles(["admin"])
            .team(ZitadelTeamRule::argument("team_id"))
            .login(ZitadelLoginRule::mfa().max_age_seconds(300))
            .callers([ZitadelPrincipalKind::Service]);
        let meta = create(access.clone());
        assert_eq!(
            meta.0[ZitadelPolicy::KEY],
            json!({
                "scopes": ["todos:delete"],
                "roles": ["admin"],
                "team": {"argument": "team_id"},
                "login": {"mfa": true, "maxAgeSeconds": 300},
                "callers": ["service"],
            })
        );
        assert_eq!(ZitadelPolicy::of(Some(&meta)).unwrap(), Some(access));
        assert_eq!(ZitadelPolicy::of(None).unwrap(), None);
    }

    #[test]
    fn empty_and_nested_null_members_are_refused() {
        for bad in [
            json!({"team": {"argument": ""}}),
            json!({"team": {"argument": null}}),
            json!({"login": {"maxAgeSeconds": null}}),
            json!({"roles": null}),
            json!({"scopes": null}),
            json!({"login": null}),
        ] {
            assert!(ZitadelPolicy::read(&bad).is_err(), "{bad}");
        }
    }

    #[test]
    fn refuses_the_malformed_rule_unknown_key() {
        assert!(ZitadelPolicy::read(&json!({"rols": ["a"]})).is_err());
    }

    #[test]
    fn other_unknown_key_is_refused() {
        assert!(ZitadelPolicy::read(&json!({"proofs": "dpop"})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_public_as_text() {
        assert!(ZitadelPolicy::read(&json!({"public": "false"})).is_err());
    }

    #[test]
    fn empty_string_is_refused() {
        assert!(ZitadelPolicy::read(&json!({"roles": [""]})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_empty_scope() {
        assert!(ZitadelPolicy::read(&json!({"scopes": [""]})).is_err());
    }

    #[test]
    fn null_member_is_refused() {
        assert!(ZitadelPolicy::read(&json!({"scopes": null})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_zero_age() {
        assert!(ZitadelPolicy::read(&json!({"login": {"maxAgeSeconds": 0}})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_unknown_team_key() {
        assert!(ZitadelPolicy::read(&json!({"team": {"arg": "x"}})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_empty_callers() {
        assert!(ZitadelPolicy::read(&json!({"callers": []})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_other_caller() {
        assert!(ZitadelPolicy::read(&json!({"callers": ["robot"]})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_public_and_more() {
        assert!(ZitadelPolicy::read(&json!({"public": true, "roles": ["a"]})).is_err());
    }

    #[test]
    fn public_and_empty_is_refused() {
        assert!(ZitadelPolicy::read(&json!({"public": true, "scopes": []})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_text() {
        assert!(ZitadelPolicy::read(&json!("public")).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_visible_to_everyone_as_text() {
        assert!(ZitadelPolicy::read(&json!({"visibleToEveryone": "yes"})).is_err());
    }

    #[test]
    fn refuses_the_malformed_rule_public_with_visibility() {
        assert!(ZitadelPolicy::read(&json!({"public": true, "visibleToEveryone": true})).is_err());
    }

    #[test]
    fn a_list_is_refused() {
        assert!(ZitadelPolicy::read(&json!([])).is_err());
    }

    #[test]
    fn null_is_refused() {
        assert!(ZitadelPolicy::read(&json!(null)).is_err());
    }
}

mod rule_writes_the_visibility {
    use super::*;

    #[test]
    fn visible_to_everyone() {
        let meta = create(ZitadelPolicy::new().visible_to_everyone(true));
        assert_eq!(
            serde_json::to_string(&meta).unwrap(),
            r#"{"com.zitadel/access":{"visibleToEveryone":true}}"#
        );
    }

    #[test]
    fn visible_to_those_who_may_use_it() {
        let meta = create(ZitadelPolicy::new().visible_to_everyone(false));
        assert_eq!(
            serde_json::to_string(&meta).unwrap(),
            r#"{"com.zitadel/access":{"visibleToEveryone":false}}"#
        );
    }

    #[test]
    fn writes_the_wire_form() {
        let meta = create(
            ZitadelPolicy::new()
                .roles(["admin"])
                .team(ZitadelTeamRule::argument("team_id")),
        );
        assert_eq!(
            serde_json::to_value(&meta).unwrap(),
            json!({"com.zitadel/access": {"roles": ["admin"], "team": {"argument": "team_id"}}})
        );
    }
}

mod rule_writes_the_proof {
    use super::*;

    #[test]
    fn writes_and_reads_it() {
        let access = ZitadelPolicy::new().proof(ZitadelProof::DPoP);
        let meta = create(access.clone());
        assert_eq!(meta.0[ZitadelPolicy::KEY], json!({"proof": "dpop"}));
        assert_eq!(ZitadelPolicy::of(Some(&meta)).unwrap(), Some(access));
    }

    #[test]
    fn refuses_the_proof() {
        for value in [
            json!("mtls"),
            json!(""),
            json!("DPoP"),
            json!(true),
            json!(null),
        ] {
            assert!(
                ZitadelPolicy::read(&json!({ "proof": value })).is_err(),
                "{value}"
            );
        }
    }

    #[test]
    fn refuses_a_public_rule_with_a_proof() {
        assert!(ZitadelPolicy::read(&json!({"public": true, "proof": "dpop"})).is_err());
    }
}

mod policy_vectors {
    use super::*;
    use crate::authzen::ZitadelCelSubset;
    use crate::policy::coaz as question_meta;

    fn strings(value: &Value) -> Vec<String> {
        value
            .as_array()
            .unwrap()
            .iter()
            .map(|item| item.as_str().unwrap().to_owned())
            .collect()
    }

    /// A literal ID, or the expression of an argument.
    fn id(value: &Value) -> String {
        match value {
            Value::String(literal) => literal.clone(),
            other => arg(other["arg"].as_str().unwrap()),
        }
    }

    fn questions(list: &Value) -> Vec<ZitadelCoazEvaluation> {
        list.as_array()
            .unwrap()
            .iter()
            .map(|question| {
                let resource = &question["resource"];
                let evaluation = ZitadelCoazEvaluation::new(
                    question["action"].as_str().unwrap(),
                    resource["type"].as_str().unwrap(),
                    id(&resource["id"]),
                );
                match question.get("context").and_then(Value::as_object) {
                    Some(context) => context.iter().fold(evaluation, |e, (name, value)| {
                        e.context(name.as_str(), value.clone())
                    }),
                    None => evaluation,
                }
            })
            .collect()
    }

    /// The policy that a helper case stands for, and the same meta written by the helper itself.
    fn helper(helper: &Value) -> (ZitadelPolicy, MetaObject) {
        if let Some(names) = helper.get("roles") {
            let names = strings(names);
            (ZitadelPolicy::new().roles(names.clone()), roles(names))
        } else if let Some(names) = helper.get("scopes") {
            let names = strings(names);
            (ZitadelPolicy::new().scopes(names.clone()), scopes(names))
        } else {
            let three = helper["coaz"].as_array().unwrap();
            let (action, kind, target) = (
                three[0].as_str().unwrap(),
                three[1].as_str().unwrap(),
                id(&three[2]),
            );
            (
                ZitadelPolicy::new().coaz([ZitadelCoazEvaluation::new(
                    action,
                    kind,
                    target.clone(),
                )]),
                question_meta(action, kind, target),
            )
        }
    }

    fn json(meta: MetaObject) -> Value {
        Value::Object(meta.0)
    }

    #[test]
    fn policy_vectors() {
        for case in json_policy()
            .pointer("/cases")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let name = case["name"].as_str().unwrap();
            let (policy, direct) = if let Some(value) = case.get("helper") {
                let (policy, direct) = helper(value);
                (policy, Some(direct))
            } else {
                let mut access = case["create"].clone();
                let questions_of = access.as_object_mut().unwrap().remove("coaz");
                let mut policy: ZitadelPolicy = serde_json::from_value(access).unwrap();
                if let Some(list) = questions_of {
                    policy = policy.coaz(questions(&list));
                }
                (policy, None)
            };
            assert_eq!(json(create(policy)), case["meta"], "{name}");
            if let Some(direct) = direct {
                assert_eq!(json(direct), case["meta"], "{name}");
            }
        }
    }

    #[test]
    fn several_questions_share_one_subject() {
        let meta =
            create(
                ZitadelPolicy::new().coaz([
                    ZitadelCoazEvaluation::new("read", "list", "groceries"),
                    ZitadelCoazEvaluation::new("write", "list", arg("listId"))
                        .context("reason", "cleanup"),
                ]),
            );
        let mapping = &json(meta.clone())["net.openid.authzen/coaz-mcp"];
        assert_eq!(
            mapping["subject"],
            json!({"type": "identity", "id": "$token.sub"})
        );
        assert_eq!(
            mapping["evaluations"],
            json!([
                {"action": {"name": "read"}, "resource": {"type": "list", "id": "groceries"}},
                {
                    "action": {"name": "write"},
                    "resource": {"type": "list", "id": "$params.arguments.listId"},
                    "context": {"reason": "cleanup"}
                },
            ])
        );
        assert!(mapping.get("evaluation").is_none());
        let read = crate::policy::coaz::mapping(Some(&meta), &ZitadelCelSubset).unwrap();
        assert_eq!(read.map(|templates| templates.len()), Some(2));
    }

    #[test]
    fn an_empty_policy_writes_nothing() {
        assert_eq!(json(create(ZitadelPolicy::new())), json!({}));
    }
}

fn json_policy() -> serde_json::Value {
    serde_json::json!({ "description": serde_json::Value::from("What the policy helpers put in _meta. Each helper case must equal create with the same fields."), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("roles"), "helper": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "meta": serde_json::json!({ "com.zitadel/access": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }) }) }), serde_json::json!({ "name": serde_json::Value::from("scopes"), "helper": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:read"), serde_json::Value::from("todos:write")]) }), "meta": serde_json::json!({ "com.zitadel/access": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:read"), serde_json::Value::from("todos:write")]) }) }) }), serde_json::json!({ "name": serde_json::Value::from("coaz with arg"), "helper": serde_json::json!({ "coaz": serde_json::Value::Array(vec![serde_json::Value::from("can_delete"), serde_json::Value::from("list"), serde_json::json!({ "arg": serde_json::Value::from("listId") })]) }), "meta": serde_json::json!({ "net.openid.authzen/coaz-mcp": serde_json::json!({ "evaluation": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("$token.sub") }), "action": serde_json::json!({ "name": serde_json::Value::from("can_delete") }), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::Value::from("$params.arguments.listId") }) }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("coaz with a literal ID"), "helper": serde_json::json!({ "coaz": serde_json::Value::Array(vec![serde_json::Value::from("can_read"), serde_json::Value::from("list"), serde_json::Value::from("groceries")]) }), "meta": serde_json::json!({ "net.openid.authzen/coaz-mcp": serde_json::json!({ "evaluation": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("$token.sub") }), "action": serde_json::json!({ "name": serde_json::Value::from("can_read") }), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::Value::from("groceries") }) }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("create with roles and coaz"), "create": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "coaz": serde_json::Value::Array(vec![serde_json::json!({ "action": serde_json::Value::from("can_delete"), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::json!({ "arg": serde_json::Value::from("listId") }) }) })]) }), "meta": serde_json::json!({ "com.zitadel/access": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "net.openid.authzen/coaz-mcp": serde_json::json!({ "evaluation": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("$token.sub") }), "action": serde_json::json!({ "name": serde_json::Value::from("can_delete") }), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::Value::from("$params.arguments.listId") }) }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("create with context"), "create": serde_json::json!({ "coaz": serde_json::Value::Array(vec![serde_json::json!({ "action": serde_json::Value::from("can_delete"), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::json!({ "arg": serde_json::Value::from("listId") }) }), "context": serde_json::json!({ "reason": serde_json::Value::from("cleanup") }) })]) }), "meta": serde_json::json!({ "net.openid.authzen/coaz-mcp": serde_json::json!({ "evaluation": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("$token.sub") }), "action": serde_json::json!({ "name": serde_json::Value::from("can_delete") }), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::Value::from("$params.arguments.listId") }), "context": serde_json::json!({ "reason": serde_json::Value::from("cleanup") }) }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("create public"), "create": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "meta": serde_json::json!({ "com.zitadel/access": serde_json::json!({ "public": serde_json::Value::Bool(true) }) }) }), serde_json::json!({ "name": serde_json::Value::from("create with callers and visibility"), "create": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("a")]), "callers": serde_json::Value::Array(vec![serde_json::Value::from("user")]), "visibleToEveryone": serde_json::Value::Bool(true) }), "meta": serde_json::json!({ "com.zitadel/access": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("a")]), "callers": serde_json::Value::Array(vec![serde_json::Value::from("user")]), "visibleToEveryone": serde_json::Value::Bool(true) }) }) }), serde_json::json!({ "name": serde_json::Value::from("create with two questions"), "create": serde_json::json!({ "coaz": serde_json::Value::Array(vec![serde_json::json!({ "action": serde_json::Value::from("can_read"), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::json!({ "arg": serde_json::Value::from("listId") }) }) }), serde_json::json!({ "action": serde_json::Value::from("can_delete"), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::json!({ "arg": serde_json::Value::from("listId") }) }) })]) }), "meta": serde_json::json!({ "net.openid.authzen/coaz-mcp": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("$token.sub") }), "evaluations": serde_json::Value::Array(vec![serde_json::json!({ "action": serde_json::json!({ "name": serde_json::Value::from("can_read") }), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::Value::from("$params.arguments.listId") }) }), serde_json::json!({ "action": serde_json::json!({ "name": serde_json::Value::from("can_delete") }), "resource": serde_json::json!({ "type": serde_json::Value::from("list"), "id": serde_json::Value::from("$params.arguments.listId") }) })]) }) }) }), serde_json::json!({ "name": serde_json::Value::from("create with nothing"), "create": serde_json::json!({}), "meta": serde_json::json!({}) })]) })
}
