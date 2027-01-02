#![allow(clippy::unreadable_literal)]
use super::*;
use crate::failure::ZitadelErrorCode;

fn secret(c: char) -> ZitadelSecret {
    ZitadelSecret::new(c.to_string().repeat(32))
}

fn sealer(secrets: &[ZitadelSecret]) -> ZitadelSealer {
    ZitadelSealer::new(secrets).unwrap()
}

fn sealed() -> String {
    sealer(&[secret('a')]).seal("session", b"data").unwrap()
}

fn rotated() -> ZitadelSealer {
    sealer(&[secret('b'), secret('a')])
}

mod sealer_rotation_and_purpose {
    use super::*;

    #[test]
    fn opens_what_it_sealed_also_after_a_new_first_secret() {
        assert_eq!(rotated().open("session", &sealed()).unwrap(), b"data");
    }

    #[test]
    fn refuses_another_purpose() {
        assert!(rotated().open("attempt", &sealed()).is_err());
    }

    #[test]
    fn refuses_another_secret() {
        assert!(sealer(&[secret('b')]).open("session", &sealed()).is_err());
    }

    #[test]
    fn refuses_a_changed_value() {
        let mut tampered = sealed().into_bytes();
        let middle = tampered.len() / 2;
        tampered[middle] ^= 1;
        let tampered = String::from_utf8(tampered).unwrap();
        assert!(rotated().open("session", &tampered).is_err());
    }

    #[test]
    fn refuses_a_change_another_purpose_another_secret_and_junk() {
        let mut tampered = sealed().into_bytes();
        let middle = tampered.len() / 2;
        tampered[middle] ^= 1;
        let tampered = String::from_utf8(tampered).unwrap();
        assert!(rotated().open("session", &tampered).is_err());
        assert!(rotated().open("attempt", &sealed()).is_err());
        assert!(sealer(&[secret('b')]).open("session", &sealed()).is_err());
        assert!(rotated().open("session", "!!").is_err());
    }

    #[test]
    fn refuses_nothing() {
        assert!(rotated().open("session", "").is_err());
    }

    #[test]
    fn refuses_no_base64() {
        assert!(rotated().open("session", "!!").is_err());
    }

    #[test]
    fn refuses_a_value_that_is_too_short() {
        assert!(rotated().open("session", "AQ").is_err());
    }
}

mod sealer_needs_long_secrets {
    use super::*;

    #[test]
    fn refuses_the_secrets_when_none_is_given() {
        let error = ZitadelSealer::new(&[]).unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
    }

    #[test]
    fn refuses_the_secrets_when_one_is_short() {
        let error = ZitadelSealer::new(&[ZitadelSecret::new("short")]).unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
    }
}

#[test]
fn opens_the_value_sealed_for() {
    let vectors = json_cookie();
    let text = |v: &serde_json::Value| v.as_str().unwrap().to_owned();
    let sealer = sealer(&[ZitadelSecret::new(text(&vectors["secret"]))]);
    let cases = json_cookie()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone();
    assert_ne!(cases.len(), 0);
    for case in cases {
        let opened = sealer
            .open(&text(&case["purpose"]), &text(&case["sealed"]))
            .unwrap();
        assert_eq!(opened, text(&case["plaintext"]).into_bytes());
    }
}

fn json_cookie() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "plaintext": serde_json::Value::from("{\"sub\":\"ada\"}"), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66") }), serde_json::json!({ "plaintext": serde_json::Value::from(""), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef"), "names": serde_json::json!({ "session": serde_json::Value::from("__Host-zitadel-session"), "chunk": serde_json::Value::from("__Host-zitadel-session.{1..9}"), "attempt": serde_json::Value::from("__Host-zitadel-attempt"), "logout": serde_json::Value::from("__Host-zitadel-logout") }), "chunkSize": serde_json::Value::from(4000), "maxChunks": serde_json::Value::from(9), "loopbackDropsPrefix": serde_json::Value::Bool(true), "purposes": serde_json::Value::Array(vec![serde_json::Value::from("session"), serde_json::Value::from("session-id"), serde_json::Value::from("attempt"), serde_json::Value::from("logout"), serde_json::Value::from("renewal"), serde_json::Value::from("service-token"), serde_json::Value::from("mcp-question"), serde_json::Value::from("mcp-client"), serde_json::Value::from("dpop-nonce")]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("session"), "purpose": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV"), "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "server_session_id": serde_json::Value::from("z1"), "team": serde_json::Value::from("acme"), "auth_time": serde_json::Value::from(1700000000), "acr": serde_json::Value::from("mfa"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd"), serde_json::Value::from("mfa")]), "claims": serde_json::json!({ "sub": serde_json::Value::from("ada") }), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }) }), serde_json::json!({ "name": serde_json::Value::from("login attempts"), "purpose": serde_json::Value::from("attempt"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX"), "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("openid"), serde_json::Value::from("offline_access")]), "created_at": serde_json::Value::from(1700000000), "team": serde_json::Value::from("acme"), "assurance": serde_json::json!({ "mfa": serde_json::Value::Bool(true), "maxAgeSeconds": serde_json::Value::from(300), "acrValues": serde_json::Value::Array(vec![serde_json::Value::from("mfa")]) }) })]) })]) })
}
