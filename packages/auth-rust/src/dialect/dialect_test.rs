#![allow(clippy::unreadable_literal)]
use super::*;
use crate::credential::ZitadelAccessToken;
use crate::failure::ZitadelErrorCode;
use serde_json::{Value, json};

fn claims(value: Value) -> ZitadelClaims {
    serde_json::from_value(value).unwrap()
}

fn v4(value: Value) -> ZitadelPrincipal {
    ZitadelV4Dialect.principal(&claims(value)).unwrap()
}

fn team(name: &str) -> ZitadelTeamId {
    name.parse().unwrap()
}

fn role(name: &str) -> ZitadelRole {
    name.parse().unwrap()
}

fn kind(value: Value) -> ZitadelPrincipalKind {
    v4(value).kind
}

mod v4_principal {
    use super::*;

    fn person() -> ZitadelPrincipal {
        let mut p = v4(json!({
            "sub": "u", "client_id": "app", "auth_time": 1, "scope": "a b",
            "act": {"sub": "support"}, "urn:zitadel:iam:user:resourceowner:id": "t1",
            "urn:zitadel:iam:org:project:roles": {"admin": {"t1": "x.com"}},
            "urn:zitadel:iam:org:project:999:roles": {"owner": {"t1": "x.com"}},
        }));
        p.token = Some(ZitadelAccessToken::new("secret-token"));
        p
    }

    #[test]
    fn is_a_user() {
        assert_eq!(person().kind, ZitadelPrincipalKind::User);
    }

    #[test]
    fn has_the_team_of_its_owner() {
        assert_eq!(person().team, Some(team("t1")));
    }

    #[test]
    fn has_its_scopes() {
        assert!(person().has_scope(&"b".parse().unwrap()));
    }

    #[test]
    fn names_who_acts() {
        let p = person();
        assert_eq!(p.actor.as_ref().map(ZitadelUserId::as_str), Some("support"));
    }

    #[test]
    fn has_a_role_in_its_team() {
        assert!(person().has_role(&role("admin"), Some(&team("t1"))));
    }

    #[test]
    fn has_a_role_without_a_named_team() {
        assert!(person().has_role(&role("admin"), None));
    }

    #[test]
    fn has_no_role_in_another_team() {
        assert!(!person().has_role(&role("admin"), Some(&team("t2"))));
    }

    #[test]
    fn has_no_role_of_another_project() {
        assert!(!person().has_role(&role("owner"), None));
    }

    #[test]
    fn shows_no_token() {
        let p = person();
        let out = format!("{p:?} {p:#?} {}", serde_json::to_string(&p).unwrap());
        assert!(!out.contains("secret-token"), "{out}");
    }

    #[test]
    fn serializes_no_claims() {
        let raw = serde_json::to_string(&person()).unwrap();
        assert!(!raw.contains("\"claims\""), "{raw}");
    }

    #[test]
    fn reads_roles_with_their_organizations() {
        let p = v4(json!({
            "sub": "u", "auth_time": 10, "scope": "a b", "act": {"sub": "boss"},
            "urn:zitadel:iam:user:resourceowner:id": "t1",
            "urn:zitadel:iam:org:project:roles": {"admin": {"t2": "x"}},
        }));
        assert_eq!(p.kind, ZitadelPrincipalKind::User);
        assert_eq!(p.team, Some(team("t1")));
        assert_eq!(p.actor.as_ref().map(ZitadelUserId::as_str), Some("boss"));
        assert!(p.has_role(&role("admin"), Some(&team("t2"))));
        assert!(!p.has_role(&role("admin"), Some(&team("t1"))));
        assert!(!p.has_role(&role("admin"), p.team.as_ref()));
        assert!(p.has_scope(&"b".parse().unwrap()));
    }

    #[test]
    fn reads_no_role_of_another_project_and_keeps_the_token_out_of_the_json() {
        let mut p = v4(json!({
            "sub": "u", "urn:zitadel:iam:org:project:999:roles": {"owner": {"t1": "x"}},
        }));
        p.token = Some(ZitadelAccessToken::new("secret-token"));
        assert!(!p.has_role(&role("owner"), None));
        assert!(!serde_json::to_string(&p).unwrap().contains("secret-token"));
    }
}

mod service_is_never_taken_for_a_user {
    use super::*;

