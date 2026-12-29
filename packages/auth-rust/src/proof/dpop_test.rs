#![allow(clippy::unreadable_literal)]
use super::*;
use crate::credential::ZitadelSecret;
use crate::port::{ZitadelAddOutcome, ZitadelCache, ZitadelMemoryCache, ZitadelQuota};
use crate::testkit::{ZitadelFixedClock, keys, test_proof_checker, test_proof_sender};

const NOW: u64 = 1_700_000_000;

fn vectors() -> Value {
    json_dpop()
}

fn text<'a>(value: &'a Value, name: &str) -> &'a str {
    value[name].as_str().expect("a text")
}

/// The key of the vectors.
struct VectorSigner {
    private: ed25519_dalek::SigningKey,
    public: ZitadelPublicKey,
}

#[async_trait]
impl ZitadelSigner for VectorSigner {
    async fn sign(&self, data: &[u8]) -> Result<Vec<u8>> {
        use signature::Signer as _;
        Ok(self.private.sign(data).to_bytes().to_vec())
    }

    fn public_key(&self) -> &ZitadelPublicKey {
        &self.public
    }
}

fn sender(clock: &Arc<ZitadelFixedClock>) -> ZitadelDPoPSender {
    ZitadelDPoPSender::new(VectorSigner {
        private: keys::ed25519_secret("ed"),
        public: ZitadelPublicKey::from_jwk(&vectors()["publicKey"]).unwrap(),
    })
    .unwrap()
    .clock(clock.clone())
}

fn clock() -> Arc<ZitadelFixedClock> {
    Arc::new(ZitadelFixedClock::at(NOW))
}

fn checker(clock: &Arc<ZitadelFixedClock>) -> ZitadelDPoPChecker {
    let cache = ZitadelMemoryCache::new(clock.clone());
    ZitadelDPoPChecker::new(ZitadelReplayGuard::new(Arc::new(cache)), clock.clone())
}

fn bound_to(jkt: &str) -> ZitadelClaims {
    let Value::Object(claims) = (if jkt.is_empty() {
        json!({})
    } else {
        json!({"cnf": {"jkt": jkt}})
    }) else {
        unreachable!()
    };
    claims.into()
}

/// A request as a guard gives it to a checker.
fn received(method: &str, address: &str, token: &str, proof: &str) -> http::request::Parts {
    let mut request = http::Request::builder().method(method).uri(address);
    if !token.is_empty() {
        request = request.header("authorization", format!("DPoP {token}"));
    }
    if !proof.is_empty() {
        request = request.header("dpop", proof);
    }
    request.body(()).unwrap().into_parts().0
}

/// A fresh request with a valid proof.
async fn bound(sender: &ZitadelDPoPSender, nonce: Option<&str>) -> http::request::Parts {
    let request = http::Request::get("https://api.example.com/orders")
        .body(Bytes::new())
        .unwrap();
    let token = ZitadelAccessToken::new("at");
    let signed = sender.prove(request, Some(&token), nonce).await.unwrap();
    signed.into_parts().0
}

fn name(outcome: &std::result::Result<HeaderMap, Box<Refused>>) -> &'static str {
    outcome.as_ref().err().map_or("ok", |r| r.name)
}

#[tokio::test]
async fn gives_the_result_for_each_vector() {
    let mut wrong = Vec::new();
    for case in json_dpop()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let clock = Arc::new(ZitadelFixedClock::at(case["now"].as_u64().unwrap()));
        let parts = received(
            text(&case, "method"),
            text(&case, "url"),
            text(&case, "token"),
            text(&case, "proof"),
        );
        let outcome = checker(&clock)
            .examine(&parts, &bound_to(text(&case, "jkt")))
            .await;
        if name(&outcome) == text(&case, "result") {
        } else {
            wrong.push(format!("{}: {}", text(&case, "name"), name(&outcome)));
        }
    }
    assert!(wrong.is_empty(), "{wrong:#?}");
}

