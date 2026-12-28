#![allow(clippy::unreadable_literal)]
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
        let vectors = json_jwt();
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

fn json_jwt() -> serde_json::Value {
    serde_json::json!({ "audience": serde_json::Value::from("https://api.example.com"), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("RS256"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ES256"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLTEiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.tK695EuLDt43C_WLGFkudOYUlmKdQKeni8w-yZ7hw2l1_sg20c24rQXixoVzfXG-uVF0ZR6uFZs3pV8v5MXLFQ"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("v4 type JWT"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.MHaHi5OB-pOhWsTM3lJ0t-soiusMvyVDYJWuMnUh_yzRf-5MtVV78DqfvGB4cvsI3CMQqXSPOycXvC0s6LUAk7Ob8DOr1H9VlXxOaTMokRFf46yje4MeTxNRzh9oMfd0cxBnQ-TztDfjRDGxWMdelXNT1LIjJOYW8fDVmWlLUyXehjgeo_HNZ-TEXMtlnDNL9WIvUv_4KH_nnHC55kTtBKjzPm_xUlS_1xSC_Islhp8vQPBe_eCLIRUWPSwZbbGsObxGHufJkRSpPfuVg6GVDVj-UPad4HflxQ55jjCykVlkWXCnksWSQHQ0FeiAhvIQrDn7oQDIGLU9Ti1pli6-Fw"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("expired"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTI4MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.mn0vLDaWdEL8naotS4qekD9qADaJcs6KmYV57RMAmLw7BeEFp8vKOHOcgLD-aBalxTmGsEyjiIqZsAHrUrQjo7dyVj1_y6FuvIEOIqqHHAe96N0k_lj7fhKWWMcEJdX5NQYrsEWsigqScQ-0-h4ecLGZrpro2xoVQ9m6tfgxnsUxHS8mDvVnfKreEH58DNKcavoNOIZ3PYYaYZM5nbpRUAthw88iIGe4WXWpyBL0vmrpKFSg40-KSQqquJSfeqY3HNDJEpIqni_1BsBEFnA4EuZjWsG5j4PaCv3A7pwdXmFTYGnB66wFYe_6f6ZJYf93H9tf__fQgmwgS69_6HlNug"), "error": serde_json::Value::from("token_expired") }), serde_json::json!({ "name": serde_json::Value::from("not yet valid"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibmJmIjoxODAwMDAzNjAwLCJzdWIiOiJhZGEifQ.Gc235ZhxkDAE9x2YtudtROajqx-OxV5Jl7ASWRsU2h-utEdCyBguMtl7wFuPxf4z5UauPRBhFsaOAfu3D38YtFaAZ0njI0j61uq_PC6f5_E1a8laeYAXsnZZHdufgRVMFeBZyUDfzGKg4P07oiXKGgFcUM5fe93EISrJZ1W-IhVJNMEoYs-GL7vX4Bh6BClifL8Ur9_syB8pan4LqAcbkL4HgZ4LWXKpBy_W3o-NwtKmqfJtnbGRNnOrXKiX2gEnR2823ForaEzlDEOISgMM-G0nqWREherhglREr9rf6D2jx0DiXcxIXKZ4Y0v-p0JOWaiQE8jLDJaW8B85_u66qQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("changed claims"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiZXZlIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong key"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.RoPTK5Fc_tjRyB3S1vJtKbqC4DYQNelZqjcs5fCwMVmfwykXOBQw406BZmGQgHFWKeuRJGycwV3PjoiCzL5myGmuNtfHuudN-hvNRflrtHbFgHbF0hPSBj2oFZM7hwQnsQYNaWhhKIQgvAZEQErKDXcHSydEapzp5Pa-ArnmQ_LBLezoxVVxqVI_jr22Gt666v489H9P4wpZZ_NtjbSmMmJL9t0vPLhmPArQeQTOJX4kZ49XRgcdTxx2kRQweBzfC6FFQ7knLGzcgIw73J9JmzuKxzpS_AQD75Oh-FG0khQzA2cmBUxFnFNqD-RzvrUfXlmw5_GhwGZnieAxo6lJdA"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong issuer"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dR4KE7nRf_88Rw9K_FyRr_v0Tq07kZ-hlT9F8cYcT0dvDTJUK7MIomz1YImQHsq1KiDzm7AzOK1kq6yKDUpZrNMChxoMyF3XVarCu0t3owYzoREug94BDw_s1udPPalmXwG9MzDuuSbkyd-TS-KlYa8wP8DPOiOcvvxkqbK8hvkh6cT-p2Qv4n0cPIl8I-U3k9NP1MrFDK4OsXHQtxfb8XEjBI3cprs1c5-4OeJKjAbv_lx49LBQibesRBCDbaogQWSNzlhr79dP17i7KvY6s0GnEIXshpzwtd0lnBVgv3wISPSLUfsLKaBim4O0UlTGeBybj1u14DBA3SPw2Sx7Cg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong audience"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJodHRwczovL290aGVyLmV4YW1wbGUuY29tIiwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ZI4_56ZwlmiTgBdAWi778Y9uWZkRO7BOIO2sf_UE0ln_PhAOf5vpts4VnqqB8oVKPgF4wZjjEElQzW_TiOFj47VVAVMw_OAXYfRkqXGh6pnfBWD9h3bm2X4LaR8-Fy-n8-9yN5f-RI7D73cu5Ji8X6yPO2fRnE9SEJEz7t7y6kKHfdy2IToSbjFswx9okZBE1t7z5UZ0GHWib-7esvGUb5onENIoHkmXXBZ4raK2xgH4olzf0YiBbHMsAQLdtsYjYRbs55tmoiF7TB0YAViH7RP1oF_EnoKkhah7v9gORapLnujIhjRHzNsqA0AmIvYmGWfxYDaKgNipud33BDBZdg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("ID token"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibm9uY2UiOiJuIiwic3ViIjoiYWRhIn0.FQawvjFLXzVt8smtuzDYN_2inY_iF2BdsefqC9JhDCpW_9BuAu8gM_4oe_Hy0zeU_IfhfyfStbLbEoBuLAyxriOzOd0_tfTkRJPJrg_8nPw_IurIdkFlnZ3heohQhGQArLaa5zV2LxPUtk197u4FGZr7FHSHVSkzgxPaGWXAC2ydJgWfu8nPe-TnTOLjJeKqQJaFxBNVl_QakIUwJeDQLZcsxMJzZ1P3DQ5-oA7tsi2q2JoAw87TnLkB728uk7PsfIvDLFPcBVotAtsuKdCTKYl_VdJ8JyzsQaq0qT57XjMMLcEwjSU4gIiwbM0WLBPIYhbuxJJqh4koDkWh4K-ytQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("logout token"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.JbxWkjk2GVvhaUCTN9-Q_wHaL8zlUsllTxLVmwy4f6EAVKwVCXfa9cVvMFDItEX7hwCrTGKNd9cvyA4T0lP0KU1TZ6lufFmm9W6DfYsVYjCfqx0JJCQaBvEG9hyuPPQ5NrPoyaDPmr2FupZB5J4SyJ-YH6_LvAuGXawh0iKPoCGa_BtPm43MAt0_P5P7InlHvfzMrMSIN7JU5uK9feKGOQeOP5mBYFZ1uzaKh0Fu-NBgoPErNRotoUiFa-xacGy_OlzKwgCUmvLKZm5Rz9bEcebfKrw0oa4Ahlj7oQ09vW1qxfKCrp1HqiDgMOwvDcuAu13bQcjo2jPaR6N1Zea-RQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("no algorithm"), "token": serde_json::Value::from("eyJhbGciOiJub25lIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0."), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("public key as HMAC secret"), "token": serde_json::Value::from("eyJhbGciOiJIUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ffSXO6NGN1XBd5Cs8c4fmehcjLOrmtrUrV-JsGek-N4"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("not a token"), "token": serde_json::Value::from("abc"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("strict baseline"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.nTbk9OOnYJ0jvnurSd3BYrRGI61N-sP8nogFGkOI8KGjooSMLnDOKPlHmrS1OFIQQliKSk2Do9wK5GfVMyuSSQ"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("crit that is null"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCIsImNyaXQiOm51bGx9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0._7Y4Zpe8JQPZ4Ua6XYroX3u46ErH-dpTsSyaDpXXwgemo7HIASzjy7ste7IETnad_nU4qcdv9oD-4gE6pIn9ow"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("alg in upper case"), "token": serde_json::Value::from("eyJraWQiOiJlYy1zdHJpY3QiLCJ0eXAiOiJhdCtqd3QiLCJBTEciOiJFUzI1NiJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.YjKLn4WZ9D8GTr7xCWthDsOvtHkW4shrOHDVLyiWN84I_bUc6RvTqOD_mHkTFEkHwMctjWSp_zu75mTZ7buGHQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("padded signature"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hWsYmI6d-aUwV_wSQKSTNWtAyFVNggwuDljhf3FEh_kvrIYv336xi5NfYcs_bSJYJUjV2zH-O2k1zb-hEe4wZg=="), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("line break in the signature"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hgQutUrKo8DjL3ZmUmYrtm1A5vrfjm6X2N8uKGZVZE4l3WFnftLBihjjbz__whzumVl5HJOPdtA9HeM_ix\n1DzQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("unused bits set in the signature"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.IZDec89YGD9efmUXcDGW42Yq11DJT8IrTBPeseWNvpOfsUZSqdlAPzmZBuOtUwYts3i7RhneSM6O7C83X19wzh"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is a string"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoiMSJ9.ai_Mp53Vp0dKbk3J-svsXbPkANhlzycjKaOP590ccefczk0LnUw1e4AtpO5HL-fcV-N3mhk8K-kRt2gtQNOHTg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("iat that is a string"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOiIxIiwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.Y8v0SgabviJGbwrT8L2o77Fk2frM26G4TMMjsudvOisagCJRshvfOx05-VF1oqnAZsvghvsH4Z0MbQwoL67IGQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("four parts"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.9GIx-ICZJ8PZNoUtQ4ClkHauDu08fXcE8uR1WS4FgY8QtSX1-FloEKzkJkt8OotEr_cEY4jlXZg6rlJgNLNVgw.AAAA"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is null"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjpudWxsfQ.zt24t0awf7F7X248ABsg-RRnGo4iNUyVjo4FwgYimkEwny_tApvTXLzzWb5Gbd3t3H4N66yepjX7ZhMFrdeW8Q"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("PS256"), "token": serde_json::Value::from("eyJhbGciOiJQUzI1NiIsImtpZCI6InJzYS1wc3MiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.i8akhCCTddl1ifs9SQUK_nIvtMOFn0LlBip1ekHBA-ukf8c0S1PSRQnN8aVxzBBywcgniYJnMfpOUkmfyxtJvVGGl9tZc8_qzPr275h9BYs9DL9zQhoJowRzIWTcYrQjvXxuW9813TPYcN2jeSfHB4L5hO-B1AoIkThf6lDekwKD6FimoUxXGlS2NkHhIJrEIak9-UOfSqPMtr-1MDHHJFxlkn-Qjnx3h4C0tyGUPVy4PwzL5MSkp19K7PT2sTEQqdgXVmMP52Z_a30sklQ_OGV60X5Wjh29vms7XZaXh2MDYdOkFZIYd6ATIU9YrWS1d-xYIrxcgdFqPnTmKVECfQ"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("exp that is too large"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxZSszMDAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.91Ns8FrXv02ExlWq6jzseuDzrQ6dmgQU3uNnIJC3YRqQ2bfsSP0jOKjXb-_dmyyX3jj4in3cyZXw0lBlQLnRtw"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is too large"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoxMDAwMDAwMDAwMDAwMDAwMDAwMH0.YI1pswdm4FW0eXmFs7FsiNl95QKGpm5Ysmq5tFVAPgpsaZU4-kmvP77ZPSoIUnk-np89HquKtnW5VeeDZOCzgw"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("byte order mark before the claims"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.77u_eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.HHctSmqGc7HX3JbE_hzanaFmpLoA8viY9v7oGWj1ULVJb1CksXDTk1Ph7cgRdy2EuoGHqQiWg_tUvH_fuhTyNA"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("claims that are not UTF-8"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwieCI6Iv8ifQ.Npk5xOu3W7LwfY1KgdoGxwiR-cmlnaCo_XgJwMJDAmAj9I3wvAJVGMDbacZDEx9elWAiYrGUxdUwOhWzNqXwsA"), "error": serde_json::Value::from("token_invalid") })]), "issuer": serde_json::Value::from("https://zitadel.example.com"), "jwks": serde_json::json!({ "keys": serde_json::Value::Array(vec![serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("RSA"), "kid": serde_json::Value::from("rsa-1"), "alg": serde_json::Value::from("RS256"), "n": serde_json::Value::from("nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q"), "e": serde_json::Value::from("AQAB") }), serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("EC"), "kid": serde_json::Value::from("ec-1"), "crv": serde_json::Value::from("P-256"), "alg": serde_json::Value::from("ES256"), "x": serde_json::Value::from("DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM"), "y": serde_json::Value::from("sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM") }), serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("tXGKNghAtNU_Bo7WnaYnWhtyHK_KNw_vj8oBF2SGsQw"), "y": serde_json::Value::from("RW4Ty--PcMd2HgXU9a1lLjvlA_DAqizbj5lhxIDFi0A"), "crv": serde_json::Value::from("P-256"), "kid": serde_json::Value::from("ec-strict"), "alg": serde_json::Value::from("ES256"), "use": serde_json::Value::from("sig") }), serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("xogdEgqp_-mAuiv-uFZIHTyxulbtlF-YwisC7yRliTFR2SbwEWO0YUcBL4H5a7OhLXpbPbMprPirsOUiDC6yLqxyQqS1MktmVImkBFhCASlmcpJ1MlPEnNzlRnmueMIy0qZUSEpEjdpv58ZovnoxXTNdOvL4Xm-jxIgWrL7dFWoEsZPOGbkQy4nMgyeeGJ1k5Ioq7VmCZjXOwuR222V1buat0ZIsVxvJRC5e7lu4ZkFOA1Z8lwi5Aa5WtzZJg0c8nqX79ov3sUruEF10O1xgE9VsA26_WtFYFHdyje_AoHc_Dezga3scUvQndZtzFfArKTImVRF8iEzgVeaynOlllw"), "e": serde_json::Value::from("AQAB"), "kid": serde_json::Value::from("rsa-pss"), "alg": serde_json::Value::from("PS256"), "use": serde_json::Value::from("sig") })]) }), "now": serde_json::Value::from(1800000000), "refusedKeys": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("private member"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E"), "y": serde_json::Value::from("b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g"), "crv": serde_json::Value::from("P-256"), "d": serde_json::Value::from("SeQco22dzKIv4TDhOk-VKHTg0QBZDnPIdKs_0-S4rUA") }), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg") }), serde_json::json!({ "name": serde_json::Value::from("coordinates of the wrong length"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww"), "y": serde_json::Value::from("4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY"), "crv": serde_json::Value::from("P-256") }), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg") }), serde_json::json!({ "name": serde_json::Value::from("padded coordinate"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E="), "y": serde_json::Value::from("b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g"), "crv": serde_json::Value::from("P-256") }), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg") }), serde_json::json!({ "name": serde_json::Value::from("RSA exponent of one"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw"), "e": serde_json::Value::from("AQ") }), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg") }), serde_json::json!({ "name": serde_json::Value::from("RSA exponent that is even"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw"), "e": serde_json::Value::from("BA") }), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg") })]) })
}
