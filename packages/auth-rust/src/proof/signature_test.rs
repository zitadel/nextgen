#![allow(clippy::unreadable_literal)]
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
    async fn refuses_another_method() {
        changed(|r| r.parts.method = http::Method::PUT).await;
    }

    #[tokio::test]
    async fn refuses_another_host() {
        changed(|r| r.set("host", "evil.example.com")).await;
    }

    #[tokio::test]
    async fn refuses_another_query() {
        changed(|r| r.parts.uri = "/orders?a=2".parse().unwrap()).await;
    }

    #[tokio::test]
    async fn refuses_another_token() {
        changed(|r| r.set("authorization", "Bearer other")).await;
    }

    #[tokio::test]
    async fn refuses_another_body() {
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
    async fn refuses_an_old_signature() {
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
    async fn signs_a_configured_address_without_its_default_port() {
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
    let vectors = json_http_signature();
    let clock = Arc::new(ZitadelFixedClock::at(vectors["now"].as_u64().unwrap()));
    let keys: Vec<_> = vectors["jwks"]["keys"]
        .as_array()
        .unwrap()
        .iter()
        .map(|k| ZitadelPublicKey::from_jwk(k).unwrap())
        .collect();
    let age = Duration::from_secs(vectors["maxAgeSeconds"].as_u64().unwrap());
    let checker = ZitadelHttpSignatureChecker::new(keys, clock).max_age(age);
    for case in json_http_signature()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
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
    }
}

#[tokio::test]
async fn refuses_a_used_request_that_has_the_second_form_of_its_signature() {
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
    async fn refuses_a_signature_that_was_used_before() {
        let pair = pair(ec_signer());
        let first = signed(&pair.sender, "GET", "", None, None).await;
        assert_eq!(first.check(&pair.checker).await, None);
        assert_eq!(first.check(&pair.checker).await, Some("proof_repeated"));
    }

    #[tokio::test]
    async fn accepts_two_equal_requests_of_the_same_second() {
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
    async fn signs_the_digest_of_an_empty_post() {
        signs_the_empty_body("POST").await;
    }

    #[tokio::test]
    async fn signs_the_digest_of_an_empty_put() {
        signs_the_empty_body("PUT").await;
    }

    #[tokio::test]
    async fn signs_the_digest_of_an_empty_patch() {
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
    async fn refuses_a_signed_request_whose_body_was_removed() {
        refused("DELETE", r#"{"a":1}"#, None, |r| r.body = Bytes::new()).await;
    }

    #[tokio::test]
    async fn refuses_a_body_that_was_added_to_a_signed_request() {
        refused("DELETE", "", None, |r| r.body = Bytes::from_static(b"x")).await;
    }

    #[tokio::test]
    async fn refuses_a_multipart_body() {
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

#[tokio::test]
async fn refuses_a_created_value_that_is_not_plain_digits() {
    let pair = pair(ec_signer());
    let mut request = served(&pair.sender).await;
    let input = request.parts.headers["signature-input"]
        .to_str()
        .unwrap()
        .to_owned();
    let created = input.split("created=").nth(1).unwrap();
    let digits: String = created.chars().take_while(char::is_ascii_digit).collect();
    let number: u64 = digits.parse().unwrap();
    for value in [
        format!("{digits}.0"),
        format!("{digits}e0"),
        format!("+{digits}"),
        format!("0x{number:x}"),
        format!("\"{digits}\""),
    ] {
        let changed = input.replace(&format!("created={digits}"), &format!("created={value}"));
        request.set("signature-input", &changed);
        assert_eq!(
            request.check(&pair.checker).await,
            Some("proof_invalid"),
            "{value}"
        );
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

fn json_http_signature() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("get"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://shop.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("post with body"), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://shop.example.com/orders"), "headers": serde_json::json!({ "Content-Digest": serde_json::Value::from("sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:"), "Signature": serde_json::Value::from("sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\" \"content-digest\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "body": serde_json::Value::from("{\"a\":1}"), "valid": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("other method"), "method": serde_json::Value::from("DELETE"), "url": serde_json::Value::from("https://shop.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("other host"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://evil.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("other query"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://shop.example.com/orders?page=3"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("changed body"), "method": serde_json::Value::from("POST"), "url": serde_json::Value::from("https://shop.example.com/orders"), "headers": serde_json::json!({ "Content-Digest": serde_json::Value::from("sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:"), "Signature": serde_json::Value::from("sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\" \"content-digest\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "body": serde_json::Value::from("{\"a\":2}"), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no signature"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://shop.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("expires later"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://shop.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:NIuier8NMAEIcB5g7lS0ybHpMP/p5mmURFTn3nbAcPhoBadAK9SURd8np1nyNJGCaywdRBc5asJDP44BlX8oZw==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;expires=1800000030;keyid=\"ec-2\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("expired by its own parameter"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://shop.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:PuN6Qqhx9SY2z1F6HXxvhSOn99zH/MdtSN1dXRB3bIok+Xb7PLz89mS8Yu2fJKF4FNinowYS38IbjKrIcfTbkA==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;expires=1799999970;keyid=\"ec-2\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("expires that is not a number"), "method": serde_json::Value::from("GET"), "url": serde_json::Value::from("https://shop.example.com/orders?page=2"), "headers": serde_json::json!({ "Signature": serde_json::Value::from("sig1=:shWqhSc0ukRtJShx7Tm5CKz7cBsGLvXrNcSvwW+/NkfscMj8rOw5d5aZJvOyenNiC66DuHXzjZoA9wruET/SmQ==:"), "Signature-Input": serde_json::Value::from("sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;expires=soon;keyid=\"ec-2\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"") }), "valid": serde_json::Value::Bool(false) })]), "jwks": serde_json::json!({ "keys": serde_json::Value::Array(vec![serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("EC"), "kid": serde_json::Value::from("ec-1"), "crv": serde_json::Value::from("P-256"), "alg": serde_json::Value::from("ES256"), "x": serde_json::Value::from("DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM"), "y": serde_json::Value::from("sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM") }), serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("8rHJfdSBB109vCgKUOzhMbeH2cc-SOSbe7bYav5sado"), "y": serde_json::Value::from("5fcybzsB2qexlD8cnNO1en6lgMYWhXswgwun5dPOwBo"), "crv": serde_json::Value::from("P-256"), "kid": serde_json::Value::from("ec-2"), "alg": serde_json::Value::from("ES256") })]) }), "maxAgeSeconds": serde_json::Value::from(60), "now": serde_json::Value::from(1800000000) })
}