#[test]
fn names_its_key_and_algorithm() {
    let vectors = vectors();
    let sender = sender(&clock());
    assert_eq!(sender.thumbprint().as_str(), text(&vectors, "thumbprint"));
    assert_eq!(sender.algorithm(), "EdDSA");
}

#[tokio::test]
async fn signs_the_method_the_address_the_token_and_the_nonce() {
    let vectors = vectors();
    let sender = sender(&clock());
    assert_eq!(sender.thumbprint().as_str(), text(&vectors, "thumbprint"));
    assert_eq!(sender.algorithm(), "EdDSA");
    let token = ZitadelAccessToken::new(text(&vectors, "token"));
    let request = || {
        http::Request::post("https://API.example.com:443/orders?page=1")
            .body(Bytes::new())
            .unwrap()
    };
    let out = sender
        .prove(request(), Some(&token), Some("n-1"))
        .await
        .unwrap();
    assert_eq!(
        out.headers()["authorization"],
        format!("DPoP {}", token.reveal()).as_str()
    );
    let signed = ZitadelJwt::parse(out.headers()["dpop"].to_str().unwrap()).unwrap();
    assert_eq!(signed.header("typ"), Some("dpop+jwt"));
    let jwk = signed.header_value("jwk").unwrap();
    assert!(jwk.get("x").is_some() && jwk.get("d").is_none());
    let claims = signed.unverified_claims();
    for (claim, want) in [
        ("htm", "POST"),
        ("htu", "https://api.example.com/orders"),
        ("ath", text(&vectors, "ath")),
        ("nonce", "n-1"),
    ] {
        assert_eq!(claims.string(claim), Some(want), "{claim}");
    }
    // A token request has no token, and each proof has its own ID.
    let again = sender.prove(request(), None, None).await.unwrap();
    assert!(again.headers().get("authorization").is_none());
    let next = ZitadelJwt::parse(again.headers()["dpop"].to_str().unwrap()).unwrap();
    let next = next.unverified_claims();
    assert!(next.get("ath").is_none() && next.get("nonce").is_none());
    assert_ne!(next.string("jti"), claims.string("jti"));
    test_proof_sender(&sender).await;
}

#[tokio::test]
async fn writes_each_address_as_its_htu() {
    let sender = sender(&clock());
    for target in json_dpop()
        .pointer("/targets")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let request = http::Request::get(text(&target, "address"))
            .body(Bytes::new())
            .unwrap();
        let out = sender.prove(request, None, None).await.unwrap();
        let signed = ZitadelJwt::parse(out.headers()["dpop"].to_str().unwrap()).unwrap();
        assert_eq!(
            signed.unverified_claims().string("htu"),
            Some(text(&target, "htu")),
            "{}",
            text(&target, "address")
        );
    }
}

#[tokio::test]
async fn dpop_checker_contract() {
    let clock = clock();
    let sender = sender(&clock);
    let claims = bound_to(sender.thumbprint().as_str());
    let proven = bound(&sender, None).await;
    test_proof_checker(&checker(&clock), &claims, || (proven.clone(), Bytes::new())).await;
}

struct Broken;

#[async_trait]
impl ZitadelCache for Broken {
    async fn get(&self, _: &str) -> Result<Option<Bytes>> {
        Ok(None)
    }
    async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<()> {
        Ok(())
    }
    async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
        Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
            "down",
        )))
    }
    async fn add_within_limit(
        &self,
        _: &str,
        _: Duration,
        _: &ZitadelQuota,
    ) -> Result<ZitadelAddOutcome> {
        Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
            "down",
        )))
    }
}

