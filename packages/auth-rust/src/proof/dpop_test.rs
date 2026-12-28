#![allow(clippy::unreadable_literal)]
use super::*;
use crate::credential::ZitadelSecret;
use crate::jose::ZitadelPemSigner;
use crate::port::{ZitadelCache, ZitadelMemoryCache};
use crate::testkit::{ZitadelFixedClock, test_proof_checker, test_proof_sender};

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

fn public_of(key: &serde_json::Value) -> ZitadelPublicKey {
    let mut members = key.clone();
    members.as_object_mut().unwrap().remove("d");
    ZitadelPublicKey::from_jwk(&members).unwrap()
}

fn sender(clock: &Arc<ZitadelFixedClock>) -> ZitadelDPoPSender {
    let key = &vectors()["privateKey"];
    let seed: [u8; 32] = crate::jose::decode(text(key, "d"))
        .unwrap()
        .try_into()
        .unwrap();
    ZitadelDPoPSender::new(VectorSigner {
        private: ed25519_dalek::SigningKey::from_bytes(&seed),
        public: public_of(key),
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
async fn dpop_vectors() {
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

#[tokio::test]
async fn dpop_sender() {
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
async fn dpop_targets() {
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
}

#[tokio::test]
async fn a_proof_works_once() {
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
    let now = Arc::new(ZitadelFixedClock::at(NOW + 300));
    let down = ZitadelDPoPChecker::new(ZitadelReplayGuard::new(Arc::new(Broken)), now.clone());
    let refused = down
        .examine(&bound(&ahead, None).await, &claims)
        .await
        .unwrap_err();
    assert_eq!(refused.error.code().as_str(), "store_unavailable");
}

#[tokio::test]
async fn dpop_nonce() {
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
    let mut key = vectors()["privateKey"].clone();
    key.as_object_mut().unwrap().remove("d");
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
    let key = p384::ecdsa::SigningKey::from_slice(&[7; 48]).unwrap();
    let pem =
        p384::pkcs8::EncodePrivateKey::to_pkcs8_pem(&key, p384::pkcs8::LineEnding::LF).unwrap();
    let es384 = ZitadelPemSigner::from_pem(&pem).unwrap();
    assert_eq!(
        ZitadelDPoPSender::new(es384)
            .err()
            .map(|e| e.code().as_str()),
        Some("config_invalid")
    );
}

fn json_dpop() -> serde_json::Value {
    serde_json::json!({ "ath": serde_json::Value::from("SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0"), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("a valid proof"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("an ES256 proof"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE"), "proof": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("iat at the start of the window"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("iat at the end of the window"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPztSXAg"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("iat too old"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("iat too far ahead"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVYUzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no iat"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uvvILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("iat is text"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no jti"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN77Bg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another method"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("DELETE"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("htm in lower case"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBzjrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another path"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/other"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another host"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBIwBw"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another scheme"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("htu with user info"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("htu with query, fragment, default port and capitals"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoEwAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("the query of the request is ignored"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders?page=2"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("an escaped slash is not a slash"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/a/b"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQpCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("an unreserved character can be escaped"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrMJrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("no ath"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9jQ1bkyrbNA0rYLsJzaEyBg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("the ath of another token"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo854cYBw"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("another token with this proof"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("stolen"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("a key that the token is not bound to"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw"), "result": serde_json::Value::from("invalid_token") }), serde_json::json!({ "name": serde_json::Value::from("a token that is bound to no key"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from(""), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg"), "result": serde_json::Value::from("invalid_token") }), serde_json::json!({ "name": serde_json::Value::from("signed by another key than the jwk"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAnaFYDnPG_zCw"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("typ JWT"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldUIn0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no typ"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB74KJq630WJ6CDw"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("no jwk"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("a jwk with the private key"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQiLCJkIjoiUWpNZ2JqeGhlVXByb3BJX0F6M3MzUHlwVTFQOVd3cjhWOEZqYUdyQzBFSSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.NBJVS-Tljloj6d4wHlg8JZMtVe4X3F09nkmjLX1szKaTVJ2lmuxGKiTTBAIKt73m7MdLBnrQiv6WwXMcV-H7DQ"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("a critical header"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("alg none"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0."), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("alg HS256"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJIUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Im9jdCIsImsiOiJjMlZqY21WMCJ9fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.c2ln"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("not a JWT"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("abc"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("too long"), "now": serde_json::Value::from(1700000000), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://api.example.com/orders"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw"), "result": serde_json::Value::from("invalid_dpop_proof") }), serde_json::json!({ "name": serde_json::Value::from("RFC 9449 §7.1, call with a token"), "by": serde_json::Value::from("RFC 9449 §7.1, call with a token"), "now": serde_json::Value::from(1562262618), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://resource.example.org/protectedresource"), "token": serde_json::Value::from("Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU"), "jkt": serde_json::Value::from("0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I"), "proof": serde_json::Value::from("eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("oauth4webapi 3.8.9 ES256"), "by": serde_json::Value::from("oauth4webapi 3.8.9 ES256"), "now": serde_json::Value::from(1797918984), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://api.example.com/mcp"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI"), "proof": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 ES256"), "by": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 ES256"), "now": serde_json::Value::from(1797918984), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://api.example.com/mcp"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU"), "proof": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q"), "result": serde_json::Value::from("ok") }), serde_json::json!({ "name": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 EdDSA"), "by": serde_json::Value::from("@modelcontextprotocol/client 2.6.0 EdDSA"), "now": serde_json::Value::from(1797918984), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://api.example.com/mcp"), "token": serde_json::Value::from("at-1.example.token"), "jkt": serde_json::Value::from("KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI"), "proof": serde_json::Value::from("eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ"), "result": serde_json::Value::from("ok") })]), "description": serde_json::Value::from("DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. privateKey signs the valid cases; a sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath."), "privateKey": serde_json::json!({ "kty": serde_json::Value::from("OKP"), "crv": serde_json::Value::from("Ed25519"), "x": serde_json::Value::from("nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4"), "d": serde_json::Value::from("QjMgbjxheUpropI_Az3s3PypU1P9Wwr8V8FjaGrC0EI") }), "publicKey": serde_json::json!({ "kty": serde_json::Value::from("OKP"), "crv": serde_json::Value::from("Ed25519"), "x": serde_json::Value::from("nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4") }), "targets": serde_json::Value::Array(vec![serde_json::json!({ "address": serde_json::Value::from("https://api.example.com"), "htu": serde_json::Value::from("https://api.example.com/") }), serde_json::json!({ "address": serde_json::Value::from("HTTPS://API.Example.com:443/a?b=1#c"), "htu": serde_json::Value::from("https://api.example.com/a") }), serde_json::json!({ "address": serde_json::Value::from("http://localhost:80/a"), "htu": serde_json::Value::from("http://localhost/a") }), serde_json::json!({ "address": serde_json::Value::from("http://localhost:8080/a/"), "htu": serde_json::Value::from("http://localhost:8080/a/") }), serde_json::json!({ "address": serde_json::Value::from("https://api.example.com/a%2Fb/%7e%20x"), "htu": serde_json::Value::from("https://api.example.com/a%2Fb/~%20x") })]), "thumbprint": serde_json::Value::from("DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"), "token": serde_json::Value::from("at-1.example.token"), "window": serde_json::Value::from(300) })
}
