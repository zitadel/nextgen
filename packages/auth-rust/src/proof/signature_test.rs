use super::*;
use crate::jose::ZitadelPemSigner;
use crate::testkit::{ZitadelFixedClock, ec_signer};
use serde_json::{Value, json};

const URL: &str = "https://shop.example.com/orders";

struct Pair {
    clock: Arc<ZitadelFixedClock>,
    key: ZitadelPublicKey,
    sender: ZitadelHttpSignatureSender,
    checker: ZitadelHttpSignatureChecker,
}

/// A sender and a checker of one key and one clock.
fn pair(signer: ZitadelPemSigner) -> Pair {
    let clock = Arc::new(ZitadelFixedClock::at(1000));
    let key = signer.public_key().clone();
    Pair {
        sender: ZitadelHttpSignatureSender::new(signer).clock(clock.clone()),
        checker: ZitadelHttpSignatureChecker::new([key.clone()], clock.clone()),
        clock,
        key,
    }
}

struct Signed {
    parts: http::request::Parts,
    body: Bytes,
}

impl Signed {
    async fn check(&self, checker: &ZitadelHttpSignatureChecker) -> Option<&'static str> {
        self.check_for(checker, &ZitadelClaims::default()).await
    }

    async fn check_for(
        &self,
        checker: &ZitadelHttpSignatureChecker,
        claims: &ZitadelClaims,
    ) -> Option<&'static str> {
        let outcome = checker.check(&self.parts, &self.body, claims).await;
        outcome.err().map(|e| e.code().as_str())
    }

    fn set(&mut self, name: &'static str, value: &str) {
        self.parts.headers.insert(name, value.parse().unwrap());
    }
}

async fn signed(
    sender: &ZitadelHttpSignatureSender,
    method: &str,
    body: &'static str,
    kind: Option<&str>,
    token: Option<&ZitadelAccessToken>,
) -> Signed {
    let mut request = http::Request::builder().method(method).uri(URL);
    if let Some(kind) = kind {
        request = request.header("content-type", kind);
    }
    let request = request.body(Bytes::from_static(body.as_bytes())).unwrap();
    let request = sender.prove(request, token, None).await.unwrap();
    let (parts, body) = request.into_parts();
    Signed { parts, body }
}

const ORDER: &str = "https://shop.example.com/orders?a=1";