#[tokio::test]
async fn keeps_a_proof_used_for_as_long_as_it_is_fresh_and_no_longer_refused_ones() {
    let now = clock();
    // The client is ahead by the whole window, so the proof stays fresh for two windows.
    let ahead = sender(&Arc::new(ZitadelFixedClock::at(NOW + 300)));
    let claims = bound_to(ahead.thumbprint().as_str());
    let check = checker(&now);
    let parts = bound(&ahead, None).await;
    let mut wrong = parts.clone();
    wrong.method = http::Method::PUT;
    assert_eq!(
        name(&check.examine(&wrong, &claims).await),
        "invalid_dpop_proof"
    );
    // A refused proof is not used up.
    assert_eq!(name(&check.examine(&parts, &claims).await), "ok");
    for later in [0, 600] {
        now.advance(Duration::from_secs(later));
        let refused = check.examine(&parts, &claims).await.unwrap_err();
        assert_eq!(refused.error.code().as_str(), "proof_repeated", "{later}");
        assert_eq!(refused.name, "invalid_dpop_proof");
    }
}

#[tokio::test]
async fn fails_closed_with_a_cache_that_fails() {
    let ahead = sender(&Arc::new(ZitadelFixedClock::at(NOW + 300)));
    let claims = bound_to(ahead.thumbprint().as_str());
    let now = Arc::new(ZitadelFixedClock::at(NOW + 300));
    let down = ZitadelDPoPChecker::new(ZitadelReplayGuard::new(Arc::new(Broken)), now.clone());
    let refused = down
        .examine(&bound(&ahead, None).await, &claims)
        .await
        .unwrap_err();
    assert_eq!(refused.error.code().as_str(), "store_unavailable");
}

#[tokio::test]
async fn asks_for_its_own_nonce_and_renews_it_after_half_a_window() {
    let now = clock();
    let sender = sender(&now);
    let claims = bound_to(sender.thumbprint().as_str());
    let secret = ZitadelSecret::new("0123456789abcdef0123456789abcdef");
    let check = checker(&now).nonce(ZitadelSealer::new(&[secret]).unwrap());
    let ask = async |nonce: Option<&str>| {
        // The proof is new, so only the nonce can refuse it.
        let fresh = sender.clone().clock(now.clone());
        let outcome = check.examine(&bound(&fresh, nonce).await, &claims).await;
        let headers = match &outcome {
            Ok(headers) => headers,
            Err(refused) => &refused.headers,
        };
        let next = headers
            .get("dpop-nonce")
            .map(|v| v.to_str().unwrap().to_owned());
        (next, name(&outcome))
    };
    let (fresh, refusal) = ask(None).await;
    assert_eq!(refusal, "use_dpop_nonce");
    let fresh = fresh.unwrap();
    assert_eq!(ask(Some(&fresh)).await, (None, "ok"));
    assert_eq!(ask(Some("forged")).await.1, "use_dpop_nonce");
    // An old nonce still passes, and the answer brings the next one.
    now.advance(Duration::from_secs(180));
    let (next, outcome) = ask(Some(&fresh)).await;
    assert!(next.is_some() && outcome == "ok");
    now.advance(Duration::from_secs(180));
    let (next, outcome) = ask(Some(&fresh)).await;
    assert!(next.is_some() && outcome == "use_dpop_nonce");
}

type Change = fn(&mut http::request::Parts);

#[tokio::test]
async fn a_proof_needs_one_token_of_the_dpop_scheme() {
    let now = clock();
    let sender = sender(&now);
    let claims = bound_to(sender.thumbprint().as_str());
    let changes: [(&str, Change); 5] = [
        ("two proofs", |p| {
            let proof = p.headers["dpop"].clone();
            p.headers.append("dpop", proof);
        }),
        ("bearer", |p| {
            p.headers
                .insert("authorization", HeaderValue::from_static("Bearer at"));
        }),
        ("no token", |p| {
            p.headers.remove("authorization");
        }),
        ("two tokens", |p| {
            p.headers
                .append("authorization", HeaderValue::from_static("DPoP at"));
        }),
        ("no host", |p| {
            p.uri = "/orders".parse().unwrap();
        }),
    ];
    for (case, change) in changes {
        let mut parts = bound(&sender, None).await;
        change(&mut parts);
        assert_ne!(
            name(&checker(&now).examine(&parts, &claims).await),
            "ok",
            "{case}"
        );
    }
    let Value::Object(odd) = json!({"cnf": "x"}) else {
        unreachable!()
    };
    let parts = bound(&sender, None).await;
    assert_ne!(
        name(&checker(&now).examine(&parts, &odd.into()).await),
        "ok"
    );
}