    #[test]
    fn a_client_that_is_its_own_subject() {
        let claims = json!({"sub": "job", "client_id": "job", "auth_time": 1});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }

    #[test]
    fn a_client_without_a_login() {
        let claims = json!({"sub": "123", "client_id": "job"});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }

    #[test]
    fn a_token_without_a_subject_is_refused() {
        let error = ZitadelV4Dialect.principal(&claims(json!({}))).unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::TokenInvalid);
    }

    #[test]
    fn knows_a_service_token_and_refuses_a_token_without_a_subject() {
        assert_eq!(
            kind(json!({"sub": "s", "client_id": "s"})),
            ZitadelPrincipalKind::Service
        );
        let error = ZitadelV4Dialect.principal(&claims(json!({}))).unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::TokenInvalid);
    }

    #[test]
    fn takes_each_set_of_claims_for_a_service() {
        for value in [
            json!({"sub": "job", "client_id": "job", "auth_time": 1}),
            json!({"sub": "123", "client_id": "job"}),
        ] {
            assert_eq!(kind(value), ZitadelPrincipalKind::Service);
        }
    }
}

mod scopes {
    use super::*;

    fn v4_scopes() -> Vec<String> {
        let idp: ZitadelIdpId = "entra".parse().unwrap();
        let projects = ["7".parse().unwrap()];
        ZitadelV4Dialect
            .scopes(Some(&team("acme")), Some(&idp), &projects)
            .iter()
            .map(|s| s.as_str().to_owned())
            .collect()
    }

    #[test]
    fn v4_names_the_team() {
        assert!(v4_scopes().contains(&"urn:zitadel:iam:org:id:acme".to_owned()));
    }

    #[test]
    fn v4_names_the_identity_provider() {
        assert!(v4_scopes().contains(&"urn:zitadel:iam:org:idp:id:entra".to_owned()));
    }

    #[test]
    fn v4_names_the_project() {
        assert!(v4_scopes().contains(&"urn:zitadel:iam:org:project:id:7:aud".to_owned()));
    }

    #[test]
    fn adds_no_scope_on_v5_without_a_team() {
        assert_eq!(ZitadelV5Dialect.scopes(None, None, &[]).len(), 0);
    }

    #[test]
    fn v5_names_the_team() {
        let got = ZitadelV5Dialect.scopes(Some(&team("t")), None, &[]);
        assert_eq!(got[0].as_str(), "team:t");
    }

    #[test]
    fn builds_the_scopes_of_a_team_a_provider_and_a_project() {
        let scopes = v4_scopes();
        assert!(scopes.contains(&"urn:zitadel:iam:org:id:acme".to_owned()));
        assert!(scopes.contains(&"urn:zitadel:iam:org:idp:id:entra".to_owned()));
        assert!(scopes.contains(&"urn:zitadel:iam:org:project:id:7:aud".to_owned()));
    }
}

mod v5_principal {
    use super::*;

    fn person() -> ZitadelPrincipal {
        let value = json!({"sub": "u", "sid": "s", "team_id": "t", "roles": ["admin"]});
        ZitadelV5Dialect.principal(&claims(value)).unwrap()
    }

    #[test]
    fn has_its_role_in_its_team() {
        assert!(person().has_role(&role("admin"), Some(&team("t"))));
    }

    #[test]
    fn is_a_user() {
        assert_eq!(person().kind, ZitadelPrincipalKind::User);
    }

    #[test]
    fn uses_team_claims_and_scopes() {
        let got = ZitadelV5Dialect.scopes(Some(&team("t")), None, &[]);
        assert_eq!(got.len(), 1);
        assert_eq!(got[0].as_str(), "team:t");
        assert!(person().has_role(&role("admin"), Some(&team("t"))));
    }
}

mod expectation {
    use super::*;

    fn issuer() -> ZitadelIssuer {
        "https://i.test".parse().unwrap()
    }

    fn passes(mut value: Value) -> bool {
        let want = ZitadelExpectation::new(issuer(), ["a".parse().unwrap()]).unwrap();
        let audiences: Vec<_> = want
            .audiences()
            .iter()
            .map(ZitadelAudience::as_str)
            .collect();
        value["exp"] = json!(100);
        claims(value)
            .check(want.issuer().as_str(), &audiences, 0, 0)
            .is_ok()
    }

    #[test]
    fn matches_one_audience() {
        assert!(passes(json!({"iss": "https://i.test", "aud": "a"})));
    }

