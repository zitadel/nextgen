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

    fn strings(value: &Value) -> Vec<String> {
        value
            .as_array()
            .unwrap()
            .iter()
            .map(|item| item.as_str().unwrap().to_owned())
            .collect()
    }

    /// The policy that a helper case stands for, and the same meta written by the helper itself.
    fn helper(helper: &Value) -> (ZitadelPolicy, MetaObject) {
        if let Some(names) = helper.get("roles") {
            let names = strings(names);
            (ZitadelPolicy::new().roles(names.clone()), roles(names))
        } else {
            let names = strings(&helper["scopes"]);
            (ZitadelPolicy::new().scopes(names.clone()), scopes(names))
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
                let policy: ZitadelPolicy = serde_json::from_value(case["create"].clone()).unwrap();
                (policy, None)
            };
            assert_eq!(json(create(policy)), case["meta"], "{name}");
            if let Some(direct) = direct {
                assert_eq!(json(direct), case["meta"], "{name}");
            }
        }
    }

    #[test]
    fn an_empty_policy_writes_nothing() {
        assert_eq!(json(create(ZitadelPolicy::new())), json!({}));
    }
}

fn json_policy() -> serde_json::Value {
    json!({
        "description": "What the policy helpers put in _meta. Each helper case must equal create with the same fields.",
        "cases": [
            {
                "name": "roles",
                "helper": {"roles": ["admin"]},
                "meta": {"com.zitadel/access": {"roles": ["admin"]}},
            },
            {
                "name": "scopes",
                "helper": {"scopes": ["todos:read", "todos:write"]},
                "meta": {"com.zitadel/access": {"scopes": ["todos:read", "todos:write"]}},
            },
            {
                "name": "create public",
                "create": {"public": true},
                "meta": {"com.zitadel/access": {"public": true}},
            },
            {
                "name": "create with callers and visibility",
                "create": {"scopes": ["a"], "callers": ["user"], "visibleToEveryone": true},
                "meta": {"com.zitadel/access": {"scopes": ["a"], "callers": ["user"], "visibleToEveryone": true}},
            },
            {
                "name": "create with nothing",
                "create": {},
                "meta": {},
            },
        ],
    })
}