#[tokio::test]
async fn dpop_configuration() {
    // The `alg` of the key of a proof is not read.
    let mut key = keys::jwk("ed");
    key["alg"] = "junk".into();
    assert!(super::public_key(Some(&key)).is_some());
    let now = clock();
    let field = |outcome: Result<ZitadelDPoPChecker>| outcome.err().map(|e| e.code().as_str());
    for window in [0, 360] {
        let outcome = checker(&now).window(Duration::from_secs(window));
        assert_eq!(field(outcome), Some("config_invalid"), "{window}");
    }
    for names in [vec!["none"], vec!["HS256"], Vec::new()] {
        let outcome = checker(&now).algorithms(names.clone());
        assert_eq!(field(outcome), Some("config_invalid"), "{names:?}");
    }
    let narrow = checker(&now).algorithms(["ES256"]).unwrap().allow_bearer();
    assert!(narrow.allows_bearer() && narrow.accepted_algorithms() == ["ES256"]);
    // The key of the vectors signs with EdDSA.
    let sender = sender(&now);
    let claims = bound_to(sender.thumbprint().as_str());
    let parts = bound(&sender, None).await;
    assert_eq!(
        name(&narrow.examine(&parts, &claims).await),
        "invalid_dpop_proof"
    );
    let es384 = keys::signer("p384");
    assert_eq!(
        ZitadelDPoPSender::new(es384)
            .err()
            .map(|e| e.code().as_str()),
        Some("config_invalid")
    );
}

#[test]
fn dot_segments_are_removed() {
    assert_eq!(
        canonical_htu("https://api.test/x/%2E%2e/a/./b").as_deref(),
        Some("https://api.test/a/b")
    );
    assert_eq!(
        canonical_htu("https://api.test/a/..").as_deref(),
        Some("https://api.test/")
    );
}

#[test]
fn escapes_the_path_of_each_address_as_the_other_libraries_do() {
    for (htu, want) in [
        (
            "https://a.example/%24%26%2B%3A%3D%40",
            "https://a.example/$&+:=@",
        ),
        (
            "https://a.example/!*'();,",
            "https://a.example/%21%2A%27%28%29%3B%2C",
        ),
        ("https://a.example/%ff%c3%A9", "https://a.example/%FF%C3%A9"),
    ] {
        assert_eq!(canonical_htu(htu).as_deref(), Some(want), "{htu}");
    }
}

#[test]
fn a_segment_with_a_broken_escape_stays_as_it_is() {
    assert_eq!(
        canonical_htu("https://api.test/%zz").as_deref(),
        Some("https://api.test/%zz")
    );
}

