use super::*;
use serde_json::json;

mod parse_rule {
    use super::*;

    #[test]
    fn a_rule_is_read_as_it_is_written() {
        let access = ZitadelAccess::new()
            .scopes(["todos:delete"])
            .roles(["admin"])
            .team(ZitadelTeamRule::argument("team_id"))
            .login(ZitadelLoginRule::mfa().max_age_seconds(300))
            .callers([ZitadelPrincipalKind::Service]);
        let meta = rule(access.clone());
        assert_eq!(
            meta.0[ZitadelAccess::KEY],
            json!({
                "scopes": ["todos:delete"],
                "roles": ["admin"],
                "team": {"argument": "team_id"},
                "login": {"mfa": true, "maxAgeSeconds": 300},
                "callers": ["service"],
            })
        );
        assert_eq!(ZitadelAccess::of(Some(&meta)).unwrap(), Some(access));
        assert_eq!(ZitadelAccess::of(None).unwrap(), None);
    }

    #[test]
    fn unknown_key_is_refused() {
        assert!(ZitadelAccess::read(&json!({"rols": ["a"]})).is_err());
    }

    #[test]
    fn other_unknown_key_is_refused() {
        assert!(ZitadelAccess::read(&json!({"proofs": "dpop"})).is_err());
    }

    #[test]
    fn wrong_type_is_refused() {
        assert!(ZitadelAccess::read(&json!({"public": "false"})).is_err());
    }

    #[test]
    fn empty_string_is_refused() {
        assert!(ZitadelAccess::read(&json!({"roles": [""]})).is_err());
    }

    #[test]
    fn empty_scope_is_refused() {
        assert!(ZitadelAccess::read(&json!({"scopes": [""]})).is_err());
    }

    #[test]
    fn null_member_is_refused() {
        assert!(ZitadelAccess::read(&json!({"scopes": null})).is_err());
    }

    #[test]
    fn zero_age_is_refused() {
        assert!(ZitadelAccess::read(&json!({"login": {"maxAgeSeconds": 0}})).is_err());
    }

    #[test]
    fn unknown_team_key_is_refused() {
        assert!(ZitadelAccess::read(&json!({"team": {"arg": "x"}})).is_err());
    }

    #[test]
    fn empty_callers_is_refused() {
        assert!(ZitadelAccess::read(&json!({"callers": []})).is_err());
    }

    #[test]
    fn other_caller_is_refused() {
        assert!(ZitadelAccess::read(&json!({"callers": ["robot"]})).is_err());
    }

    #[test]
    fn public_and_more_is_refused() {
        assert!(ZitadelAccess::read(&json!({"public": true, "roles": ["a"]})).is_err());
    }

    #[test]
    fn public_and_empty_is_refused() {
        assert!(ZitadelAccess::read(&json!({"public": true, "scopes": []})).is_err());
    }

    #[test]
    fn not_an_object_is_refused() {
        assert!(ZitadelAccess::read(&json!("public")).is_err());
    }

    #[test]
    fn a_list_is_refused() {
        assert!(ZitadelAccess::read(&json!([])).is_err());
    }

    #[test]
    fn null_is_refused() {
        assert!(ZitadelAccess::read(&json!(null)).is_err());
    }
}

mod rule_writes_the_visibility {
    use super::*;

    #[test]
    fn visible_to_everyone() {
        let meta = rule(ZitadelAccess::new().visible_to_everyone(true));
        assert_eq!(
            serde_json::to_string(&meta).unwrap(),
            r#"{"com.zitadel/access":{"visibleToEveryone":true}}"#
        );
    }

    #[test]
    fn visible_to_those_who_may_use_it() {
        let meta = rule(ZitadelAccess::new().visible_to_everyone(false));
        assert_eq!(
            serde_json::to_string(&meta).unwrap(),
            r#"{"com.zitadel/access":{"visibleToEveryone":false}}"#
        );
    }
}

mod rule_writes_the_proof {
    use super::*;

    #[test]
    fn a_proof_is_read_as_it_is_written() {
        let access = ZitadelAccess::new().proof(ZitadelProof::DPoP);
        let meta = rule(access.clone());
        assert_eq!(meta.0[ZitadelAccess::KEY], json!({"proof": "dpop"}));
        assert_eq!(ZitadelAccess::of(Some(&meta)).unwrap(), Some(access));
    }

    #[test]
    fn another_value_is_refused() {
        for value in [
            json!("mtls"),
            json!(""),
            json!("DPoP"),
            json!(true),
            json!(null),
        ] {
            assert!(
                ZitadelAccess::read(&json!({ "proof": value })).is_err(),
                "{value}"
            );
        }
    }

    #[test]
    fn a_public_entry_has_no_proof() {
        assert!(ZitadelAccess::read(&json!({"public": true, "proof": "dpop"})).is_err());
    }
}
