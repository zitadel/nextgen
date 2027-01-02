use super::*;
use crate::jose::ZitadelClaims;
use serde_json::json;
use std::time::Duration;

fn request() -> ZitadelAuthorizeRequest {
    ZitadelAuthorizeRequest::new(Url::parse("https://issuer.test/authorize").unwrap())
}

fn answer(pairs: &[(&str, &str)]) -> ZitadelAuthorizeAnswer {
    ZitadelAuthorizeAnswer::new(
        pairs
            .iter()
            .map(|(a, b)| ((*a).to_owned(), (*b).to_owned()))
            .collect(),
    )
}

fn challenge(verifier: &str) -> String {
    ZitadelPkceStep::new(verifier).challenge()
}

#[test]
fn gives_the_challenge_of_the_rfc() {
    assert_eq!(
        challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"),
        "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
    );
}

#[test]
fn gives_the_challenge_of_each_verifier() {
    for case in json_pkce()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let verifier = case["verifier"].as_str().unwrap();
        assert_eq!(challenge(verifier), case["challenge"].as_str().unwrap());
    }
}

#[cfg(feature = "tokio")]
mod state_step {
    use super::*;

    use crate::port::ZitadelRandom;
    use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, services};

    struct NoRandom;

    impl ZitadelRandom for NoRandom {
        fn fill(&self, _: &mut [u8]) -> Result<()> {
            Err(ZitadelAuthError::config_invalid("random"))
        }
    }

    fn step_and_values() -> (ZitadelStateStep, String, String) {
        let services = services(
            ZitadelScriptedTransport::default(),
            ZitadelFixedClock::at(0),
        );
        let state = services.random_token().unwrap();
        let nonce = services.random_token().unwrap();
        let step = ZitadelStateStep::new(state.clone(), nonce.clone());
        (step, state, nonce)
    }

    #[test]
    fn random_values_differ() {
        let (_, state, nonce) = step_and_values();
        assert!(!state.is_empty() && state != nonce);
    }

    #[tokio::test]
    async fn adds_a_new_state_and_nonce_without_changing_the_request() {
        let (step, state, nonce) = step_and_values();
        let prepared = step.prepare(request()).await.unwrap();
        assert_eq!(prepared.get("state"), Some(state.as_str()));
        assert_eq!(prepared.get("nonce"), Some(nonce.as_str()));
        assert_ne!(state, nonce);
    }

    #[tokio::test]
    async fn a_security_value_cannot_be_set_again() {
        let (step, _, _) = step_and_values();
        let prepared = step.prepare(request()).await.unwrap();
        assert!(prepared.parameter("state", "x").is_err());
    }

    #[tokio::test]
    async fn an_own_parameter_is_accepted() {
        let (step, _, _) = step_and_values();
        let prepared = step.prepare(request()).await.unwrap();
        assert!(prepared.parameter("custom", "x").is_ok());
    }

    #[tokio::test]
    async fn accepts_the_state_of_the_attempt() {
        let (step, state, _) = step_and_values();
        assert!(step.accept(answer(&[("state", &state)])).await.is_ok());
    }

    #[tokio::test]
    async fn refuses_another_state() {
        let (step, _, _) = step_and_values();
        assert!(step.accept(answer(&[("state", "other")])).await.is_err());
    }

    #[tokio::test]
    async fn refuses_an_empty_state() {
        let (step, _, _) = step_and_values();
        assert!(step.accept(answer(&[("state", "")])).await.is_err());
    }

    #[tokio::test]
    async fn refuses_an_attempt_without_a_state() {
        let empty = ZitadelStateStep::new("", "");
        assert!(empty.accept(answer(&[("state", "")])).await.is_err());
    }

    #[test]
    fn fails_without_random_bytes() {
        let mut services = services(
            ZitadelScriptedTransport::default(),
            ZitadelFixedClock::at(0),
        );
        services.random = Arc::new(NoRandom);
        assert!(services.random_token().is_err());
    }

    #[test]
    fn the_scope_cannot_be_set_twice() {
        let got = request()
            .parameter("scope", "openid")
            .unwrap()
            .parameter("scope", "more");
        assert!(got.is_err());
    }
}

mod pkce_step {
    use super::*;

    #[tokio::test]
    async fn sends_the_challenge() {
        let step = ZitadelPkceStep::new("verifier");
        let prepared = step.prepare(request()).await.unwrap();
        assert_eq!(
            prepared.get("code_challenge"),
            Some(step.challenge().as_str())
        );
        assert_eq!(prepared.get("code_challenge_method"), Some("S256"));
    }

    #[tokio::test]
    async fn sends_the_s256_challenge_of_the_verifier() {
        let step = ZitadelPkceStep::new("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk");
        let prepared = step.prepare(request()).await.unwrap();
        assert_eq!(
            prepared.get("code_challenge"),
            Some("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM")
        );
    }

    #[tokio::test]
    async fn never_sends_the_verifier() {
        let step = ZitadelPkceStep::new("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk");
        let prepared = step.prepare(request()).await.unwrap();
        let sent: String = prepared
            .parameters
            .iter()
            .map(|(name, value)| format!("{name}={value}"))
            .collect::<Vec<_>>()
            .join("&");
        assert!(
            !sent.contains("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"),
            "{sent}"
        );
    }

    #[tokio::test]
    async fn refuses_an_answer_without_a_verifier() {
        let result = ZitadelPkceStep::new("").accept(answer(&[])).await;
        assert!(matches!(result, Err(ZitadelAuthError::CallbackInvalid)));
    }
}