fn json_dpop() -> serde_json::Value {
    serde_json::json!({ "ath": serde_json::Value::from("SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0"), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("a valid proof"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("an ES256 proof"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ec")), "proof": serde_json::Value::from(keys::jws("ec", r#"{"alg":"ES256","jwk":{jwk:ec},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("iat at the start of the window"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1699999700,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("iat at the end of the window"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000300,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("iat too old"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1699999699,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("iat too far ahead"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000301,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no iat"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("iat is text"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":"1700000000","jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no jti"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another method"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("DELETE"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("htm in lower case"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"get","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another path"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/other"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another host"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://evil.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another scheme"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"http://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("htu with user info"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://a@api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("htu with query, fragment, default port and capitals"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"HTTPS://API.example.com:443/orders?x=1#y","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("the query of the request is ignored"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders?page=2"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("an escaped slash is not a slash"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/a/b"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/a%2Fb","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("an unreserved character can be escaped"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/%6Frders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("no ath"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("the ath of another token"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"2SmKENGwc1g33EvYXaxkGw887yekfl1TpU8vP1svz_o","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another token with this proof"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("stolen"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("a key that the token is not bound to"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("other-ed", r#"{"alg":"EdDSA","jwk":{jwk:other-ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_token") }), serde_json::json!({ "name": serde_json::Value::from("a token that is bound to no key"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(""), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_token") }), serde_json::json!({ "name": serde_json::Value::from("signed by another key than the jwk"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("other-ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("typ JWT"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"JWT"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no typ"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed}}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no jwk"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("a jwk with the private key"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", &r#"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"{x}","d":"{private:ed}"},"typ":"dpop+jwt"}"#.replace("{x}", keys::jwk("ed")["x"].as_str().unwrap()), r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("a critical header"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","crit":["exp"],"jwk":{jwk:ed},"typ":"dpop+jwt"}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("alg none"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::unsigned(r#"{"alg":"none","typ":"dpop+jwt","jwk":{jwk:ed}}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("alg HS256"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::hmac_with_own_key(r#"{"alg":"HS256","typ":"dpop+jwt","jwk":{"kty":"oct","k":"{secret}"}}"#, r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}"#)), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("not a JWT"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from("abc"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("too long"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(keys::thumbprint("ed")), "proof": serde_json::Value::from(keys::jws("ed", r#"{"alg":"EdDSA","jwk":{jwk:ed},"typ":"dpop+jwt"}"#, format!("{}{}{}", r#"{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":""#, "a".repeat(5000), r#""}"#))), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("RFC 9449 §7.1, call with a token"), "by": serde_json::Value::from("RFC 9449 §7.1, call with a token"), "now": serde_json::Value::from(1562262618), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://resource.example.org/protectedresource"), "token": serde_json::Value::from("Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU"), "jkt": serde_json::Value::from("0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I"), "proof": serde_json::Value::from("eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("oauth4webapi 3.8.9 ES256"), "by": serde_json::Value::from("oauth4webapi 3.8.9 ES256"), "now": serde_json::Value::from(1797918984), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://api.example.com/mcp"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI"), "proof": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 ES256"), "by": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 ES256"), "now": serde_json::Value::from(1797918984), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://api.example.com/mcp"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU"), "proof": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 EdDSA"), "by": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 EdDSA"), "now": serde_json::Value::from(1797918984), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://api.example.com/mcp"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ"), "result": serde_json::Value::from("ok") })]), "description": serde_json::Value::from("DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. the key of publicKey signs the valid cases; a sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath."), "publicKey": keys::jwk("ed"), "targets": serde_json::Value::Array(vec![serde_json::json!({ "address": serde_json::Value::from("https://api.example.com"), "htu": serde_json::Value::from("https://api.example.com/") }), serde_json::json!({ "address": serde_json::Value::from("HTTPS://API.Example.com:443/a?b=1#c"), "htu": serde_json::Value::from("https://api.example.com/a") }), serde_json::json!({ "address": serde_json::Value::from("http://localhost:80/a"), "htu": serde_json::Value::from("http://localhost/a") }), serde_json::json!({ "address": serde_json::Value::from("http://localhost:8080/a/"), "htu": serde_json::Value::from("http://localhost:8080/a/") }), serde_json::json!({ "address": serde_json::Value::from("https://api.example.com/a%2Fb/%7e%20x"), "htu": serde_json::Value::from("https://api.example.com/a%2Fb/~%20x") })]), "thumbprint": serde_json::Value::from(keys::thumbprint("ed")), "token": serde_json::Value::from("at-1.example.token"), "window": serde_json::Value::from(300) })
}

mod a_user_holds_a_limited_number_of_proofs {
    use super::*;
    use std::sync::Mutex;

    fn user(sender: &ZitadelDPoPSender, sub: &str, client: &str) -> ZitadelClaims {
        let jkt = sender.thumbprint();
        let claims = json!({"cnf": {"jkt": jkt.as_str()}, "sub": sub, "client_id": client});
        let Value::Object(claims) = claims else {
            unreachable!()
        };
        claims.into()
    }

    fn issued(issuer: &str, mut claims: ZitadelClaims) -> ZitadelClaims {
        claims.set("iss", issuer.into());
        claims
    }

    fn limited(clock: &Arc<ZitadelFixedClock>) -> ZitadelDPoPChecker {
        checker(clock).max_proofs_per_user(1).unwrap()
    }

    async fn check(
        checker: &ZitadelDPoPChecker,
        sender: &ZitadelDPoPSender,
        claims: &ZitadelClaims,
    ) -> &'static str {
        code(checker.examine(&bound(sender, None).await, claims).await)
    }

    fn code(outcome: std::result::Result<HeaderMap, Box<Refused>>) -> &'static str {
        outcome.map_or_else(|refused| refused.error.code().as_str(), |_| "ok")
    }

    #[tokio::test]
    async fn refuses_the_next_proof_of_that_user_and_client_only() {
        let now = clock();
        let sender = sender(&now);
        let alice = user(&sender, "alice", "web");
        let one = limited(&now);
        let used = bound(&sender, None).await;
        assert_eq!(code(one.examine(&used, &alice).await), "ok");
        assert_eq!(check(&one, &sender, &alice).await, "proof_limit_reached");
        assert_eq!(code(one.examine(&used, &alice).await), "proof_repeated");
        let bob = user(&sender, "bob", "web");
        assert_eq!(check(&one, &sender, &bob).await, "ok");
        let cli = user(&sender, "alice", "cli");
        assert_eq!(check(&one, &sender, &cli).await, "ok");
    }

    #[tokio::test]
    async fn keeps_a_separate_limit_for_each_issuer() {
        let now = clock();
        let sender = sender(&now);
        let one = limited(&now);
        let without_subject = bound_to(sender.thumbprint().as_str());
        for claims in [user(&sender, "alice", "web"), without_subject] {
            let first = issued("https://a.example", claims.clone());
            let other = issued("https://b.example", claims);
            assert_eq!(check(&one, &sender, &first).await, "ok");
            assert_eq!(check(&one, &sender, &first).await, "proof_limit_reached");
            assert_eq!(check(&one, &sender, &other).await, "ok");
        }
    }

    #[tokio::test]
    async fn counts_tokens_without_a_subject_against_their_key() {
        let now = clock();
        let sender = sender(&now);
        let claims = bound_to(sender.thumbprint().as_str());
        let one = limited(&now);
        assert_eq!(check(&one, &sender, &claims).await, "ok");
        assert_eq!(check(&one, &sender, &claims).await, "proof_limit_reached");
        let alice = user(&sender, "alice", "web");
        assert_eq!(check(&one, &sender, &alice).await, "ok");
    }

    #[tokio::test]
    async fn does_not_count_a_refused_proof() {
        let now = clock();
        let sender = sender(&now);
        let alice = user(&sender, "alice", "web");
        let one = limited(&now);
        let mut wrong = bound(&sender, None).await;
        wrong.method = http::Method::PUT;
        assert_ne!(code(one.examine(&wrong, &alice).await), "ok");
        assert_eq!(check(&one, &sender, &alice).await, "ok");
    }

    #[tokio::test]
    async fn frees_room_when_a_proof_expires() {
        let now = clock();
        let sender = sender(&now);
        let alice = user(&sender, "alice", "web");
        let one = limited(&now);
        assert_eq!(check(&one, &sender, &alice).await, "ok");
        now.advance(Duration::from_secs(301));
        assert_eq!(check(&one, &sender, &alice).await, "ok");
    }

    #[test]
    fn holds_5000_proofs_by_default() {
        let now = clock();
        assert_eq!(checker(&now).proofs_per_user(), 5000);
        let seven = checker(&now).max_proofs_per_user(7).unwrap();
        assert_eq!(seven.proofs_per_user(), 7);
        let none = checker(&now).max_proofs_per_user(0).unwrap_err();
        assert!(matches!(
            none,
            ZitadelAuthError::ConfigInvalid { field, .. } if field == "maxProofsPerUser"
        ));
    }

    /// Keeps the owner of the last proof.
    #[derive(Default)]
    struct Owners(Mutex<String>);

    #[async_trait]
    impl ZitadelCache for Owners {
        async fn get(&self, _: &str) -> Result<Option<Bytes>> {
            Ok(None)
        }
        async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<()> {
            Ok(())
        }
        async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
            Ok(true)
        }
        async fn add_within_limit(
            &self,
            _: &str,
            _: Duration,
            quota: &ZitadelQuota,
        ) -> Result<ZitadelAddOutcome> {
            self.0.lock().unwrap().clone_from(&quota.owner);
            Ok(ZitadelAddOutcome::Added)
        }
    }

    #[tokio::test]
    async fn stores_only_the_hash_of_the_owner() {
        let now = clock();
        let sender = sender(&now);
        let owners = Arc::new(Owners::default());
        let guard = ZitadelReplayGuard::new(owners.clone());
        let check_owner = ZitadelDPoPChecker::new(guard, now.clone());
        let claims = issued(
            "https://a.example/<é>&\"",
            user(&sender, "<a>&/é\u{2028}\u{8}\u{1}\"\\", ""),
        );
        assert_eq!(check(&check_owner, &sender, &claims).await, "ok");
        let raw =
            "[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u{2028}\\b\\u0001\\\"\\\\\",\"\"]";
        let hashed = encode(&sha256(raw.as_bytes()));
        assert_eq!(
            *owners.0.lock().unwrap(),
            format!("zitadel:replay:owner:{hashed}")
        );
    }
}

fn parts(value: &str, address: &str) -> Parts {
    let request = http::Request::get(address).header("authorization", value);
    request.body(()).unwrap().into_parts().0
}

#[test]
fn reads_the_token_of_each_authorization() {
    for (value, want) in [
        ("Bearer a", Ok(Some((Scheme::Bearer, "a")))),
        ("dpop a", Ok(Some((Scheme::DPoP, "a")))),
        ("DPoP  a", Ok(Some((Scheme::DPoP, "a")))),
        ("Basic a", Ok(None)),
        ("DPoP", Err(Scheme::DPoP)),
        ("DPoP a, b", Err(Scheme::DPoP)),
        ("Basic a, Bearer b", Err(Scheme::Bearer)),
    ] {
        let got = token(&parts(value, "/"));
        let got = match &got {
            Ok(found) => Ok(found.as_ref().map(|(s, t)| (*s, t.reveal()))),
            Err(unreadable) => Err(unreadable.scheme),
        };
        assert_eq!(got, want, "{value}");
    }
}

#[test]
fn a_scheme_of_bearer_or_dpop_carries_a_token() {
    for (value, want) in [
        ("Bearer a", true),
        ("dpop a", true),
        ("DPoP", true),
        ("Bearer a b", true),
        ("Basic a, Bearer b", true),
        ("Basic a", false),
        ("Bearers a", false),
    ] {
        assert_eq!(carries_token(&parts(value, "/")), want, "{value}");
    }
}

#[test]
fn gives_a_checker_the_public_address_and_leaves_the_body_of_the_request() {
    let request = parts("Bearer a", "/a%2Fb?c=1");
    let got = public(&request, "https://api.example.com/base");
    assert_eq!(got.uri, "https://api.example.com/a%2Fb?c=1");
    assert_eq!(request.uri, "/a%2Fb?c=1");
}

#[test]
fn offers_bearer_only_without_a_dpop_checker() {
    let base = ZitadelChallenge::bearer().with("error", "invalid_token");
    let got = challenges(base, Some(Scheme::DPoP), &[]);
    let got: Vec<_> = got.iter().map(ToString::to_string).collect();
    assert_eq!(got, [r#"Bearer error="invalid_token""#]);
}

#[test]
fn public_names_no_default_port_in_the_host() {
    for (address, host) in [
        ("https://api.example.com:443", "api.example.com"),
        ("http://api.example.com:80", "api.example.com"),
        ("https://api.example.com:8443", "api.example.com:8443"),
    ] {
        let got = public(&parts("Bearer a", "/"), address);
        assert_eq!(got.headers["host"], host, "{address}");
    }
}