    #[test]
    fn matches_one_of_more_audiences() {
        assert!(passes(json!({"iss": "https://i.test", "aud": ["x", "a"]})));
    }

    #[test]
    fn matches_another_audience() {
        assert!(!passes(json!({"iss": "https://i.test", "aud": "a/"})));
    }

    #[test]
    fn matches_another_issuer() {
        assert!(!passes(json!({"iss": "https://i.test/", "aud": "a"})));
    }

    #[test]
    fn matches_no_audience() {
        assert!(!passes(json!({"iss": "https://i.test"})));
    }

    #[test]
    fn needs_an_issuer_and_an_audience() {
        let none = ZitadelExpectation::new(issuer(), []).unwrap_err();
        assert_eq!(none.code(), ZitadelErrorCode::ConfigInvalid);
    }
}

mod a_signed_v4_token_is_a_user_only_with_the_application_in_its_audience {
    use super::*;

    #[test]
    fn reads_person() {
        let claims = json!({"sub": "1", "client_id": "2", "aud": ["9", "2", "7"]});
        assert_eq!(kind(claims), ZitadelPrincipalKind::User);
    }

    #[test]
    fn reads_machine() {
        let claims = json!({"sub": "3", "client_id": "job", "aud": ["7"]});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }

    #[test]
    fn reads_no_audience() {
        let claims = json!({"sub": "1", "client_id": "2"});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }

    #[test]
    fn reads_own_name_is_the_subject() {
        let claims = json!({"sub": "job", "client_id": "job", "aud": ["job"]});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }

    #[test]
    fn reads_no_client_id_and_no_login() {
        let claims = json!({"sub": "1", "aud": ["7"]});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }
}

mod an_introspected_machine_is_not_a_user {
    use super::*;

    #[test]
    fn reads_machine() {
        let claims = json!({"sub": "3", "client_id": "job", "username": "job",
            "amr": ["pwd"], "auth_time": 1_700_000_000});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }

    #[test]
    fn reads_person() {
        let claims = json!({"sub": "1", "client_id": "2@shop", "username": "ada",
            "amr": ["pwd"], "auth_time": 1_700_000_000});
        assert_eq!(kind(claims), ZitadelPrincipalKind::User);
    }

    #[test]
    fn reads_session() {
        let claims = json!({"sub": "1", "client_id": "ada", "username": "ada", "sid": "s"});
        assert_eq!(kind(claims), ZitadelPrincipalKind::User);
    }

    #[test]
    fn reads_a_subject_with_a_session() {
        let claims = json!({"sub": "job", "client_id": "job", "sid": "s",
            "amr": ["pwd"], "auth_time": 1_700_000_000});
        assert_eq!(kind(claims), ZitadelPrincipalKind::Service);
    }
}

mod v5_tells_a_person_without_a_session {
    use super::*;

    fn read(value: serde_json::Value) -> ZitadelPrincipalKind {
        ZitadelV5Dialect.principal(&claims(value)).unwrap().kind
    }

    #[test]
    fn reads_a_delegation() {
        let given = json!({"sub": "1", "client_id": "app", "aud": ["https://api.example.com"],
            "delegation_id": "d"});
        assert_eq!(read(given), ZitadelPrincipalKind::User);
    }

    #[test]
    fn reads_a_token_for_the_client() {
        let given = json!({"sub": "1", "client_id": "app", "aud": ["app"]});
        assert_eq!(read(given), ZitadelPrincipalKind::User);
    }

    #[test]
    fn reads_a_machine() {
        for given in [
            json!({"sub": "app", "client_id": "app", "aud": ["app"]}),
            json!({"sub": "app", "client_id": "app", "delegation_id": "d"}),
            json!({"sub": "1", "client_id": "app", "aud": ["https://api.example.com"]}),
            json!({"sub": "1", "client_id": "app", "delegation_id": ""}),
        ] {
            assert_eq!(read(given), ZitadelPrincipalKind::Service);
        }
    }

    #[test]
    fn v4_ignores_a_delegation() {
        let given = json!({"sub": "1", "client_id": "app", "delegation_id": "d"});
        assert_eq!(kind(given), ZitadelPrincipalKind::Service);
    }
}