mod issuer_step {
    use super::*;

    async fn accept(pairs: &[(&str, &str)], required: bool) -> Result<ZitadelAuthorizeAnswer> {
        let issuer: ZitadelIssuer = "https://issuer.test".parse().unwrap();
        ZitadelIssuerStep::new(issuer, required)
            .accept(answer(pairs))
            .await
    }

    #[tokio::test]
    async fn accepts_the_same_issuer() {
        let result = accept(&[("iss", "https://issuer.test")], true).await;
        assert!(result.is_ok());
    }

    #[tokio::test]
    async fn accepts_no_issuer_when_optional() {
        let result = accept(&[], false).await;
        assert!(result.is_ok());
    }

    #[tokio::test]
    async fn refuses_no_issuer_when_required() {
        let result = accept(&[], true).await;
        assert!(matches!(result, Err(ZitadelAuthError::IssuerMismatch)));
    }

    #[tokio::test]
    async fn refuses_another_issuer() {
        let result = accept(&[("iss", "https://evil.test")], false).await;
        assert!(matches!(result, Err(ZitadelAuthError::IssuerMismatch)));
    }
}

mod resource_and_assurance_steps {
    use super::*;

    #[tokio::test]
    async fn names_every_resource() {
        let resources = vec![
            "https://a.test".parse().unwrap(),
            "https://b.test".parse().unwrap(),
        ];
        let step = ZitadelResourceStep::new(resources);
        let url = step.prepare(request()).await.unwrap().url();
        assert_eq!(
            url.query_pairs().filter(|(n, _)| n == "resource").count(),
            2
        );
    }

    #[tokio::test]
    async fn asks_for_the_assurance() {
        let assurance = ZitadelAssurance::new()
            .mfa()
            .max_age(Duration::from_secs(3600));
        let step = ZitadelAssuranceStep::new(assurance, vec!["mfa".to_owned()]);
        let prepared = step.prepare(request()).await.unwrap();
        assert_eq!(prepared.get("max_age"), Some("3600"));
        assert_eq!(prepared.get("acr_values"), Some("mfa"));
    }
}

mod assurance_met {
    use super::*;

    const NOW: u64 = 10_000;

    fn met(claims: serde_json::Value) -> bool {
        let claims: ZitadelClaims = serde_json::from_value(claims).unwrap();
        ZitadelAssurance::new()
            .mfa()
            .max_age(Duration::from_secs(60))
            .check(&claims, &["mfa".to_owned()], NOW)
            .is_ok()
    }

    #[test]
    fn by_acr() {
        assert!(met(json!({"acr": "mfa", "auth_time": NOW})));
    }

    #[test]
    fn by_amr() {
        assert!(met(json!({"amr": ["mfa"], "auth_time": NOW})));
    }

    #[test]
    fn at_the_oldest_age() {
        assert!(met(json!({"acr": "mfa", "auth_time": NOW - 60})));
    }

    #[test]
    fn not_by_a_password() {
        assert!(!met(json!({"acr": "pwd", "auth_time": NOW})));
    }

    #[test]
    fn not_by_an_old_login() {
        assert!(!met(json!({"acr": "mfa", "auth_time": NOW - 3600})));
    }

    #[test]
    fn not_without_a_login_time() {
        assert!(!met(json!({"acr": "mfa"})));
    }

    #[test]
    fn by_a_named_acr() {
        let named = ZitadelAssurance::new().acr(["gold"]);
        let login: ZitadelClaims = serde_json::from_value(json!({"acr": "gold"})).unwrap();
        assert!(named.check(&login, &["mfa".to_owned()], NOW).is_ok());
    }

    #[test]
    fn not_without_any_claim() {
        let named = ZitadelAssurance::new().acr(["gold"]);
        let login: ZitadelClaims = serde_json::from_value(json!({})).unwrap();
        assert!(named.check(&login, &["mfa".to_owned()], NOW).is_err());
    }

    #[test]
    fn not_by_another_named_acr() {
        let named = ZitadelAssurance::new().acr(["x"]);
        let other: ZitadelClaims = serde_json::from_value(json!({"acr": "y"})).unwrap();
        assert!(named.check(&other, &["mfa".to_owned()], NOW).is_err());
    }
}

#[test]
fn reads_what_it_wrote() {
    let assurance = ZitadelAssurance::new()
        .mfa()
        .max_age(Duration::from_secs(300))
        .acr(["a"]);
    let raw = serde_json::to_string(&assurance).unwrap();
    let back: ZitadelAssurance = serde_json::from_str(&raw).unwrap();
    assert!(back.mfa);
    assert_eq!(back.max_age_seconds, Some(300));
    assert_eq!(back.acr, ["a"]);
}

#[test]
fn assurance_has_one_json_form() {
    let assurance = ZitadelAssurance::new()
        .mfa()
        .max_age(Duration::from_secs(300))
        .acr(["a"]);
    let raw = serde_json::to_string(&assurance).unwrap();
    assert_eq!(raw, r#"{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}"#);
    let back: ZitadelAssurance = serde_json::from_str(&raw).unwrap();
    assert_eq!(back.max_age_seconds, Some(300));
}

fn json_pkce() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "verifier": serde_json::Value::from("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"), "challenge": serde_json::Value::from("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM") }), serde_json::json!({ "verifier": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), "challenge": serde_json::Value::from("ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA") }), serde_json::json!({ "verifier": serde_json::Value::from("0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh"), "challenge": serde_json::Value::from("i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8") })]) })
}
