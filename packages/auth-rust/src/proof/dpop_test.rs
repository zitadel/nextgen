use super::*;
use crate::credential::ZitadelSecret;
use crate::jose::ZitadelPemSigner;
use crate::port::{ZitadelCache, ZitadelMemoryCache};
use crate::testkit::{ZitadelFixedClock, test_proof_checker, test_proof_sender};

const NOW: u64 = 1_700_000_000;

fn vectors() -> Value {
    crate::vectors::load("dpop.json")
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
    for case in crate::vectors::cases("dpop.json", "cases") {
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
            case.passed();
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
    for target in crate::vectors::cases("dpop.json", "targets") {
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
        target.passed();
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