#[test]
fn role_vectors() {
    for case in json_roles()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let name = &case["name"];
        let given = claims(case["claims"].clone());
        let p = if case["dialect"] == "v5" {
            ZitadelV5Dialect.principal(&given)
        } else {
            ZitadelV4Dialect.principal(&given)
        }
        .unwrap();
        assert_eq!(
            serde_json::to_value(p.kind).unwrap(),
            case["kind"],
            "{name}"
        );
        let own = p.team.as_ref().map_or("", ZitadelTeamId::as_str);
        assert_eq!(own, case["team"].as_str().unwrap(), "{name}");
        let roles = case["roles"].as_object().unwrap();
        for (held, teams) in roles {
            for in_team in teams.as_array().unwrap() {
                let in_team = team(in_team.as_str().unwrap());
                assert!(p.has_role(&role(held), Some(&in_team)), "{name}");
                for extra in p.roles(Some(&in_team)) {
                    let listed = roles[extra.as_str()].as_array().unwrap();
                    assert!(listed.iter().any(|t| t == in_team.as_str()), "{name}");
                }
            }
        }
        if roles.is_empty() {
            assert!(p.roles(p.team.as_ref()).is_empty(), "{name}");
        }
    }
}

#[test]
fn every_case_has_no_other_role() {
    for case in json_roles()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let given = claims(case["claims"].clone());
        let p = if case["dialect"] == "v5" {
            ZitadelV5Dialect.principal(&given)
        } else {
            ZitadelV4Dialect.principal(&given)
        }
        .unwrap();
        let roles = case["roles"].as_object().unwrap();
        for teams in roles.values() {
            for in_team in teams.as_array().unwrap() {
                let in_team = team(in_team.as_str().unwrap());
                for held in p.roles(Some(&in_team)) {
                    let listed = roles[held.as_str()].as_array().unwrap();
                    assert!(listed.iter().any(|t| t == in_team.as_str()));
                }
            }
        }
    }
}

