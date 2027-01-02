#![allow(clippy::unreadable_literal)]
use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::identifier::ZitadelIssuer;
use crate::port::{ZitadelCache as _, ZitadelHttpClient};
use crate::testkit::keys;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock, ZitadelScriptedTransport, services};
use bytes::Bytes;
use std::sync::Mutex;

/// A login server whose introspection answers with the given body.
#[derive(Clone)]
struct Introspects {
    fake: ZitadelFakeIssuer,
    answer: Arc<Mutex<Value>>,
}

#[async_trait]
impl ZitadelHttpClient for Introspects {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        if request.uri().path() != "/introspect" {
            return self.fake.send(request).await;
        }
        let body = self.answer.lock().unwrap().to_string();
        Ok(http::Response::new(Bytes::from(body)))
    }
}

fn app() -> (ZitadelAuth, Arc<Mutex<Value>>) {
    let clock = ZitadelFixedClock::at(1000);
    let answer = Arc::new(Mutex::new(json!({"active": false})));
    let server = Introspects {
        fake: ZitadelFakeIssuer::new(clock.clone()),
        answer: answer.clone(),
    };
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        (
            "ZITADEL_CLIENT_SECRET",
            "test-secret-test-secret-test-secret",
        ),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(server)
        .clock(clock)
        .build()
        .unwrap();
    (auth, answer)
}

mod introspection_refuses_inactive {
    use super::*;

    #[test]
    fn an_expectation_needs_an_audience() {
        let issuer: ZitadelIssuer = "https://issuer.test".parse().unwrap();
        let nobody = ZitadelExpectation::new(issuer, Vec::<ZitadelAudience>::new());
        let code = nobody.err().map(|e| e.code().as_str());
        assert_eq!(code, Some("config_invalid"));
    }

    #[tokio::test]
    async fn refuses_an_inactive_token() {
        let (auth, _) = app();
        let resource = auth.resource("https://api.test".parse().unwrap());
        let checked = resource.verify(&ZitadelAccessToken::new("unknown")).await;
        let code = checked.err().map(|e| e.code().as_str());
        assert_eq!(code, Some("token_invalid"));
    }
}

fn good_answer() -> Value {
    json!({"active": true, "iss": ZitadelFakeIssuer::ISSUER,
        "aud": "https://api.test", "sub": "u", "client_id": "c", "auth_time": 1000,
        "exp": 4600})
}

/// Whether the good answer passes with this field changed. A null removes it.
async fn introspected(field: &str, value: Value, ok: bool) {
    let (auth, answer) = app();
    let resource = auth.resource("https://api.test".parse().unwrap());
    let mut body = good_answer();
    body[field] = value;
    if body[field].is_null() {
        body.as_object_mut().unwrap().remove(field);
    }
    *answer.lock().unwrap() = body;
    let got = resource.verify(&ZitadelAccessToken::new("opaque")).await;
    assert_eq!(got.is_ok(), ok, "{got:?}");
}
mod introspection_needs_expiry_issuer_and_start {
    use super::*;

    #[tokio::test]
    async fn good() {
        introspected("extra", json!(1), true).await;
    }

    #[tokio::test]
    async fn an_access_token_type() {
        introspected("token_type", json!("Bearer"), true).await;
    }

    #[tokio::test]
    async fn refuses_a_token_without_exp() {
        introspected("exp", Value::Null, false).await;
    }

    #[tokio::test]
    async fn expiry_that_is_text() {
        introspected("exp", json!("never"), false).await;
    }

    #[tokio::test]
    async fn refuses_a_token_without_an_issuer() {
        introspected("iss", Value::Null, false).await;
    }

    #[tokio::test]
    async fn other_issuer() {
        introspected("iss", json!("https://other.test"), false).await;
    }

    #[tokio::test]
    async fn refuses_a_token_that_is_not_valid_yet() {
        introspected("nbf", json!(4600), false).await;
    }

    #[tokio::test]
    async fn issued_in_the_future() {
        introspected("iat", json!(4000), false).await;
    }