/// The order call as the server sees it: with a relative URL.
async fn served(sender: &ZitadelHttpSignatureSender) -> Signed {
    let request = http::Request::post(ORDER)
        .body(Bytes::from_static(br#"{"n":1}"#))
        .unwrap();
    let token = ZitadelAccessToken::new("at");
    let request = sender.prove(request, Some(&token), None).await;
    let (mut parts, body) = request.unwrap().into_parts();
    parts.uri = "/orders?a=1".parse().unwrap();
    parts
        .headers
        .insert("host", "shop.example.com".parse().unwrap());
    Signed { parts, body }
}

/// The changed call is refused.
async fn changed(change: impl FnOnce(&mut Signed)) {
    let pair = pair(ec_signer());
    let mut request = served(&pair.sender).await;
    change(&mut request);
    assert_eq!(request.check(&pair.checker).await, Some("proof_invalid"));
}
mod signature {
    use super::*;

    #[tokio::test]
    async fn a_signed_call_passes_once() {
        let pair = pair(ec_signer());
        let request = served(&pair.sender.tag("agent-order")).await;
        let input = request.parts.headers["signature-input"].to_str().unwrap();
        assert!(input.contains("tag=\"agent-order\""));
        assert_eq!(request.check(&pair.checker).await, None);
        assert_eq!(request.check(&pair.checker).await, Some("proof_repeated"));
    }

    #[tokio::test]
    async fn another_method() {
        changed(|r| r.parts.method = http::Method::PUT).await;
    }

    #[tokio::test]
    async fn another_host() {
        changed(|r| r.set("host", "evil.example.com")).await;
    }

    #[tokio::test]
    async fn another_query() {
        changed(|r| r.parts.uri = "/orders?a=2".parse().unwrap()).await;
    }

    #[tokio::test]
    async fn another_token() {
        changed(|r| r.set("authorization", "Bearer other")).await;
    }

    #[tokio::test]
    async fn another_body() {
        changed(|r| r.body = Bytes::from_static(br#"{"n":2}"#)).await;
    }

    #[tokio::test]
    async fn without_the_digest() {
        changed(|r| {
            r.parts.headers.remove("content-digest");
        })
        .await;
    }

    #[tokio::test]
    async fn too_old() {
        let pair = pair(ec_signer());
        let late = served(&pair.sender).await;
        pair.clock.advance(Duration::from_secs(120));
        assert_eq!(late.check(&pair.checker).await, Some("proof_invalid"));
    }

    #[tokio::test]
    async fn unsigned() {
        let (parts, ()) = http::Request::get("/").body(()).unwrap().into_parts();
        let unsigned = Signed {
            parts,
            body: Bytes::new(),
        };
        let got = unsigned.check(&pair(ec_signer()).checker).await;
        assert_eq!(got, Some("proof_invalid"));
    }

    #[tokio::test]
    async fn signed_names_and_data_are_limited() {
        let many: Vec<String> = (0..29).map(|i| format!("x-{i}")).collect();
        let many: Vec<&str> = many.iter().map(String::as_str).collect();
        let large = "a".repeat(40 * 1024);
        for (case, names, value, want) in [
            ("32 names", &many[..28], "a", None),
            ("33 names", &many[..29], "a", Some("proof_invalid")),
            (
                "one name twice",
                &["x-a", "x-a"][..],
                "a",
                Some("proof_invalid"),
            ),
            (
                "in another case",
                &["x-a", "X-A"][..],
                "a",
                Some("proof_invalid"),
            ),
            (
                "too much data",
                &["x-a", "x-b"][..],
                large.as_str(),
                Some("proof_invalid"),
            ),
        ] {
            let (it, request) = signed_over(names, value).await;
            assert_eq!(request.check(&it.checker).await, want, "{case}");
        }
        assert_eq!(covering("\"@method\"").await, Some("proof_invalid"));
    }

    #[tokio::test]
    async fn the_sender_signs_the_host_without_a_default_port() {
        let it = pair(ec_signer());
        let request = http::Request::get("https://shop.example.com:443/orders")
            .body(Bytes::new())
            .unwrap();
        let request = it.sender.prove(request, None, None).await.unwrap();
        let (mut parts, body) = request.into_parts();
        parts
            .headers
            .insert("host", "shop.example.com".parse().unwrap());
        parts.uri = "/orders".parse().unwrap();
        let request = Signed { parts, body };

        assert_eq!(request.check(&it.checker).await, None);
    }
}

#[tokio::test]
async fn signature_vectors() {
    let vectors = crate::vectors::load("http_signature.json");
    let clock = Arc::new(ZitadelFixedClock::at(vectors["now"].as_u64().unwrap()));
    let keys: Vec<_> = vectors["jwks"]["keys"]
        .as_array()
        .unwrap()
        .iter()
        .map(|k| ZitadelPublicKey::from_jwk(k).unwrap())
        .collect();
    let age = Duration::from_secs(vectors["maxAgeSeconds"].as_u64().unwrap());
    let checker = ZitadelHttpSignatureChecker::new(keys, clock).max_age(age);
    for case in crate::vectors::cases("http_signature.json", "cases") {
        let mut request = http::Request::builder()
            .method(case["method"].as_str().unwrap())
            .uri(case["url"].as_str().unwrap());
        for (name, value) in case["headers"].as_object().unwrap() {
            request = request.header(name, value.as_str().unwrap());
        }
        let (parts, ()) = request.body(()).unwrap().into_parts();
        let body = Bytes::from(case["body"].as_str().unwrap_or_default().to_owned());
        let got = Signed { parts, body }.check(&checker).await;
        assert_eq!(
            Some(got.is_none()),
            case["valid"].as_bool(),
            "{}",
            case["name"]
        );
        case.passed();
    }
}

#[tokio::test]
async fn a_second_form_of_the_signature_is_still_a_replay() {
    let pair = pair(ec_signer());
    let token = ZitadelAccessToken::new("at");
    let mut request = signed(&pair.sender, "GET", "", None, Some(&token)).await;
    assert_eq!(request.check(&pair.checker).await, None);

    // For ECDSA, `(r, n - s)` signs the same data as `(r, s)`.
    let header = request.parts.headers["signature"]
        .to_str()
        .unwrap()
        .to_owned();
    let (name, value) = header.split_once('=').unwrap();
    let raw = crate::jose::decode_standard(value.trim_matches(':')).unwrap();
    let (r, s) = p256::ecdsa::Signature::from_slice(&raw)
        .unwrap()
        .split_scalars();
    let other = p256::ecdsa::Signature::from_scalars(r, -s).unwrap();
    let header = format!(
        "{name}=:{}:",
        crate::jose::encode_standard(&other.to_bytes())
    );
    request.set("signature", &header);

    assert_eq!(request.check(&pair.checker).await, Some("proof_repeated"));
}

mod replay_protection_is_on_by_default {
    use super::*;

    #[tokio::test]
    async fn the_same_proof_is_refused() {
        let pair = pair(ec_signer());
        let first = signed(&pair.sender, "GET", "", None, None).await;
        assert_eq!(first.check(&pair.checker).await, None);
        assert_eq!(first.check(&pair.checker).await, Some("proof_repeated"));
    }

    #[tokio::test]
    async fn two_requests_of_one_second_pass() {
        let pair = pair(ec_signer());
        for _ in 0..2 {
            let request = signed(&pair.sender, "GET", "", None, None).await;
            assert_eq!(request.check(&pair.checker).await, None);
        }
    }
}

/// Checks a signed request for a token with this `cnf` claim, made from the own thumbprint.
async fn bound(cnf: impl FnOnce(&str) -> Value, want: Option<&str>) {
    let pair = pair(ec_signer());
    let cnf = cnf(&pair.key.thumbprint().to_string());
    let claims: ZitadelClaims = serde_json::from_value(json!({ "cnf": cnf })).unwrap();
    let request = signed(&pair.sender, "GET", "", None, None).await;
    assert_eq!(request.check_for(&pair.checker, &claims).await, want);
}
mod a_bound_token_needs_the_key_of_the_signature {
    use super::*;

    #[tokio::test]
    async fn own_key() {
        bound(|own| json!({"jkt": own}), None).await;
    }

    #[tokio::test]
    async fn own_key_and_more() {
        bound(|own| json!({"jkt": own, "other": "x"}), None).await;
    }

    #[tokio::test]
    async fn another_key() {
        bound(|_| json!({"jkt": "other"}), Some("proof_invalid")).await;
    }

    #[tokio::test]
    async fn another_way_of_binding() {
        bound(|_| json!({"x5t#S256": "abc"}), Some("proof_invalid")).await;
    }

    #[tokio::test]
    async fn empty_binding() {
        bound(|_| json!({}), Some("proof_invalid")).await;
    }
}

/// The clock of the sender is ahead by the whole age, so the proof stays fresh twice as long.
async fn replayed_after(millis: u64) {
    let pair = pair(ec_signer());
    let ahead = Arc::new(ZitadelFixedClock::at(1060));
    let sender = pair.sender.clock(ahead);
    let request = signed(&sender, "GET", "", None, None).await;
    assert_eq!(request.check(&pair.checker).await, None);
    pair.clock.advance(Duration::from_millis(millis));
    let again = request.check(&pair.checker).await;
    assert_eq!(again, Some("proof_repeated"));
}
mod a_replay_at_the_last_moment_is_refused {
    use super::*;

    #[tokio::test]
    async fn at_the_last_second() {
        replayed_after(120_000).await;
    }

    #[tokio::test]
    async fn half_a_second_later() {
        replayed_after(120_500).await;
    }

    #[tokio::test]
    async fn just_before_the_next_second() {
        replayed_after(120_999).await;
    }
}

async fn signs_the_empty_body(method: &str) {
    let pair = pair(ec_signer());
    let request = signed(&pair.sender, method, "", None, None).await;
    assert!(request.parts.headers.contains_key("content-digest"));
    let input = request.parts.headers["signature-input"].to_str().unwrap();
    assert!(input.contains("\"content-digest\""));
    assert_eq!(request.check(&pair.checker).await, None);
}

/// The request that the change leaves is refused.
async fn refused(
    method: &str,
    body: &'static str,
    kind: Option<&str>,
    change: impl FnOnce(&mut Signed),
) {
    let pair = pair(ec_signer());
    let mut request = signed(&pair.sender, method, body, kind, None).await;
    change(&mut request);
    assert_eq!(request.check(&pair.checker).await, Some("proof_invalid"));
}
mod an_empty_body_has_a_digest {
    use super::*;

    #[tokio::test]
    async fn post() {
        signs_the_empty_body("POST").await;
    }

    #[tokio::test]
    async fn put() {
        signs_the_empty_body("PUT").await;
    }

    #[tokio::test]
    async fn patch() {
        signs_the_empty_body("PATCH").await;
    }

    #[tokio::test]
    async fn a_digest_that_was_not_signed() {
        refused("GET", "", None, |r| {
            r.set("content-digest", "sha-256=:AAAA:");
        })
        .await;
    }

    #[tokio::test]
    async fn a_signed_body_taken_away() {
        refused("DELETE", r#"{"a":1}"#, None, |r| r.body = Bytes::new()).await;
    }

    #[tokio::test]
    async fn multipart() {
        let kind = Some("multipart/form-data; boundary=x");
        refused("POST", "--x--", kind, |_| {}).await;
    }

    #[tokio::test]
    async fn multipart_in_capitals() {
        let kind = Some(" Multipart/Mixed; boundary=x");
        refused("POST", "--x--", kind, |_| {}).await;
    }

    #[tokio::test]
    async fn a_signature_of_a_get_for_a_post() {
        refused("GET", "", None, |r| r.parts.method = http::Method::POST).await;
    }
}

/// The check of a signed request whose covered list is replaced.
async fn covering(extra: &str) -> Option<&'static str> {
    let it = pair(ec_signer());
    let mut request = signed(&it.sender, "GET", "", None, None).await;
    let input = request.parts.headers["signature-input"]
        .to_str()
        .unwrap()
        .replace("\"@query\"", &format!("\"@query\" {extra}"));
    request.set("signature-input", &input);
    request.check(&it.checker).await
}

/// A request that is signed over these names.
async fn signed_over(names: &[&str], value: &str) -> (Pair, Signed) {
    let it = pair(ec_signer());
    let mut covered = vec!["@method", "@authority", "@path", "@query"];
    covered.extend_from_slice(names);
    let mut request = http::Request::get(URL).body(()).unwrap();
    for name in names {
        let name = http::HeaderName::from_bytes(name.to_ascii_lowercase().as_bytes()).unwrap();
        request.headers_mut().insert(name, value.parse().unwrap());
    }
    let mut parts = request.into_parts().0;
    let list: Vec<_> = covered.iter().map(|c| format!("\"{c}\"")).collect();
    let parameters = format!("({});created=1000", list.join(" "));
    // The base is written here, because the sender refuses what the checker must refuse.
    let mut base = String::new();
    for name in &covered {
        let value = match *name {
            "@method" => "GET",
            "@authority" => "shop.example.com",
            "@path" => "/orders",
            "@query" => "?",
            _ => value,
        };
        let _ = std::fmt::Write::write_fmt(&mut base, format_args!("\"{name}\": {value}\n"));
    }
    base.push_str("\"@signature-params\": ");
    base.push_str(&parameters);
    let signature =
        crate::jose::encode_standard(&it.sender.signer.sign(base.as_bytes()).await.unwrap());
    let input = format!("sig1={parameters}");
    parts
        .headers
        .insert("signature-input", input.parse().unwrap());
    let signature = format!("sig1=:{signature}:");
    parts
        .headers
        .insert("signature", signature.parse().unwrap());
    let request = Signed {
        parts,
        body: Bytes::new(),
    };
    (it, request)
}