fn json_roles() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("v4 user"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("1"), "client_id": serde_json::Value::from("2@shop"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd")]), "urn:zitadel:iam:user:resourceowner:id": serde_json::Value::from("acme"), "urn:zitadel:iam:org:project:roles": serde_json::json!({ "admin": serde_json::json!({ "acme": serde_json::Value::from("acme.example.com") }), "reader": serde_json::json!({ "other": serde_json::Value::from("other.example.com") }) }) }), "kind": serde_json::Value::from("user"), "team": serde_json::Value::from("acme"), "roles": serde_json::json!({ "admin": serde_json::Value::Array(vec![serde_json::Value::from("acme")]), "reader": serde_json::Value::Array(vec![serde_json::Value::from("other")]) }) }), serde_json::json!({ "name": serde_json::Value::from("v4 token without login claims"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("1"), "client_id": serde_json::Value::from("2@shop") }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("v4 introspected machine"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("3"), "client_id": serde_json::Value::from("job"), "username": serde_json::Value::from("job"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd")]), "auth_time": serde_json::Value::from(1700000000) }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("client credentials"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("job"), "client_id": serde_json::Value::from("job"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd")]) }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("v4 signed token of a person"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("1"), "client_id": serde_json::Value::from("2"), "aud": serde_json::Value::Array(vec![serde_json::Value::from("9"), serde_json::Value::from("2"), serde_json::Value::from("7")]) }), "kind": serde_json::Value::from("user"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("v4 signed token of a machine"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("3"), "client_id": serde_json::Value::from("job"), "aud": serde_json::Value::Array(vec![serde_json::Value::from("7")]) }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("v4 personal access token"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("405716508086960131"), "aud": serde_json::Value::Array(vec![serde_json::Value::from("405716530299404291"), serde_json::Value::from("405716530249072643")]) }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("v4 jwt-bearer machine"), "dialect": serde_json::Value::from("v4"), "claims": serde_json::json!({ "sub": serde_json::Value::from("405716508086960131"), "client_id": serde_json::Value::from("api-user"), "username": serde_json::Value::from("api-user"), "aud": serde_json::Value::Array(vec![serde_json::Value::from("405716530249072643")]), "auth_time": serde_json::Value::from(1798321896) }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) }), serde_json::json!({ "name": serde_json::Value::from("v5 user with roles"), "dialect": serde_json::Value::from("v5"), "claims": serde_json::json!({ "sub": serde_json::Value::from("u1"), "client_id": serde_json::Value::from("app"), "sid": serde_json::Value::from("z1"), "team_id": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("reader")]) }), "kind": serde_json::Value::from("user"), "team": serde_json::Value::from("acme"), "roles": serde_json::json!({ "admin": serde_json::Value::Array(vec![serde_json::Value::from("acme")]), "reader": serde_json::Value::Array(vec![serde_json::Value::from("acme")]) }) }), serde_json::json!({ "name": serde_json::Value::from("v5 service"), "dialect": serde_json::Value::from("v5"), "claims": serde_json::json!({ "sub": serde_json::Value::from("svc"), "client_id": serde_json::Value::from("svc"), "team_id": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("writer")]) }), "kind": serde_json::Value::from("service"), "team": serde_json::Value::from("acme"), "roles": serde_json::json!({ "writer": serde_json::Value::Array(vec![serde_json::Value::from("acme")]) }) }), serde_json::json!({ "name": serde_json::Value::from("v5 person with its client in the audience"), "dialect": serde_json::Value::from("v5"), "claims": serde_json::json!({ "sub": serde_json::Value::from("svc-id"), "client_id": serde_json::Value::from("job"), "aud": serde_json::Value::Array(vec![serde_json::Value::from("job")]) }), "kind": serde_json::Value::from("user"), "team": serde_json::Value::from(""), "roles": serde_json::json!({}) })]) })
}

mod custom_claims {
    use super::*;
    use serde::Deserialize;

    #[derive(Debug, PartialEq, Deserialize)]
    struct Tenant {
        name: String,
        tier: u8,
    }

    fn caller() -> ZitadelPrincipal {
        v4(json!({
            "sub": "u",
            "https://example.com/tenant": {"name": "acme", "tier": 2},
            "https://example.com/flags": ["beta"],
            "https://example.com/bad": {"name": 7},
        }))
    }

    #[test]
    fn reads_a_typed_claim() {
        let tenant: Option<Tenant> = caller().claim("https://example.com/tenant").unwrap();
        assert_eq!(
            tenant,
            Some(Tenant {
                name: "acme".to_owned(),
                tier: 2,
            })
        );
    }

    #[test]
    fn reads_a_list_claim() {
        let flags: Option<Vec<String>> = caller().claim("https://example.com/flags").unwrap();
        assert_eq!(flags, Some(vec!["beta".to_owned()]));
    }

    #[test]
    fn a_missing_claim_is_none() {
        let missing: Option<Tenant> = caller().claim("https://example.com/none").unwrap();
        assert_eq!(missing, None);
    }

    #[test]
    fn a_claim_of_another_shape_is_an_error() {
        let result: std::result::Result<Option<Tenant>, _> =
            caller().claim("https://example.com/bad");
        assert!(result.is_err());
    }
}

mod roles_without_a_name_or_a_team {
    use super::*;

    #[test]
    fn a_role_of_a_token_without_a_team_never_passes() {
        let p = ZitadelV5Dialect
            .principal(&claims(
                json!({"sub": "u", "auth_time": 1, "roles": ["admin"]}),
            ))
            .unwrap();
        assert!(!p.has_role(&role("admin"), None));
        assert!(!p.has_role(&role("admin"), Some(&team("t"))));
    }

    #[test]
    fn an_empty_role_name_never_passes() {
        let p = ZitadelV5Dialect
            .principal(&claims(
                json!({"sub": "u", "auth_time": 1, "team_id": "t", "roles": ["", "admin"]}),
            ))
            .unwrap();
        assert!(!p.has_role(&ZitadelRole::new(""), None));
        assert!(!p.has_role(&ZitadelRole::new(""), Some(&team("t"))));
        assert!(p.has_role(&role("admin"), None));
    }

    #[test]
    fn an_empty_team_name_is_no_team() {
        let p = v4(json!({
            "sub": "u", "auth_time": 1,
            "urn:zitadel:iam:org:project:roles": {"admin": {"": "x"}},
        }));
        assert!(!p.has_role(&role("admin"), None));
    }

    #[test]
    fn an_empty_scope_is_never_in_the_token() {
        let p = v4(json!({"sub": "u", "auth_time": 1, "scope": ["a", ""]}));
        assert!(!p.has_scope(&ZitadelScope::new("")));
        assert!(p.has_scope(&"a".parse().unwrap()));
    }
}