    #[tokio::test]
    async fn refuses_a_refresh_token_that_introspection_calls_active() {
        introspected("token_type", json!("refresh_token"), false).await;
    }

    #[tokio::test]
    async fn other_audience() {
        introspected("aud", json!("other"), false).await;
    }

    #[tokio::test]
    async fn a_cached_answer_is_checked_again() {
        let (auth, _) = app();
        let want = ZitadelExpectation::new(
            ZitadelFakeIssuer::ISSUER.parse().unwrap(),
            vec![ZitadelAudience::new("https://api.test")],
        )
        .unwrap();
        let mut early = good_answer();
        early["nbf"] = json!(4600);
        early.as_object_mut().unwrap().remove("exp");
        let hash = crate::jose::sha256(b"cached");
        let key = format!("zitadel:introspection:{}", crate::jose::encode(&hash));
        let life = Duration::from_secs(60);
        auth.services()
            .cache
            .put(&key, early.to_string().into(), life)
            .await
            .unwrap();
        let verifier = auth.remote_verifier().cache_for(life);
        let token = ZitadelAccessToken::new("cached");
        assert!(verifier.verify(&token, &want).await.is_err());
    }

    #[tokio::test]
    async fn keeps_a_positive_answer_for_the_given_time() {
        let (auth, answer) = app();
        *answer.lock().unwrap() = good_answer();
        let want = ZitadelExpectation::new(
            ZitadelFakeIssuer::ISSUER.parse().unwrap(),
            vec![ZitadelAudience::new("https://api.test")],
        )
        .unwrap();
        let verifier = auth.remote_verifier().cache_for(Duration::from_secs(60));
        let token = ZitadelAccessToken::new("opaque");
        assert!(verifier.verify(&token, &want).await.is_ok());
        *answer.lock().unwrap() = json!({"active": false});
        assert!(verifier.verify(&token, &want).await.is_ok());
    }

    #[tokio::test]
    async fn a_cache_that_is_down_only_costs_a_call() {
        let (auth, answer) = app();
        *answer.lock().unwrap() = good_answer();
        let mut services = auth.services().clone();
        services.cache = Arc::new(Down);
        let verifier = ZitadelRemoteVerifier::new(
            auth.remote_verifier().client,
            Arc::new(crate::dialect::ZitadelV5Dialect),
            services,
            60,
        )
        .cache_for(Duration::from_secs(60));
        let want = ZitadelExpectation::new(
            ZitadelFakeIssuer::ISSUER.parse().unwrap(),
            vec![ZitadelAudience::new("https://api.test")],
        )
        .unwrap();

        let got = verifier
            .verify(&ZitadelAccessToken::new("opaque"), &want)
            .await;

        assert!(got.is_ok(), "{got:?}");
    }
}

mod jwt_vectors {
    use super::*;

    fn jwt(typ: &str, claims: &str) -> ZitadelJwt {
        let header = format!(r#"{{"alg":"ES256","typ":"{typ}"}}"#);
        let header = crate::jose::encode(header.as_bytes());
        let claims = crate::jose::encode(claims.as_bytes());
        ZitadelJwt::parse(&format!("{header}.{claims}.c2ln")).unwrap()
    }

    #[tokio::test]
    async fn the_shared_tokens() {
        let vectors = json_jwt();
        let clock = ZitadelFixedClock::at(vectors["now"].as_u64().unwrap());
        let transport = ZitadelScriptedTransport::default();
        transport.answer(200, &vectors["jwks"]);
        let services = services(transport, clock);
        let keys = crate::jose::ZitadelKeySet::remote(
            "https://keys.test".parse().unwrap(),
            services.clone(),
        );
        let issuer: ZitadelIssuer = vectors["issuer"].as_str().unwrap().parse().unwrap();
        let verifier = ZitadelLocalVerifier::with_keys(
            ZitadelDiscovery::new(issuer.clone(), services.clone()),
            Arc::new(crate::jose::Keys::new(Some(keys))),
            crate::jose::ZitadelStandardAlgorithms::all(),
            Arc::new(crate::dialect::ZitadelV4Dialect),
            services,
            60,
        );
        let audience = vectors["audience"].as_str().unwrap().parse().unwrap();
        let want = ZitadelExpectation::new(issuer, [audience]).unwrap();
        for case in json_jwt()
            .pointer("/cases")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let token = ZitadelAccessToken::new(case["token"].as_str().unwrap());
            let checked = verifier.verify(&token, &want).await;
            let code = checked.err().map(|e| e.code().as_str());
            assert_eq!(code, case["error"].as_str(), "{}", case["name"]);
        }
    }

