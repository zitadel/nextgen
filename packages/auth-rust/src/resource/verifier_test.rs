use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::identifier::ZitadelIssuer;
use crate::port::{ZitadelCache as _, ZitadelHttpClient};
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
    async fn an_inactive_token() {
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
    async fn without_expiry() {
        introspected("exp", Value::Null, false).await;
    }

    #[tokio::test]
    async fn expiry_that_is_text() {
        introspected("exp", json!("never"), false).await;
    }

    #[tokio::test]
    async fn without_issuer() {
        introspected("iss", Value::Null, false).await;
    }

    #[tokio::test]
    async fn other_issuer() {
        introspected("iss", json!("https://other.test"), false).await;
    }

    #[tokio::test]
    async fn not_yet_valid() {
        introspected("nbf", json!(4600), false).await;
    }

    #[tokio::test]
    async fn issued_in_the_future() {
        introspected("iat", json!(4000), false).await;
    }

    #[tokio::test]
    async fn a_refresh_token() {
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
        let vectors = crate::vectors::load("jwt.json");
        let clock = ZitadelFixedClock::at(vectors["now"].as_u64().unwrap());
        let transport = ZitadelScriptedTransport::default();
        transport.answer(200, &vectors["jwks"]);
        let services = services(transport, clock);
        let keys = ZitadelKeySet::remote("https://keys.test".parse().unwrap(), services.clone());
        let issuer: ZitadelIssuer = vectors["issuer"].as_str().unwrap().parse().unwrap();
        let verifier = ZitadelLocalVerifier::with_keys(
            ZitadelDiscovery::new(issuer.clone(), services.clone()),
            Arc::new(tokio::sync::OnceCell::new_with(Some(keys))),
            crate::jose::ZitadelStandardAlgorithms::all(),
            Arc::new(crate::dialect::ZitadelV4Dialect),
            services,
            60,
        );
        let audience = vectors["audience"].as_str().unwrap().parse().unwrap();
        let want = ZitadelExpectation::new(issuer, [audience]).unwrap();
        for case in crate::vectors::cases("jwt.json", "cases") {
            let token = ZitadelAccessToken::new(case["token"].as_str().unwrap());
            let checked = verifier.verify(&token, &want).await;
            let code = checked.err().map(|e| e.code().as_str());
            assert_eq!(code, case["error"].as_str(), "{}", case["name"]);
            case.passed();
        }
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
}