    #[test]
    fn a_type_that_is_a_number_is_refused() {
        let token =
            ZitadelJwt::parse(&keys::jws("ec", r#"{"alg":"ES256","typ":5}"#, "{}")).unwrap();
        assert!(!access_type(&token, None));
    }

    #[test]
    fn a_token_id_that_is_a_number_is_refused() {
        let token = jwt("JWT", r#"{"jti":5}"#);
        assert!(!access_type(&token, None));
    }

    #[tokio::test]
    async fn a_token_of_an_unaccepted_algorithm_asks_for_no_key() {
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), ZitadelFixedClock::at(1000));
        let issuer: ZitadelIssuer = "https://issuer.test".parse().unwrap();
        let verifier = ZitadelLocalVerifier::new(
            ZitadelDiscovery::new(issuer.clone(), services.clone()),
            crate::jose::ZitadelStandardAlgorithms::all(),
            Arc::new(crate::dialect::ZitadelV4Dialect),
            services,
            60,
        );
        let audience = "https://api.test".parse().unwrap();
        let want = ZitadelExpectation::new(issuer, [audience]).unwrap();
        let token = keys::unsigned(r#"{"alg":"XX","typ":"at+jwt"}"#, "{}");
        let checked = verifier
            .verify(&ZitadelAccessToken::new(token), &want)
            .await;
        assert!(checked.is_err());
        assert_eq!(transport.requests().len(), 0);
    }

    #[test]
    fn declared_type() {
        let token = jwt("at+jwt", "{}");
        assert!(access_type(&token, None));
    }

    #[test]
    fn declared_type_with_login_claims() {
        let token = jwt("at+jwt", r#"{"jti":"1","nonce":"n"}"#);
        assert!(access_type(&token, None));
    }

    #[test]
    fn jwt_type_with_an_id() {
        let token = jwt("JWT", r#"{"jti":"1"}"#);
        assert!(access_type(&token, None));
    }

    #[test]
    fn a_nonce_marks_an_id_token() {
        let token = jwt("JWT", r#"{"jti":"1","nonce":"n"}"#);
        assert!(!access_type(&token, None));
    }

    #[test]
    fn jwt_type_without_an_id() {
        let token = jwt("JWT", "{}");
        assert!(!access_type(&token, None));
    }

    #[test]
    fn an_authorized_party_marks_an_id_token() {
        let token = jwt("JWT", r#"{"jti":"1","azp":"a"}"#);
        assert!(!access_type(&token, None));
    }

    #[test]
    fn logout_token() {
        let token = jwt("logout+jwt", r#"{"jti":"1"}"#);
        assert!(!access_type(&token, None));
    }

    #[test]
    fn a_required_type() {
        let token = jwt("JWT", r#"{"jti":"1"}"#);
        assert!(!access_type(&token, Some("at+jwt")));
    }
}

/// A cache that is down.
struct Down;

#[async_trait]
impl crate::port::ZitadelCache for Down {
    async fn get(&self, _: &str) -> Result<Option<Bytes>> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<()> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn add_within_limit(
        &self,
        _: &str,
        _: Duration,
        _: &crate::port::ZitadelQuota,
    ) -> Result<crate::port::ZitadelAddOutcome> {
        Err(ZitadelAuthError::unavailable())
    }
}

mod an_opaque_token_for_a_resource_with_a_type {
    use super::*;

    #[tokio::test]
    async fn is_refused_even_when_introspection_is_active() {
        let (auth, answer) = app();
        *answer.lock().unwrap() = good_answer();
        let resource = auth
            .resource("https://api.test".parse().unwrap())
            .token_type("at+jwt");
        assert!(
            resource
                .verify(&ZitadelAccessToken::new("opaque"))
                .await
                .is_err()
        );
    }
}

fn json_jwt() -> serde_json::Value {
    serde_json::json!({ "audience": serde_json::Value::from("https://api.example.com"), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("RS256"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ES256"), "token": serde_json::Value::from(keys::jws("ec-1", r#"{"alg":"ES256","kid":"ec-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("v4 type JWT"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"JWT"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("expired"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1799996400,"iat":1799992800,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_expired") }), serde_json::json!({ "name": serde_json::Value::from("not yet valid"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nbf":1800003600,"sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("changed claims"), "token": serde_json::Value::from(keys::reclaimed(&keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#), r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"eve"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong key"), "token": serde_json::Value::from(keys::jws("other-rsa", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong issuer"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://evil.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong audience"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":"https://other.example.com","client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("ID token"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"JWT"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nonce":"n","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("logout token"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("no algorithm"), "token": serde_json::Value::from(keys::unsigned(r#"{"alg":"none","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("public key as HMAC secret"), "token": serde_json::Value::from(keys::hmac_of_public_key("rsa-1", r#"{"alg":"HS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("not a token"), "token": serde_json::Value::from("abc"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("strict baseline"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("crit that is null"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt","crit":null}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("alg in upper case"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"kid":"ec-strict","typ":"at+jwt","ALG":"ES256"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("padded signature"), "token": serde_json::Value::from(format!("{}==", keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#))), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("line break in the signature"), "token": serde_json::Value::from(keys::broken(&keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#))), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("unused bits set in the signature"), "token": serde_json::Value::from(keys::unused_bits(&keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#))), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is a string"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":"1"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("iat that is a string"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":"1","iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("four parts"), "token": serde_json::Value::from(format!("{}.AAAA", keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#))), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is null"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":null}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("expired and wrong audience"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://other.example.com"],"client_id":"app","exp":1799996400,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_expired") }), serde_json::json!({ "name": serde_json::Value::from("typ that is a number"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":5}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("typ that is a list"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":["at+jwt"]}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("empty kid"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("empty token ID"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"JWT"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("PS256"), "token": serde_json::Value::from(keys::jws("rsa-pss", r#"{"alg":"PS256","kid":"rsa-pss","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("exp that is too large"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1e+300,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is too large"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, r#"{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":10000000000000000000}"#)), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("byte order mark before the claims"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, b"\xEF\xBB\xBF{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\"}")), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("claims that are not UTF-8"), "token": serde_json::Value::from(keys::jws("ec-strict", r#"{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}"#, b"{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\",\"x\":\"\xFF\"}")), "error": serde_json::Value::from("token_invalid") })]), "issuer": serde_json::Value::from("https://zitadel.example.com"), "jwks": serde_json::json!({ "keys": serde_json::Value::Array(vec![keys::jwk_with("rsa-1", keys::jwk_with("rsa-1", serde_json::json!({ "use": serde_json::Value::from("sig"), "kid": serde_json::Value::from("rsa-1"), "alg": serde_json::Value::from("RS256") }))), keys::jwk_with("ec-1", keys::jwk_with("ec-1", serde_json::json!({ "use": serde_json::Value::from("sig"), "kid": serde_json::Value::from("ec-1"), "alg": serde_json::Value::from("ES256") }))), keys::jwk_with("ec-strict", keys::jwk_with("ec-strict", serde_json::json!({ "kid": serde_json::Value::from("ec-strict"), "alg": serde_json::Value::from("ES256"), "use": serde_json::Value::from("sig") }))), keys::jwk_with("rsa-pss", keys::jwk_with("rsa-pss", serde_json::json!({ "kid": serde_json::Value::from("rsa-pss"), "alg": serde_json::Value::from("PS256"), "use": serde_json::Value::from("sig") })))]) }), "now": serde_json::Value::from(1800000000) })
}
